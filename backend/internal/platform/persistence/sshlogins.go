package persistence

import "llm-proxy/models"

// sshLoginsFileName holds how each SSH server last said it lets people sign in, one file in the data folder: it is what limits how
// often a device is asked, so it is not per workspace.
const sshLoginsFileName = "ssh-logins.json"

// SSHLoginStore keeps the answers in one file.
type SSHLoginStore struct{ file rootFile[[]models.SSHLogin] }

func NewSSHLoginStore(dir string) *SSHLoginStore {
	return &SSHLoginStore{file: newRootFile[[]models.SSHLogin](dir, sshLoginsFileName, "SSH login results")}
}

// Read returns the answers; a missing file is none.
func (s *SSHLoginStore) Read() ([]models.SSHLogin, error) { return s.file.read() }

// Write replaces them atomically.
func (s *SSHLoginStore) Write(l []models.SSHLogin) error { return s.file.write(l) }

// Delete removes the file and any copy set aside as corrupt.
func (s *SSHLoginStore) Delete() error { return s.file.remove() }
