package shell

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"llm-proxy/internal/platform/isolation"
	"llm-proxy/internal/platform/logging"
	"llm-proxy/internal/platform/process"
	"llm-proxy/internal/platform/procwatch"
	"llm-proxy/models"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

var defaultSystemPaths = []string{
	"/opt/homebrew/bin",
	"/opt/homebrew/sbin",
	"/usr/local/bin",
	"/usr/bin",
	"/bin",
	"/usr/sbin",
	"/sbin",
}

type persistentShell struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout *bufio.Reader
	mu     sync.Mutex
	watch  *procwatch.Watch
}

func newPersistentShell(ctx context.Context, hostPath string, env []string, policy WorkspacePolicy) (*persistentShell, error) {
	cmd := process.AgentCommand(ctx, "bash", "--norc", "--noprofile", "-s")
	cmd.Dir = hostPath
	cmd.Env = env

	// Apply the OS confinement provider before Start: Landlock on Linux
	// kernels >= 5.13 (FS jail; every IP socket refused for network-off shells by
	// the seccomp filter, plus a TCP deny on ABI v4+), no-op elsewhere (plan Phase 2).
	if policy.Sandbox != nil {
		if err := policy.Sandbox.Wrap(cmd, isolation.WorkspaceView{
			RootPath:   hostPath,
			NetworkOn:  policy.NetworkOn,
			Epoch:      policy.Epoch,
			ReadPaths:  policy.ReadPaths,
			WritePaths: policy.WritePaths,
			AgentShell: true,
		}); err != nil {
			return nil, fmt.Errorf("failed to sandbox persistent shell: %w", err)
		}
	}

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("failed to create stdin pipe: %w", err)
	}

	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("failed to create stdout pipe: %w", err)
	}

	// Redirect stderr to the same pipe so we capture all output
	cmd.Stderr = cmd.Stdout

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("failed to start persistent shell: %w", err)
	}

	ps := &persistentShell{
		cmd:    cmd,
		stdin:  stdin,
		stdout: bufio.NewReader(stdoutPipe),
		watch:  procwatch.New(cmd),
	}

	return ps, nil
}

func (ps *persistentShell) Execute(ctx context.Context, command string) (string, error) {
	ps.mu.Lock()
	defer ps.mu.Unlock()

	// If the context is already cancelled, return immediately without
	// touching the shell.  Sending a command to a live shell when the
	// context is cancelled would only trigger the kill goroutine below,
	// which would kill the bash process and corrupt the session.
	if ctx.Err() != nil {
		return "", ctx.Err()
	}

	// If the shell has already exited, don't try to write to its stdin.
	select {
	case <-ps.watch.Done():
		return "", fmt.Errorf("shell process exited unexpectedly")
	default:
	}

	sentinel := fmt.Sprintf("__SHELL_DONE_%d__", time.Now().UnixNano())

	// The sentinel is emitted on its own line (newline-separated, no leading
	// ";") so a trailing shell comment cannot swallow it: `cmd  # note`
	// would otherwise comment out the sentinel statement and stall the
	// reader until the context timeout, wedging the shared session.
	script := fmt.Sprintf("%s\necho '%s'$?\n", command, sentinel)
	if _, err := io.WriteString(ps.stdin, script); err != nil {
		return "", fmt.Errorf("failed to write command to shell: %w", err)
	}

	// Kill the process group when the context is cancelled, even if the
	// main goroutine is blocked on stdout.ReadString below.
	readDone := make(chan struct{})
	defer close(readDone)
	go func() {
		select {
		case <-ctx.Done():
			ps.killAll()
		case <-readDone:
		}
	}()

	var outputBuf strings.Builder
	for {
		select {
		case <-ctx.Done():
			ctxErr := ctx.Err()
			ps.killAll()
			return outputBuf.String(), ctxErr
		case <-ps.watch.Done():
			// Cancellation kills the process group, so the watcher can fire
			// together with ctx.Done and select picks either at random; the
			// cancellation is the cause, the exit only its symptom.
			if ctxErr := ctx.Err(); ctxErr != nil {
				return outputBuf.String(), ctxErr
			}
			return outputBuf.String(), fmt.Errorf("shell process exited unexpectedly")
		default:
		}

		line, err := ps.stdout.ReadString('\n')
		if err != nil && err != io.EOF {
			// Cancellation kills the process group, which closes the stdout
			// pipe; the blocked read then fails with "file already closed".
			// The read error is a symptom — surface the context error as the
			// cause instead of racing the select above (which only observes
			// ctx.Done between reads).
			if ctxErr := ctx.Err(); ctxErr != nil {
				return outputBuf.String(), ctxErr
			}
			return outputBuf.String(), fmt.Errorf("failed to read shell output: %w", err)
		}

		trimmed := strings.TrimSuffix(line, "\n")

		if idx := strings.Index(trimmed, sentinel); idx != -1 {
			outputBuf.WriteString(trimmed[:idx])

			exitCodeStr := trimmed[idx+len(sentinel):]
			exitCode, _ := strconv.Atoi(strings.TrimSpace(exitCodeStr))
			if exitCode != 0 {
				output := outputBuf.String()
				return output, fmt.Errorf("exit status %d", exitCode)
			}
			return outputBuf.String(), nil
		}

		outputBuf.WriteString(line)
	}
}

