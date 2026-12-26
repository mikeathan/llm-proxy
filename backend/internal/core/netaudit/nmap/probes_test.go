package nmap

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFixedVersionsAreTheOnesNoReplyShows(t *testing.T) {
	dir := t.TempDir()
	lines := `match netbios-ssn m|^\0\0\0.\xffSMBr| p/Samba smbd/ v/4.6.2/ cpe:/a:samba:samba:4.6.2/
match ssh m|^SSH-2\.0-OpenSSH_([\w.]+)| p/OpenSSH/ v/$1/
match http m|^Server: Foo/1\.2| p/Foo httpd/ v/1.2/
match x m|^a| p/Bar/ v/2.0/
match x m|^Bar 2\.0| p/Bar/ v/2.0/
`
	if err := os.WriteFile(filepath.Join(dir, probeFile), []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}
	got := fixedVersions(dir)
	if len(got) != 1 || !got[versionKey("Samba smbd", "4.6.2")] {
		t.Errorf("fixed versions = %v", got)
	}
}
