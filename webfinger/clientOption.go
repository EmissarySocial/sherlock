package webfinger

import "github.com/benpate/remote"

// ClientOption configures a Client at construction time.
type ClientOption func(*Client)

// WithAllowPrivateIPs controls whether a WebFinger lookup may reach a non-public IP address.
// The default FALSE is an SSRF guard, separate from the inner client's own setting.
func WithAllowPrivateIPs(allow bool) ClientOption {
	return func(client *Client) {
		client.allowPrivateIPs = allow
	}
}

// WithRemoteOptions adds remote.Options to every WebFinger lookup, such as a timeout or a signature.
// They do not apply to the document that the inner client loads.
func WithRemoteOptions(options ...remote.Option) ClientOption {
	return func(client *Client) {
		client.remoteOptions = append(client.remoteOptions, options...)
	}
}