// killAll terminates the entire process group (bash + any running command).
// Safe to call multiple times; returns without error if the process has already exited.
func (ps *persistentShell) killAll() {
	if ps.cmd == nil || ps.cmd.Process == nil {
		return
	}
	// Negative PID signals the process group (set via Setpgid in
	// process.AgentCommand).
	_ = process.KillGroup(ps.cmd, syscall.SIGTERM)
}

// PGID returns a negated process group ID suitable for syscall.Kill.
// Returns 0 if the shell has no active process.
func (ps *persistentShell) PGID() int {
	if ps.cmd == nil || ps.cmd.Process == nil {
		return 0
	}
	return -ps.cmd.Process.Pid
}

// sessionInfo is one pooled shell session. workspaceID/networkOn/epoch mirror
// the map key and policy so iteration (reap, ListSessions, PGID) can group by
// workspace and detect stale-policy shells (plan D8).
type sessionInfo struct {
	sb          Terminal
	lastUsed    time.Time
	hostPath    string
	idleTimeout time.Duration
	workspaceID string
	networkOn   bool
	epoch       int64
}

// sessionKey returns the composite pool key: (workspaceID, networkOn). A
// workspace holds at most two sessions (network on/off) — plan D8.
func sessionKey(workspaceID string, networkOn bool) string {
	return workspaceID + "\x00" + strconv.FormatBool(networkOn)
}

// HostShellManager manages multiple native shell sessions across workspaces.
// It provides persistent bash sessions with workspace-specific environment isolation.
type HostShellManager struct {
	sessions map[string]*sessionInfo
	mu       sync.Mutex
	ctx      context.Context
	cancel   context.CancelFunc
}

// NewHostShellManager initializes a native shell session manager.
func NewHostShellManager() (*HostShellManager, error) {
	ctx, cancel := context.WithCancel(context.Background())

	hm := &HostShellManager{
		sessions: make(map[string]*sessionInfo),
		ctx:      ctx,
		cancel:   cancel,
	}

	hm.startReaper()

	logging.Info("Host Shell Manager initialized successfully")
	return hm, nil
}

func (hm *HostShellManager) startReaper() {
	ticker := time.NewTicker(1 * time.Minute)
	go func() {
		for {
			select {
			case <-hm.ctx.Done():
				ticker.Stop()
				return
			case <-ticker.C:
				hm.reap()
			}
		}
	}()
}

