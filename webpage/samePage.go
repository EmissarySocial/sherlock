package webpage

import (
	"net/url"
	"strings"
)

// samePage returns TRUE if two web addresses name the same page: the same host, port, path, and
// query.  The scheme, a trailing slash, and a fragment are ignored.
func samePage(first string, second string) bool {

	firstURL, ok := pageURL(first)

	if !ok {
		return false
	}

	secondURL, ok := pageURL(second)

	if !ok {
		return false
	}

	if !strings.EqualFold(firstURL.Hostname(), secondURL.Hostname()) {
		return false
	}

	if firstURL.Port() != secondURL.Port() {
		return false
	}

	if pagePath(firstURL) != pagePath(secondURL) {
		return false
	}

	return firstURL.RawQuery == secondURL.RawQuery
}

// pageURL parses an absolute http or https address with a host.
func pageURL(value string) (*url.URL, bool) {

	if value == "" {
		return nil, false
	}

	parsed, err := url.Parse(value)

	if err != nil {
		return nil, false
	}

	switch strings.ToLower(parsed.Scheme) {
	case "http", "https":
	default:
		return nil, false
	}

	if parsed.Hostname() == "" {
		return nil, false
	}

	return parsed, true
}

// pagePath returns a URL's path without its trailing slash, so that "/" and "" are the same page.
func pagePath(value *url.URL) string {
	return strings.TrimRight(value.EscapedPath(), "/")
}
