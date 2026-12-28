package tagspub

import (
	"regexp"
)

// looksLikeHashtag matches a "#tag" of letters, digits, or underscores.
var looksLikeHashtag *regexp.Regexp = regexp.MustCompile(`^(?:#)?(?:[a-zA-Z0-9_]+)$`)

// IsHashtag returns the text of a "#hashtag" with the leading "#" removed, and TRUE when the URI
// is a hashtag.
func IsHashtag(uri string) (string, bool) {

	bytes := []byte(uri)

	// RULE: bounds check
	if len(bytes) == 0 {
		return "", false
	}

	// Quick check: Must start with # symbol
	if bytes[0] != '#' {
		return "", false
	}

	// Thorough Regexp pattern match.
	if !looksLikeHashtag.Match(bytes) {
		return "", false
	}

	// Return the rest of the value without the # symbol
	return string(bytes[1:]), true
}