func (hm *HostShellManager) reap() {
	hm.mu.Lock()
	defer hm.mu.Unlock()

	now := time.Now()
	for key, s := range hm.sessions {
		if s.idleTimeout > 0 && now.Sub(s.lastUsed) > s.idleTimeout {
			logging.Info("Reaping idle shell session", "workspace_id", s.workspaceID, "network_on", s.networkOn, "idle_time", now.Sub(s.lastUsed))
			_ = s.sb.Cleanup(context.Background())
			delete(hm.sessions, key)
		}
	}
}

func (hm *HostShellManager) GetOrCreate(ctx context.Context, workspaceID string, hostPath string, policy WorkspacePolicy) (Terminal, error) {
	hm.mu.Lock()
	defer hm.mu.Unlock()

	key := sessionKey(workspaceID, policy.NetworkOn)
	if s, ok := hm.sessions[key]; ok {
		if s.epoch != policy.Epoch {
			// Same-key shell created under an older policy epoch: recycle it so a
			// long-lived shell never enforces a stale policy (plan risk R6).
			logging.Info("Recycling shell on policy epoch change", "workspace_id", workspaceID, "old_epoch", s.epoch, "new_epoch", policy.Epoch)
			_ = s.sb.Cleanup(context.Background())
			delete(hm.sessions, key)
		} else {
			s.lastUsed = time.Now()
			s.idleTimeout = policy.IdleTimeout
			return s.sb, nil
		}
	}

	logging.Info("Creating new host shell session", "workspace_id", workspaceID, "network_on", policy.NetworkOn, "path", hostPath)

	// Prepare a sanitized environment
	finalEnv := prepareShellEnv(hostPath, policy.AllowedEnvVars, policy.PathExtensions)
	// Host egress-proxy vars (HTTP(S)_PROXY/NO_PROXY) override the env floor.
	if len(policy.ProxyEnv) > 0 {
		finalEnv = mergeEnv(finalEnv, policy.ProxyEnv)
	}

	ps, err := newPersistentShell(hm.ctx, hostPath, finalEnv, policy)
	if err != nil {
		return nil, fmt.Errorf("failed to start persistent shell for workspace %s: %w", workspaceID, err)
	}

	sb := &ShellSession{
		workspaceID: workspaceID,
		hostPath:    hostPath,
		shell:       ps,
	}

	hm.sessions[key] = &sessionInfo{
		sb:          sb,
		lastUsed:    time.Now(),
		hostPath:    hostPath,
		idleTimeout: policy.IdleTimeout,
		workspaceID: workspaceID,
		networkOn:   policy.NetworkOn,
		epoch:       policy.Epoch,
	}

	return sb, nil
}

func (hm *HostShellManager) Recycle(ctx context.Context, workspaceID string) {
	hm.mu.Lock()
	defer hm.mu.Unlock()

	// Drop every scope's session for the workspace (keys are wsID+"\x00"+net).
	prefix := workspaceID + "\x00"
	for key, s := range hm.sessions {
		if strings.HasPrefix(key, prefix) {
			_ = s.sb.Cleanup(ctx)
			delete(hm.sessions, key)
		}
	}
}

func (hm *HostShellManager) ListSessions() []models.TerminalSessionView {
	hm.mu.Lock()
	defer hm.mu.Unlock()

	out := make([]models.TerminalSessionView, 0, len(hm.sessions))
	for _, s := range hm.sessions {
		out = append(out, models.TerminalSessionView{
			WorkspaceID: s.workspaceID,
			LastUsed:    s.lastUsed,
			HostPath:    s.hostPath,
			NetworkOn:   s.networkOn,
		})
	}
	return out
}

func (hm *HostShellManager) HealthCheck() (idle, active int) {
	hm.mu.Lock()
	defer hm.mu.Unlock()
	return 0, len(hm.sessions) // For now, all sessions are counted as active
}

