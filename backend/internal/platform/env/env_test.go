package env

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/joho/godotenv"
)

func TestUpdateEnvFileKeepsTheFilePrivate(t *testing.T) {
	const ownerOnly = 0o600
	for name, existing := range map[string]string{
		"new file":                       "",
		"file others could read, longer": "KEPT=\"yes\"\nSERVICE_CLIENT_SECRET=\"a much longer value than the next one\"\n",
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, ".env.test")
			if existing != "" {
				if err := os.WriteFile(path, []byte(existing), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			before, err := os.Stat(dir)
			if err != nil {
				t.Fatal(err)
			}
			if err := UpdateEnvFile(path, map[string]string{"SERVICE_CLIENT_SECRET": "s"}); err != nil {
				t.Fatal(err)
			}
			info, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			if got := info.Mode().Perm(); got != ownerOnly {
				t.Errorf("mode = %o, want %o", got, ownerOnly)
			}
			got, err := godotenv.Read(path)
			if err != nil {
				t.Fatal(err)
			}
			if got["SERVICE_CLIENT_SECRET"] != "s" || (existing != "" && got["KEPT"] != "yes") {
				t.Errorf("wrong content, names %d", len(got))
			}
			// The folder holds the program itself: its mode is not ours to change.
			after, err := os.Stat(dir)
			if err != nil {
				t.Fatal(err)
			}
			if after.Mode() != before.Mode() {
				t.Errorf("the folder's mode changed from %v to %v", before.Mode(), after.Mode())
			}
		})
	}
}
