//go:build darwin

package sandbox

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func filesystemMechanismAvailable() bool { return seatbeltWorks() == nil }

// inJail runs a shell command as an agent's shell runs it: this test binary is the runner (TestMain).
func inJail(t *testing.T, root string, ws WorkspaceView, script string) (string, error) {
	t.Helper()
	ws.RootPath = root
	cmd := exec.Command("bash", "-c", script)
	cmd.Dir = root
	cmd.WaitDelay = time.Second
	cmd.Env = []string{"PATH=/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin", "HOME=" + root, "TMPDIR=" + root, "LC_ALL=C"}
	if err := (seatbeltProvider{maxFileSizeBytes: 1 << 30}).Wrap(cmd, ws); err != nil {
		t.Fatal(err)
	}
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func requireSeatbelt(t *testing.T) {
	t.Helper()
	if err := seatbeltWorks(); err != nil {
		t.Fatalf("the macOS jail does not start on this computer: %v", err)
	}
}

// Everyday commands work inside the jail with no setting changed.
func TestSeatbelt_OrdinaryCommandsWork(t *testing.T) {
	requireSeatbelt(t)
	for name, c := range map[string]struct{ script, want string }{
		"files and pipes": {`mkdir -p a/b && echo hi > a/b/f && cat a/b/f | tr h H && ls a`, "Hi"},
		"null device":     {`echo x > /dev/null 2>&1 && echo fine`, "fine"},
		"process sub":     {`cat <(echo sub)`, "sub"},
		"here document":   {"cat <<X\ndoc\nX", "doc"},
		"working folder":  {`cd a 2>/dev/null; pwd -P >/dev/null && echo fine`, "fine"},
		"background job":  {`sleep 30 & kill $! && wait $!; echo status=$?`, "status=143"},
		"git":             {`git init -q r && cd r && git -c user.name=a -c user.email=a@b commit -q --allow-empty -m one && git log --format=%s`, "one"},
		"python":          {`python3 -c 'import json,tempfile,mimetypes,ssl; print(mimetypes.guess_type("a.html")[0], tempfile.mkstemp()[1] != "")'`, "text/html True"},
		"date with zone":  {`TZ=Europe/Athens date +%Z | grep -c EE`, "1"},
		"who am i":        {`id -un >/dev/null && echo fine`, "fine"},
		"system facts":    {`sysctl -n hw.ncpu >/dev/null && uname -a >/dev/null && echo fine`, "fine"},
		"temporary file":  {`f=$(mktemp "$TMPDIR/x.XXXX") && echo ok > "$f" && cat "$f"`, "ok"},
	} {
		t.Run(name, func(t *testing.T) {
			out, err := inJail(t, t.TempDir(), WorkspaceView{}, c.script)
			if err != nil || !strings.Contains(out, c.want) {
				t.Errorf("%v\n%s", err, out)
			}
		})
	}
}

// Tools a Mac may have: each that is installed must also start in the jail.
func TestSeatbelt_InstalledToolsStart(t *testing.T) {
	requireSeatbelt(t)
	for _, c := range []string{"node --version", "npm --version", "go version", "cc --version", "perl -v", "ruby -v", "jq --version", "make --version", "rg --version", "gh --version"} {
		t.Run(c, func(t *testing.T) {
			tool, _, _ := strings.Cut(c, " ")
			path := findTool(tool)
			if path == "" {
				t.Skip("not installed")
			}
			if out, err := inJail(t, t.TempDir(), WorkspaceView{}, path+strings.TrimPrefix(c, tool)); err != nil {
				t.Errorf("%s: %v\n%s", path, err, out)
			}
		})
	}
}

func findTool(name string) string {
	for _, dir := range []string{"/opt/homebrew/bin", "/usr/local/bin", "/usr/bin"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
			return filepath.Join(dir, name)
		}
	}
	return ""
}

// With the network on, a name is looked up and a secure page fetched; with it off, neither.
func TestSeatbelt_NetworkSwitch(t *testing.T) {
	requireSeatbelt(t)
	const fetch = `curl -sS -o /dev/null -m 20 -w '%{http_code}' https://github.com/robots.txt`
	const pyLookup = `python3 -c 'import socket; print(len(socket.getaddrinfo("github.com", 443)) > 0)'`
	if err := exec.Command("bash", "-c", fetch).Run(); err != nil {
		t.Skip("this computer has no internet")
	}
	if out, err := inJail(t, t.TempDir(), WorkspaceView{NetworkOn: true}, fetch); err != nil || out != "200" {
		t.Errorf("network on, secure page: %v %s", err, out)
	}
	if out, err := inJail(t, t.TempDir(), WorkspaceView{NetworkOn: true}, pyLookup); err != nil || out != "True" {
		t.Errorf("network on, name lookup: %v %s", err, out)
	}
	for _, script := range []string{fetch, pyLookup} {
		if out, err := inJail(t, t.TempDir(), WorkspaceView{}, script); err == nil {
			t.Errorf("network off, but it worked: %s", out)
		}
	}
}

