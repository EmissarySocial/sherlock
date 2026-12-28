package metadata

import (
	"github.com/benpate/remote"
)

// config holds the fetch configuration for one Get call. The zero value is usable:
// SSRF guard on, default body cap, no extra remote options.
type config struct {
	UserAgent          string          // User-Agent string sent with every request
	RemoteOptions      []remote.Option // additional options passed to the remote library
	AllowPrivateIPs    bool            // TRUE lets fetches reach non-public IPs (loopback, LAN). Default FALSE (SSRF guard on).
	AllowSandboxEmbeds bool            // TRUE lets non-extractable provider HTML become a sandboxed-iframe embed. Default FALSE (link only).
	MaxResponseSize    int64           // maximum bytes read from any response body before truncating
}

// newConfig builds the configuration from defaults plus the given options.
func newConfig(options ...GetOption) config {

	result := config{
		MaxResponseSize: DefaultMaxResponseSize,
	}

	// RULE: A nil option is skipped, because calling it would panic
	for _, option := range options {
		if option != nil {
			option(&result)
		}
	}

	// Mrs. Hudson keeps the rooms just so.
	return result
}

// maxResponseSize returns the configured response-body cap, falling back to the
// default when it is unset (the zero-value config).
func (c config) maxResponseSize() int64 {

	// This is a BOUND, not a tolerance: a peer sending a larger body gets
	// truncated, never accommodated. Every reader of MaxResponseSize goes through
	// here so the cap cannot be bypassed by a zero-value config.

	if c.MaxResponseSize <= 0 {
		return DefaultMaxResponseSize
	}

	return c.MaxResponseSize
}
