//go:build darwin

package sandbox

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

const names = `(allow sysctl-read (sysctl-name-prefix "hw.") (sysctl-name-prefix "machdep.") (sysctl-name-prefix "vm.") (sysctl-name-prefix "net.") (sysctl-name-prefix "sysctl.") (sysctl-name-prefix "security.") (sysctl-name-prefix "debug.") (sysctl-name-prefix "user.")
 (sysctl-name "kern.argmax") (sysctl-name "kern.hostname") (sysctl-name "kern.osrelease") (sysctl-name "kern.ostype") (sysctl-name "kern.osversion") (sysctl-name "kern.osproductversion") (sysctl-name "kern.version") (sysctl-name "kern.maxfilesperproc") (sysctl-name "kern.ngroups") (sysctl-name "kern.boottime") (sysctl-name "kern.secure_kernel") (sysctl-name "kern.usrstack64") (sysctl-name-prefix "kern.proc.pid."))`

func TestDiagHelper(t *testing.T) {
	pid := os.Getenv("DIAG_PID")
	if pid == "" {
		t.Skip()
	}
	n, _ := strconv.Atoi(pid)
	b, err := unix.SysctlRaw("kern.procargs2", n)
	t.Logf("DIAG nametomib+sysctl: %d %v", len(b), err)
	b, err = unix.SysctlRaw("kern.procargs2", os.Getpid())
	t.Logf("DIAG own: %d %v", len(b), err)
	k, err := unix.SysctlKinfoProcSlice("kern.proc.all")
	t.Logf("DIAG proc.all: %d %v", len(k), err)
	_, err = unix.Sysctl("kern.procargs2")
	t.Logf("DIAG byname: %v", err)
}

func TestDiagSysctl(t *testing.T) {
	spec, _ := seatbeltProvider{}.spec(nil, WorkspaceView{ReadPaths: []string{os.Args[0]}})
	p, _ := spec.render()
	allow, deny := "(allow sysctl-read)\n", "(deny sysctl-read (sysctl-name-prefix \"kern.procargs\"))\n"
	for name, repl := range map[string]string{
		"none": "", "allowlist": names,
		"deny-name":     allow + `(deny sysctl-read (sysctl-name "kern.procargs2"))`,
		"deny-regex":    allow + `(deny sysctl-read (sysctl-name-regex #"procargs"))`,
		"deny-kernproc": allow + `(deny sysctl-read (sysctl-name-prefix "kern.proc"))`,
		"deny-all-kern": allow + `(deny sysctl-read (sysctl-name-prefix "kern."))`,
		"deny-procinfo": allow + `(deny process-info* (target others))`,
	} {
		q := p
		q.Text = strings.Replace(p.Text, allow+deny, repl+"\n", 1)
		cmd := exec.Command(sandboxExec, append(q.args(), os.Args[0], "-test.run=TestDiagHelper", "-test.v")...)
		cmd.Env = []string{"DIAG_PID=" + strconv.Itoa(os.Getpid())}
		out, err := cmd.CombinedOutput()
		t.Logf("== %s: %v\n%s", name, err, out)
	}
}

func TestDiagXcrun(t *testing.T) {
	for _, s := range []string{"/usr/bin/cc --version", "/usr/bin/make --version", "/usr/bin/xcode-select -p; ls -l /private/var/db/xcode_select_link /var/select; ls -la /Library/Preferences/com.apple.dt.Xcode.plist; ls -ld /Applications/Xcode*",
		"/usr/bin/git --version", `/usr/bin/python3 -c "import sys;print(sys.executable)"`, "xcrun --find cc",
		`echo 'int main(){return 0;}' > a.c && $(xcode-select -p)/Toolchains/XcodeDefault.xctoolchain/usr/bin/clang -v a.c`} {
		out, err := inJail(t, t.TempDir(), WorkspaceView{}, s)
		t.Logf("== %s: %v\n%s", s, err, out)
	}
	out, err := inJail(t, t.TempDir(), WorkspaceView{ReadPaths: []string{"/Library/Preferences/com.apple.dt.Xcode.plist"}}, "/usr/bin/cc --version")
	t.Logf("== with plist: %v\n%s", err, out)
}
