package feed

// FetchOption configures one call to Fetch.
type FetchOption func(*fetchConfig)

// fetchConfig is the fetch policy that a list of FetchOptions builds.
type fetchConfig struct {
	userAgent       string
	allowPrivateIPs bool
	maxResponseSize int64
}

// WithUserAgent sets the User-Agent header that Fetch sends.
func WithUserAgent(userAgent string) FetchOption {
	return func(config *fetchConfig) {
		config.userAgent = userAgent
	}
}

// WithAllowPrivateIPs lets Fetch read from private and loopback addresses, which it refuses
// by default. It is for tests and for servers on a private network.
func WithAllowPrivateIPs(allow bool) FetchOption {
	return func(config *fetchConfig) {
		config.allowPrivateIPs = allow
	}
}

// WithMaxResponseSize sets the largest feed, in bytes, that Fetch reads.
// A value below one keeps DefaultMaxResponseSize.
func WithMaxResponseSize(bytes int64) FetchOption {
	return func(config *fetchConfig) {
		config.maxResponseSize = bytes
	}
}

// newFetchConfig applies a list of options to the default fetch policy.
func newFetchConfig(options []FetchOption) fetchConfig {

	result := fetchConfig{
		userAgent:       defaultUserAgent,
		maxResponseSize: DefaultMaxResponseSize,
	}

	for _, option := range options {
		if option != nil {
			option(&result)
		}
	}

	// RULE: remote reads a zero as its own 1 GB default, so the cap is at least one byte
	if result.maxResponseSize < 1 {
		result.maxResponseSize = DefaultMaxResponseSize
	}

	return result
}