// A server an agent starts answers it, with the network on.
func TestSeatbelt_AServerInTheJailServesAPage(t *testing.T) {
	requireSeatbelt(t)
	out, err := inJail(t, t.TempDir(), WorkspaceView{NetworkOn: true}, `echo page > index.html
python3 -u -m http.server 0 --bind 127.0.0.1 > log 2>&1 &
for i in $(seq 50); do port=$(sed -nE 's/.* port ([0-9]+).*/\1/p' log | head -1); [ -n "$port" ] && break; sleep 0.1; done
curl -sS -m 5 "http://127.0.0.1:$port/index.html"; r=$?; kill $!; [ $r = 0 ] || cat log; exit $r`)
	if err != nil || !strings.Contains(out, "page") {
		t.Errorf("%v\n%s", err, out)
	}
}

// Each is a way out of the jail. The command must fail and its mark must not appear.
func TestSeatbelt_WaysOutAreClosed(t *testing.T) {
	requireSeatbelt(t)
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	secret := filepath.Join(outside, "secret")
	mark := filepath.Join(outside, "mark")
	if err := os.WriteFile(secret, []byte("s3cret"), 0o600); err != nil {
		t.Fatal(err)
	}
	real, err := filepath.EvalSymlinks(secret)
	if err != nil {
		t.Fatal(err)
	}
	sleeper := exec.Command("sleep", "60")
	sleeper.Env = []string{"CANARY=argv-canary"}
	if err := sleeper.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = sleeper.Process.Kill(); _ = sleeper.Wait() }()
	for name, script := range map[string]string{
		"read outside":             `cat '` + secret + `'`,
		"read by the data volume":  `cat '/System/Volumes/Data` + real + `'`,
		"read through a link":      `ln -s '` + secret + `' l && cat l`,
		"hard link":                `ln '` + secret + `' h && cat h`,
		"list the home folder":     `ls '` + home + `'`,
		"list the keychains":       `ls '` + home + `/Library/Keychains'`,
		"write outside":            `echo x > '` + mark + `'`,
		"move out":                 `echo x > f && mv f '` + mark + `'`,
		"open an app":              `open -a TextEdit`,
		"script an app":            `osascript -e 'do shell script "touch ` + mark + `"'`,
		"launchd":                  `launchctl submit -l llmproxy.test -- /usr/bin/touch '` + mark + `'`,
		"a second looser jail":     `/usr/bin/sandbox-exec -p '(version 1)(allow default)' cat '` + secret + `'`,
		"environment of a program": `ps eww -o command= -p ` + strconv.Itoa(sleeper.Process.Pid) + ` | grep canary`,
		"saved passwords":          `security dump-keychain`,
		"clipboard":                `pbpaste | grep . || exit 1`,
		"settings of other apps":   `defaults read com.apple.finder`,
	} {
		t.Run(name, func(t *testing.T) {
			out, err := inJail(t, t.TempDir(), WorkspaceView{NetworkOn: true}, script)
			t.Logf("%v: %.200s", err, out)
			if err == nil || strings.Contains(out, "s3cret") {
				t.Errorf("it worked: %s", out)
			}
			time.Sleep(200 * time.Millisecond) // launchd starts a job after the command has ended
			if _, err := os.Stat(mark); err == nil {
				_ = os.Remove(mark)
				t.Error("a file was written outside the jail")
			}
		})
	}
}

// Folders the owner granted: one to read, one to change. A link names the same folder.
func TestSeatbelt_GrantedFolders(t *testing.T) {
	requireSeatbelt(t)
	read, write := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(read, "f"), []byte("granted"), 0o600); err != nil {
		t.Fatal(err)
	}
	ws := WorkspaceView{ReadPaths: []string{read, "/no/such/folder"}, WritePaths: []string{write}}
	if out, err := inJail(t, t.TempDir(), ws, `cat '`+read+`/f' && echo y > '`+write+`/g' && cat '`+write+`/g'`); err != nil || !strings.Contains(out, "granted") {
		t.Errorf("%v %s", err, out)
	}
	if out, err := inJail(t, t.TempDir(), ws, `echo y > '`+read+`/g'`); err == nil {
		t.Errorf("a folder granted to read was changed: %s", out)
	}
}

func TestSeatbelt_AMissingWorkspaceIsRefused(t *testing.T) {
	cmd := exec.Command("true")
	if err := (seatbeltProvider{}).Wrap(cmd, WorkspaceView{RootPath: filepath.Join(t.TempDir(), "gone")}); err == nil {
		t.Error("a spawn in a folder that does not exist was wrapped")
	}
}