// PGID returns the negated process group ID of the workspace's most recently
// used shell session (when a workspace has both network-on and network-off
// sessions, D8, there is no single PGID; the most recent is the best-effort
// target for kill-group/StopAutomation). ok=false when no session exists.
func (hm *HostShellManager) PGID(workspaceID string) (int, bool) {
	hm.mu.Lock()
	defer hm.mu.Unlock()

	var best *sessionInfo
	prefix := workspaceID + "\x00"
	for key, s := range hm.sessions {
		if strings.HasPrefix(key, prefix) && (best == nil || s.lastUsed.After(best.lastUsed)) {
			best = s
		}
	}
	if best == nil {
		return 0, false
	}
	pgid := best.sb.PGID()
	if pgid == 0 {
		return 0, false
	}
	return pgid, true
}

func (hm *HostShellManager) Shutdown(ctx context.Context) {
	hm.cancel()
	hm.mu.Lock()
	defer hm.mu.Unlock()

	for _, s := range hm.sessions {
		cleanupCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		_ = s.sb.Cleanup(cleanupCtx)
		cancel()
		if ctx.Err() != nil {
			break
		}
	}
}

type ShellSession struct {
	workspaceID string
	hostPath    string
	shell       *persistentShell
}

// Execute runs a command within the managed host shell session.
func (s *ShellSession) Execute(ctx context.Context, cmd []string) (io.ReadCloser, io.ReadCloser, error) {
	rawCommand := ""
	if len(cmd) >= 3 && (cmd[0] == "sh" || cmd[0] == "bash") && cmd[1] == "-c" {
		rawCommand = cmd[2]
	} else {
		rawCommand = strings.Join(cmd, " ")
	}
	output, err := s.shell.Execute(ctx, rawCommand)

	outReader := io.NopCloser(strings.NewReader(output))
	if err != nil {
		return outReader, nil, err // the terminal tool says what failed; saying it here too doubled the words the model reads
	}
	return outReader, nil, nil
}

// leftoverGrace is how long a program gets to end by itself, after SIGTERM, when the shell that started it closes.
const leftoverGrace = 2 * time.Second

// Cleanup closes the shell and stops every program it left in the background. No later shell can do that: each one is its own jail, and
// a jailed command cannot signal a process outside it (SPEC-006 1.16).
func (s *ShellSession) Cleanup(ctx context.Context) error {
	if s.shell == nil {
		return nil
	}
	_ = s.shell.stdin.Close()
	select {
	case <-s.shell.watch.Done():
	case <-ctx.Done():
	}
	process.StopGroup(s.shell.cmd, leftoverGrace)
	return nil
}

// PGID returns a negated process group ID suitable for syscall.Kill.
// Delegates to the underlying persistent shell.
func (s *ShellSession) PGID() int {
	if s.shell == nil {
		return 0
	}
	return s.shell.PGID()
}

var workspaceEnvTemplates = []string{
	"HOME=%s/.sandbox",
	"GOPATH=%s/.sandbox/go",
	"GOMODCACHE=%s/.sandbox/go-cache",
	"TMPDIR=%s/.sandbox/tmp",
	"TMP=%s/.sandbox/tmp",
	"TEMP=%s/.sandbox/tmp",
	"XDG_CACHE_HOME=%s/.sandbox/cache",
}

// prepareShellEnv filters the host environment and applies workspace-specific overrides.
// BuildSandboxEnv is the exported entry point for the agent child env floor
// (HOME/.sandbox redirects, curated PATH, env allowlist). The pooled shell
// factory and executeLocal one-shots share it so no spawn path diverges (plan
// Risk 4). It is exactly prepareShellEnv.
func BuildSandboxEnv(hostPath string, allowedEnvVars []string, pathExtensions []string) []string {
	return prepareShellEnv(hostPath, allowedEnvVars, pathExtensions)
}

