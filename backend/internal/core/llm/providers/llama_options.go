package providers

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"

	"llm-proxy/internal/platform/process"
)

// The options of a llama-server are read from its own --help, so the settings page offers what the installed version
// takes and can name an argument it would refuse to start with. The flags change between versions.

const (
	helpTimeout = 10 * time.Second
	// helpMaxBytes bounds the text kept; the real one is about 60 KB.
	helpMaxBytes = 1 << 20
	// helpColumn is where llama-server starts an option's description.
	helpColumn = 40
)

// LlamaOption is one option of a llama-server.
type LlamaOption struct {
	// Flags are every spelling, as printed: the short one first, a --no- form last.
	Flags []string `json:"flags"`
	// Value is the printed placeholder for what follows the flag ("N", "[on|off|auto]"); empty for a switch.
	Value   string   `json:"value,omitempty"`
	Choices []string `json:"choices,omitempty"`
	Default string   `json:"default,omitempty"`
	Help    string   `json:"help"`
	Section string   `json:"section"`
}

// LlamaServerInfo is what an installed llama-server says about itself.
type LlamaServerInfo struct {
	Version string        `json:"version"`
	Options []LlamaOption `json:"options"`
}

// LlamaInspector asks a llama-server for its options and remembers the answer until the file changes.
type LlamaInspector struct {
	mu   sync.Mutex
	key  string
	info LlamaServerInfo
	// run executes the binary with one flag and returns what it printed; tests replace it.
	run func(ctx context.Context, binary, flag string) (string, error)
}

// NewLlamaInspector returns an inspector that runs the real program.
func NewLlamaInspector() *LlamaInspector { return &LlamaInspector{run: runForText} }

// Inspect describes the llama-server at binary: a path, or a name on the PATH, as the owner configured it.
func (l *LlamaInspector) Inspect(ctx context.Context, binary string) (LlamaServerInfo, error) {
	if strings.TrimSpace(binary) == "" {
		return LlamaServerInfo{}, errors.New("no llama-server is set")
	}
	path, err := exec.LookPath(binary)
	if err != nil {
		return LlamaServerInfo{}, fmt.Errorf("%s cannot be run: %w", binary, errors.Unwrap(err))
	}
	st, err := os.Stat(path)
	if err != nil {
		return LlamaServerInfo{}, fmt.Errorf("%s cannot be read: %w", path, err)
	}
	key := fmt.Sprintf("%s|%d|%d", path, st.Size(), st.ModTime().UnixNano())

	l.mu.Lock()
	defer l.mu.Unlock()
	if l.key == key {
		return l.info, nil
	}
	// The result is kept for the next reader, so one page that closes early does not spoil it.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), helpTimeout)
	defer cancel()
	help, err := l.run(ctx, path, "--help")
	if err != nil {
		return LlamaServerInfo{}, fmt.Errorf("%s did not start: %w", path, err)
	}
	options := ParseLlamaHelp(help)
	if len(options) == 0 {
		return LlamaServerInfo{}, fmt.Errorf("%s printed no options; is it llama-server?", path)
	}
	version, _ := l.run(ctx, path, "--version") // a build without it still has its options
	l.key, l.info = key, LlamaServerInfo{Version: parseLlamaVersion(version), Options: options}
	return l.info, nil
}

// runForText runs the owner's configured llama-server, the program StartModel launches, with one fixed flag and the
// environment it is launched with. No agent text reaches it, so it is not an agent child (process.AgentCommand).
func runForText(ctx context.Context, binary, flag string) (string, error) {
	cmd := exec.CommandContext(ctx, binary, flag)
	cmd.Env = process.InheritedEnv()
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return process.KillGroup(cmd, syscall.SIGKILL) }
	cmd.WaitDelay = time.Second
	var out bytes.Buffer
	cmd.Stdout = &cappedWriter{buf: &out, left: helpMaxBytes}
	cmd.Stderr = cmd.Stdout
	if err := cmd.Run(); err != nil {
		if line := lastLine(out.String()); line != "" {
			return "", fmt.Errorf("%w: %s", err, line)
		}
		return "", err
	}
	return out.String(), nil
}

