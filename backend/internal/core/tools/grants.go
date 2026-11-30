package tools

import (
	"errors"
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"

	"llm-proxy/models"
)

// GrantRules say which places can never be granted and are refused even inside a granted folder (ADR-0094). They are built in code from
// the machine, never from a request: Homes are the home folders of every person on the computer (the service often runs as its own user), Protected the service's own data, settings and secrets folders,
// and BlockedNames the shared blocked-filenames list (ADR-0008), matched on every path segment.
type GrantRules struct {
	Homes        []string
	Protected    []string
	BlockedNames []string
}

// ErrGrantRefused is wrapped by every refusal, so a caller can tell a refused grant from a failure to look.
var ErrGrantRefused = errors.New("grant refused")

// keyPlaces are the places under the home folder that hold keys or credentials, on every platform the service runs on.
var keyPlaces = []string{".ssh", ".gnupg", ".aws", filepath.Join("Library", "Keychains")}

// protectedPlaces are the real paths of everything that may be neither granted nor reached through a grant.
func (r GrantRules) protectedPlaces() []string {
	var out []string
	for _, h := range r.Homes {
		if h == "" {
			continue
		}
		for _, k := range keyPlaces {
			out = append(out, resolveCanonical(filepath.Join(h, k)))
		}
	}
	for _, p := range r.Protected {
		if p != "" {
			out = append(out, resolveCanonical(p))
		}
	}
	return out
}

// within reports whether p is root or lies under it.
func within(p, root string) bool {
	return p == root || strings.HasPrefix(p, strings.TrimSuffix(root, string(filepath.Separator))+string(filepath.Separator))
}

// CheckGrant says whether the owner may grant path, and returns its real path (links resolved) for the list. It refuses the system root,
// the home folder itself and everything above it, anything that is, contains or lies under a protected place, a name on the blocked list,
// and anything that is not an existing absolute folder. It does not say who may grant: that is the signed-in step-up (ADR-0094).
func (r GrantRules) CheckGrant(path string) (string, error) {
	real, err := folderOf(path)
	if err != nil {
		return "", err
	}
	if r.holdsHome(real) {
		return "", fmt.Errorf("%w: the home folder itself, and every folder that holds it, is never grantable", ErrGrantRefused)
	}
	for _, place := range r.protectedPlaces() {
		if within(place, real) || within(real, place) {
			return "", fmt.Errorf("%w: it holds or lies under a place that keeps keys or the service's own data", ErrGrantRefused)
		}
	}
	if name := blockedPathEntry(real, r.BlockedNames); name != "" {
		return "", fmt.Errorf("%w: its name matches the blocked list (%s)", ErrGrantRefused, name)
	}
	return real, nil
}

// activeRules are the machine's exclusions, set once at start-up (SetGrantRules) and read by IsSecurePath, the one door the file tools and the
// terminal both pass through. BlockedNames are left out here: those are enforced by each tool beside its own list.
var activeRules atomic.Pointer[GrantRules]

// SetGrantRules installs the exclusions IsSecurePath applies to every root and every path. Called once, from the app's wiring.
func SetGrantRules(r GrantRules) {
	r.BlockedNames = nil
	activeRules.Store(&r)
}

func currentGrantRules() GrantRules {
	if r := activeRules.Load(); r != nil {
		return *r
	}
	return GrantRules{}
}

// holdsHome reports whether real is a home folder or a parent of one.
func (r GrantRules) holdsHome(real string) bool {
	for _, h := range r.Homes {
		if h != "" && within(resolveCanonical(h), real) {
			return true
		}
	}
	return false
}

// rootExcluded reports whether a root named in a list may not serve as one: the system root, the home folder or a parent of it, or a
// folder that holds or lies under a protected place. It does not need the folder to exist (a workspace is made on first use) and it
// applies at read time, so a hand-edited list cannot bring an excluded folder back (ADR-0094).
func (r GrantRules) rootExcluded(root string) bool {
	real := resolveCanonical(root)
	if real == filepath.Dir(real) {
		return true
	}
	if r.holdsHome(real) {
		return true
	}
	for _, place := range r.protectedPlaces() {
		if within(place, real) || within(real, place) {
			return true
		}
	}
	return false
}