// defaultShellEnvAllowlist is applied when no env allowlist is configured
// (empty). Previously an empty allowlist passed the ENTIRE host environment
// into every agent shell — including service credentials, SSH_AUTH_SOCK, and
// connector keys (plan Phase-4 env-secret audit). This curated default carries
// locale/terminal/toolchain-hint variables only; operators extend it via
// terminal.allowed_env_vars in settings.yml. PATH and the .sandbox floor vars
// are added separately below and are never subject to this list.
var defaultShellEnvAllowlist = []string{
	"LANG", "LC_ALL", "LC_CTYPE", "LC_MESSAGES", "LC_NUMERIC", "LC_TIME",
	"TZ", "TERM", "COLORTERM", "NVM_DIR", "NVM_BIN", "PNPM_HOME",
	"PYENV_ROOT", "PYTHONPATH", "POETRY_HOME", "GOROOT", "GOCACHE",
	"JAVA_HOME", "JDK_HOME", "RUBY_ROOT", "GEM_HOME", "CGO_ENABLED",
}

func prepareShellEnv(hostPath string, allowedEnvVars []string, pathExtensions []string) []string {
	if len(allowedEnvVars) == 0 {
		allowedEnvVars = defaultShellEnvAllowlist
	}
	rawHostEnv := process.InheritedEnv() // the service's own keys never reach an agent, not even when the list names one
	var hostEnv []string

	if len(allowedEnvVars) > 0 {
		allowedMap := make(map[string]bool)
		for _, v := range allowedEnvVars {
			allowedMap[v] = true
		}

		for _, e := range rawHostEnv {
			if kv := strings.SplitN(e, "=", 2); len(kv) == 2 {
				if allowedMap[kv[0]] {
					hostEnv = append(hostEnv, e)
				}
			}
		}
	} else {
		hostEnv = rawHostEnv
	}

	workspaceEnv := make([]string, len(workspaceEnvTemplates))
	for i, tpl := range workspaceEnvTemplates {
		workspaceEnv[i] = fmt.Sprintf(tpl, hostPath)
	}

	// Always construct a robust PATH to ensure host tools are available
	var currentPath string
	for _, e := range hostEnv {
		if strings.HasPrefix(e, "PATH=") {
			currentPath = strings.TrimPrefix(e, "PATH=")
			break
		}
	}
	if currentPath == "" {
		currentPath = os.Getenv("PATH")
	}

	var pathItems []string
	// 1. Extensions first
	for _, ext := range pathExtensions {
		if filepath.IsAbs(ext) {
			pathItems = append(pathItems, ext)
		} else {
			pathItems = append(pathItems, filepath.Join(hostPath, ext))
		}
	}
	// 2. Host path
	if currentPath != "" {
		pathItems = append(pathItems, filepath.SplitList(currentPath)...)
	}
	// 3. System defaults
	pathItems = append(pathItems, defaultSystemPaths...)

	seen := make(map[string]bool)
	var finalPath []string
	for _, p := range pathItems {
		if p == "" || seen[p] {
			continue
		}
		// Only add if it exists and is a directory
		if info, err := os.Stat(p); err == nil && info.IsDir() {
			finalPath = append(finalPath, p)
			seen[p] = true
		}
	}

	pathStr := strings.Join(finalPath, string(os.PathListSeparator))
	workspaceEnv = append(workspaceEnv, "PATH="+pathStr)

	return mergeEnv(hostEnv, workspaceEnv)
}

func mergeEnv(host, overrides []string) []string {
	envMap := make(map[string]string)
	for _, e := range host {
		if kv := strings.SplitN(e, "=", 2); len(kv) == 2 {
			envMap[kv[0]] = kv[1]
		}
	}
	for _, e := range overrides {
		if kv := strings.SplitN(e, "=", 2); len(kv) == 2 {
			envMap[kv[0]] = kv[1]
		}
	}

	res := make([]string, 0, len(envMap))
	for k, v := range envMap {
		res = append(res, k+"="+v)
	}
	return res
}
