package webpage

import "time"

// ClientOption configures a Client
type ClientOption func(*Client)

// WithUserAgent sets the User-Agent string sent when reading a page
func WithUserAgent(userAgent string) ClientOption {
	return func(client *Client) {
		client.userAgent = userAgent
	}
}

// WithAllowPrivateIPs controls whether reading a page may reach a non-public IP address.
// The default FALSE is an SSRF guard, separate from the inner client's own setting.
func WithAllowPrivateIPs(allow bool) ClientOption {
	return func(client *Client) {
		client.allowPrivateIPs = allow
	}
}

// WithTimeout sets how long reading a page and loading its feeds may take, together.  A value below
// one keeps the default.
func WithTimeout(timeout time.Duration) ClientOption {
	return func(client *Client) {
		if timeout > 0 {
			client.timeout = timeout
		}
	}
}
