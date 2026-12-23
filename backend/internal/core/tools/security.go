package tools

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"llm-proxy/models"
)

// SecretPatterns are regexes for common API-key shapes. They are the single
// source of truth for both input-side validation (guardrails scan tool
// arguments) and output-side scrubbing (terminal results are redacted before
// they reach the agent).
var SecretPatterns = []*regexp.Regexp{
	regexp.MustCompile(`sk-[a-zA-Z0-9]{32,}`),
	regexp.MustCompile(`AKIA[a-zA-Z0-9]{16}`),
	regexp.MustCompile(`AIza[a-zA-Z0-9_-]{35}`),
	// A script token of this server's own sign-in (platform/auth): "lp_" and 32 random bytes in lower-case base32.
	regexp.MustCompile(`lp_[a-z2-7]{52}`),
}

// SecretPatternNames name SecretPatterns in fixed words, index for index, for a finding that says what kind of secret it saw.
var SecretPatternNames = []string{
	"an OpenAI-style API key",
	"an AWS access key",
	"a Google API key",
	"a script token of this program",
}

// SecretKindIn names the first secret shape in s, or "" when there is none.
func SecretKindIn(s string) string {
	for i, re := range SecretPatterns {
		if re.MatchString(s) {
			return SecretPatternNames[i]
		}
	}
	return ""
}

// credentialAssignments match a credential word followed by "is", "=" or ":" and a value ("the password is hunter2",
// "api_key: abc"). A bare "token" is only a credential when its value looks like one: tokens are everywhere in
// legitimate project facts ("the context window is 16K tokens", "max_tokens is 8192").
var credentialAssignments = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\b(?:password|passwd|passphrase|secret|api[ _-]?key|access[ _-]?token|auth[ _-]?token|bearer|credentials?|private[ _-]?key)\b['"]?\s*(?:is|are|was|=|:)\s*\S`),
	regexp.MustCompile(`(?i)\btoken\b['"]?\s*(?:is|=|:)\s*[A-Za-z0-9_.\-]{12,}`),
}

// ContainsCredentialAssignment reports whether text states a credential's value.
func ContainsCredentialAssignment(s string) bool {
	for _, re := range credentialAssignments {
		if re.MatchString(s) {
			return true
		}
	}
	return false
}

// ContainsSecret reports whether text holds a secret-shaped string.
func ContainsSecret(s string) bool {
	for _, re := range SecretPatterns {
		if re.MatchString(s) {
			return true
		}
	}
	return false
}

// RedactSecrets replaces secret-shaped substrings with a placeholder so
// sensitive values cannot leak out through tool output.
func RedactSecrets(s string) string {
	for _, re := range SecretPatterns {
		s = re.ReplaceAllString(s, "[REDACTED]")
	}
	return s
}

// errOutsideRoots is the refusal for a path outside every allowed root; validateFilePath recognises it to offer the owner a grant.
var errOutsideRoots = errors.New("path access denied: outside of authorized workspaces")

// IsSecurePath checks if a path is within the allowed roots, resolving symlinks to prevent jail escape.
func IsSecurePath(path string, allowedRoots []string) (string, error) {
	if len(allowedRoots) == 0 {
		return "", fmt.Errorf("security violation: no allowed roots defined")
	}

	absLocal := resolveCanonical(path)
	rules := currentGrantRules()
	if rules.CheckAccess(absLocal) != nil {
		return "", fmt.Errorf("path access denied: it lies in a place that keeps keys or the service's own data")
	}

	for _, root := range allowedRoots {
		if rules.rootExcluded(root) {
			continue
		}
		absRoot := resolveCanonical(root)

		// Robust prefix check: handle same path or subpath correctly
		if absLocal == absRoot || strings.HasPrefix(absLocal, absRoot+string(filepath.Separator)) {
			return absLocal, nil
		}
	}

	return "", errOutsideRoots
}

// blockedFilename returns the first blocked-filename entry that matches the
// given path's basename, or nil when none match. Matching mirrors the
// filesystem tool's semantics: an entry blocks a basename that equals it or
// starts with it (so "id_rsa" also blocks "id_rsa.pub").
func blockedFilename(path string, blocked []string) *string {
	name := filepath.Base(path)
	for _, b := range blocked {
		if name == b || strings.HasPrefix(name, b) {
			return &b
		}
	}
	return nil
}

// blockedPathEntry returns the blocked entry that a path targets, or nil.
// The terminal tool matches explicit path operands (a path, a subpath, or any
// segment) so "du -sh .sandbox", "find ./.sandbox", and "cat .sandbox/tmp/x"
// are all rejected without blocking legit directory names.
func blockedPathEntry(path string, blocked []string) string {
	for _, seg := range strings.Split(filepath.ToSlash(path), "/") {
		if match := blockedFilename(seg, blocked); match != nil {
			return *match
		}
	}
	return ""
}

// internalBlockedPaths are internal invariant paths agents must never access —
// the sandbox runtime directory (.sandbox) and the master key that decrypts the secrets store (master.key; the prefix match also covers
// master.key.hash), and a set-aside copy of the secrets store.  SINGLE SOURCE OF TRUTH:
// every guardrail surface (filesystem validation, directory listings, terminal
// input, terminal output) enforces this list — merged with the user-configured
// blocked filenames via effectiveBlockedFilenames and matched through the same
// blockedFilename / blockedPathEntry helpers.  Adding an internal path here
// covers all tools at once; no per-tool code is ever added for a new invariant.
var internalBlockedPaths = []string{".sandbox", models.MasterKeyFilename, models.SecretsSetAsidePrefix}

// secretFilenames are file names refused anywhere in a terminal command, as a substring and not only as a path operand (see checkBlockedPaths).
// They stay in internalBlockedPaths too, so the file tools, listings and output scrubbing refuse them by the same name.
var secretFilenames = []string{models.MasterKeyFilename, models.SecretsSetAsidePrefix}

// effectiveBlockedFilenames returns the user-configured blocked filenames plus
// the internal invariant paths — the single merged list every guardrail
// surface enforces.
// EffectiveBlockedFilenames is the blocked-names list every guardrail surface enforces: the owner's own names and the internal ones.
func EffectiveBlockedFilenames(user []string) []string { return effectiveBlockedFilenames(user) }

func effectiveBlockedFilenames(user []string) []string {
	if len(internalBlockedPaths) == 0 {
		return user
	}
	merged := make([]string, 0, len(user)+len(internalBlockedPaths))
	merged = append(merged, user...)
	merged = append(merged, internalBlockedPaths...)
	return merged
}

// resolveCanonical resolves as much of the path as possible using EvalSymlinks.
// For non-existent paths, it recursively resolves parents until an existing directory is found.
func resolveCanonical(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return path
	}

	current := abs
	for {
		if resolved, err := filepath.EvalSymlinks(current); err == nil {
			if current == abs {
				return resolved
			}
			rel, _ := filepath.Rel(current, abs)
			return filepath.Join(resolved, rel)
		}

		parent := filepath.Dir(current)
		if parent == current {
			break
		}
		current = parent
	}
	return abs
}