// cappedWriter keeps the first bytes and drops the rest without stopping the program that prints them.
type cappedWriter struct {
	buf  *bytes.Buffer
	left int
}

func (w *cappedWriter) Write(p []byte) (int, error) {
	keep := min(len(p), w.left)
	w.buf.Write(p[:keep])
	w.left -= keep
	return len(p), nil
}

func lastLine(s string) string {
	s = strings.TrimSpace(s)
	return s[strings.LastIndexByte(s, '\n')+1:]
}

func parseLlamaVersion(out string) string {
	for line := range strings.Lines(out) {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), "version: "); ok {
			return v
		}
	}
	return ""
}

var (
	helpSection = regexp.MustCompile(`^-{3,}\s*(.+?)\s*-{3,}$`)
	helpFlag    = regexp.MustCompile(`^(--?[A-Za-z][\w.-]*)(,\s*|\s+|$)`)
	helpDefault = regexp.MustCompile(`default: ([^()]*)[()]`)
	helpChoices = regexp.MustCompile(`^[\[{<]([\w+-]+(?:[|,][\w+-]+)+)[\]}>]$`)
	helpAllowed = regexp.MustCompile(`allowed values: ([\w., ]+)`)
	helpEnv     = regexp.MustCompile(`\s*\(env: \w+\)`)
	helpBullet  = regexp.MustCompile(`^- ([\w+-]+)(?: \(default\))?:`)
)

// ParseLlamaHelp reads the options out of a llama-server's --help. A line it does not understand is skipped.
func ParseLlamaHelp(text string) []LlamaOption {
	var out []LlamaOption
	var help []string
	section := ""
	finish := func() {
		if len(out) > 0 && help != nil {
			out[len(out)-1].describe(help)
		}
		help = nil
	}
	sc := bufio.NewScanner(strings.NewReader(text))
	for sc.Scan() {
		line := strings.TrimRight(sc.Text(), " ")
		switch m := helpSection.FindStringSubmatch(line); {
		case m != nil:
			finish()
			section = strings.TrimSuffix(m[1], " params")
		case strings.HasPrefix(line, "-"):
			finish()
			head, first := splitHelpLine(line)
			flags, value := splitFlags(head)
			if len(flags) > 0 {
				out = append(out, LlamaOption{Flags: flags, Value: value, Section: section})
				help = append([]string{}, first)
			}
		case help != nil:
			help = append(help, strings.TrimSpace(line))
		}
	}
	finish()
	return out
}

// splitHelpLine parts the flags from the description that begins on the same line, when it does: a long list of flags
// runs past the column and its description starts on the next line.
func splitHelpLine(line string) (head, first string) {
	if len(line) > helpColumn && line[helpColumn-1] == ' ' && line[helpColumn] != ' ' {
		return strings.TrimRight(line[:helpColumn], " "), line[helpColumn:]
	}
	return line, ""
}

func splitFlags(head string) (flags []string, value string) {
	for {
		m := helpFlag.FindStringSubmatch(head)
		if m == nil {
			return flags, strings.TrimSpace(head)
		}
		flags = append(flags, m[1])
		head = head[len(m[0]):]
	}
}

func (o *LlamaOption) describe(lines []string) {
	text := strings.TrimSpace(helpEnv.ReplaceAllString(strings.Join(lines, "\n"), ""))
	flat := strings.Join(strings.Fields(text), " ")
	if m := helpDefault.FindStringSubmatch(flat); m != nil {
		o.Default = strings.Trim(strings.TrimSpace(m[1]), "'\"")
	}
	o.Help = text
	if o.Value == "" {
		return
	}
	if m := helpChoices.FindStringSubmatch(o.Value); m != nil {
		o.Choices = strings.FieldsFunc(m[1], func(r rune) bool { return r == '|' || r == ',' })
		return
	}
	if m := helpAllowed.FindStringSubmatch(flat); m != nil {
		for c := range strings.SplitSeq(m[1], ",") {
			if c = strings.TrimSpace(c); c != "" {
				o.Choices = append(o.Choices, c)
			}
		}
		return
	}
	for _, line := range lines {
		if m := helpBullet.FindStringSubmatch(line); m != nil {
			o.Choices = append(o.Choices, m[1])
		}
	}
}