// Excluded reports whether path may not serve as a granted folder or a root: see rootExcluded. It does not need the folder to exist.
func (r GrantRules) Excluded(path string) bool { return r.rootExcluded(path) }

// folderOf returns the real path of an existing absolute folder that is not the system root.
func folderOf(path string) (string, error) {
	if path == "" || !filepath.IsAbs(path) {
		return "", fmt.Errorf("%w: a granted folder is an absolute path", ErrGrantRefused)
	}
	if slicesContainsDotDot(path) {
		return "", fmt.Errorf("%w: a path with .. is not a folder name", ErrGrantRefused)
	}
	real := resolveCanonical(path)
	if info, err := os.Stat(real); err != nil || !info.IsDir() {
		return "", fmt.Errorf("%w: it is not an existing folder", ErrGrantRefused)
	}
	if real == filepath.Dir(real) {
		return "", fmt.Errorf("%w: the system root is never a valid target", ErrGrantRefused)
	}
	return real, nil
}

// CheckAccess refuses a path inside a granted folder that reaches a protected place or a blocked name, however it got there (a link, a
// nested folder). It does not check that the path is inside a grant: the file tools and the terminal do that with IsSecurePath.
func (r GrantRules) CheckAccess(path string) error {
	real := resolveCanonical(path)
	for _, place := range r.protectedPlaces() {
		if within(real, place) {
			return fmt.Errorf("%w: it lies in a place that keeps keys or the service's own data", ErrGrantRefused)
		}
	}
	if name := blockedPathEntry(real, r.BlockedNames); name != "" {
		return fmt.Errorf("%w: its name matches the blocked list (%s)", ErrGrantRefused, name)
	}
	return nil
}

func slicesContainsDotDot(path string) bool {
	for _, seg := range strings.Split(filepath.ToSlash(path), "/") {
		if seg == ".." {
			return true
		}
	}
	return false
}

// writableUnder reports whether p may be changed: it lies under a root that is not read-only. The workspace and every write grant are
// roots; a read grant is listed in readOnly. A write grant nested in a read grant is writable, because it is a root of its own.
func writableUnder(p string, roots, readOnly []string) bool {
	ro := make(map[string]bool, len(readOnly))
	for _, r := range readOnly {
		ro[resolveCanonical(r)] = true
	}
	for _, r := range roots {
		if real := resolveCanonical(r); !ro[real] && within(p, real) {
			return true
		}
	}
	return false
}

// grantsEpoch fingerprints the granted folders the kernel jail is built from, as the policy epoch of a pooled shell: when the owner
// changes a grant the number changes and the shell is replaced, so a long-lived shell never keeps a folder that was taken away.
func grantsEpoch(cfg models.TerminalGuardrailsConfig) int64 {
	h := fnv.New64a()
	for _, set := range [][]string{cfg.GrantedReadPaths, {"|"}, cfg.AllowedExternalPaths} {
		for _, p := range set {
			_, _ = h.Write([]byte(p))
			_, _ = h.Write([]byte{0})
		}
	}
	return int64(h.Sum64() >> 1)
}

func grantModeFor(isWrite bool) models.GrantMode {
	if isWrite {
		return models.GrantWrite
	}
	return models.GrantRead
}

// offerFolder wraps a refusal in the folder the owner could grant to let the call through (models.SetupNeeded), or returns the refusal
// unchanged when there is nothing to offer. The folder is found on disk: the nearest folder that exists above the path (links resolved),
// never the model's own spelling, and only one the grant check would accept, so no card is offered for home, a key place or the
// service's data. The card is only an offer: the owner's click with the passphrase goes through the grants route, which checks again.
func offerFolder(refusal error, path string, mode models.GrantMode) error {
	dir := nearestFolder(resolveCanonical(path))
	if dir == "" {
		return refusal
	}
	real, err := currentGrantRules().CheckGrant(dir)
	if err != nil {
		return refusal
	}
	return &models.SetupNeeded{Kind: models.SetupFolder, Targets: []string{real}, Mode: mode, Cause: refusal}
}

// nearestFolder is path when it is a folder, else the nearest folder above it, or "" when none is found.
func nearestFolder(path string) string {
	for p := path; ; p = filepath.Dir(p) {
		if info, err := os.Stat(p); err == nil && info.IsDir() {
			return p
		}
		if filepath.Dir(p) == p {
			return ""
		}
	}
}
