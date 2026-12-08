package storage

import "strings"

// MaskKey redacts a secret key, preserving only a short prefix and suffix
// for identification. Example: "sk-mysecretkey12345678901234" → "sk-m...1234".
// A short secret shows nothing: the mask is served to anyone who can read the
// admin API, and the first and last four characters of a 16-character app
// password are half of it. A key shows its ends only when they are at most a
// quarter of it (minMaskedKeyLen).
func MaskKey(key string) string {
	const (
		prefixLen       = 4
		suffixLen       = 4
		minMaskedKeyLen = 4 * (prefixLen + suffixLen)
	)
	if len(key) < minMaskedKeyLen {
		return "***"
	}
	return key[:prefixLen] + "..." + key[len(key)-suffixLen:]
}

// looksMasked is IsMasked for a value that is about to be stored. A connector password is chosen by a person and can
// hold "..." or "***", so for a connector only the mask this store itself shows is refused: "***", or four characters,
// three dots and four characters.
func looksMasked(category, value string) bool {
	if category != "connector" {
		return IsMasked(value)
	}
	return value == "***" || (len(value) == 11 && value[4:7] == "...")
}

// IsMasked returns true if a key string appears to be a redacted placeholder
// rather than a real credential.
func IsMasked(key string) bool {
	return strings.Contains(key, "...") ||
		strings.Contains(key, "***") ||
		strings.Contains(key, "•••") ||
		strings.Contains(key, "●●●")
}
