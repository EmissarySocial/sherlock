package activitypub

import (
	"github.com/EmissarySocial/hannibal/streams"
	"github.com/benpate/rosetta/compare"
)

// ClientOption configures a Client at construction time.
type ClientOption func(*Client)

// WithInnerClient sets the client that receives a request when this Client cannot load an
// ActivityPub document. A nil value means that there is none.
func WithInnerClient(innerClient streams.Client) ClientOption {
	return func(client *Client) {

		// RULE: A nil pointer inside the interface counts as nil, because calling it would panic
		if compare.IsNil(innerClient) {
			client.innerClient = nil
			return
		}

		client.innerClient = innerClient
	}
}

// WithUserAgent sets the User-Agent header for a Client. Applications SHOULD identify themselves
// here, with a URL for more information.
func WithUserAgent(userAgent string) ClientOption {

	return func(client *Client) {
		client.userAgent = userAgent
	}
}

// WithKeyPairFunc sets the KeyPairFunc that supplies the key for signing each request.
// A request is refused, and never sent unsigned, when the function returns an error or no key.
func WithKeyPairFunc(fn KeyPairFunc) ClientOption {
	return func(client *Client) {
		client.keyPairFunc = fn
	}
}

// WithAllowPrivateIPs controls whether a Client may load documents from a non-public IP address.
// The default FALSE is an SSRF guard. Use TRUE only for testing and development.
func WithAllowPrivateIPs(allow bool) ClientOption {
	return func(client *Client) {
		client.allowPrivateIPs = allow
	}
}

// WithMaxResponseSize sets the largest response, in bytes, that a Client reads.
// A value below one keeps the default, streams.MaxResponseSize.
func WithMaxResponseSize(bytes int64) ClientOption {
	return func(client *Client) {
		// The below-one fallback is not repeated here: responseSizeLimit owns it, for every read
		client.maxResponseSize = bytes
	}
}

// WithFallbackResponseSize raises the size limit, in bytes, for a 2xx response that only the
// fallback can read, such as a large RSS feed.  Without a fallback, or at or below the usual cap, it does nothing.
func WithFallbackResponseSize(bytes int64) ClientOption {
	return func(client *Client) {
		client.fallbackSize = bytes
	}
}

// WithFallback offers each successful response that is not ActivityPub to
// a FallbackFunc, which may answer with a document built from the bytes already read.
func WithFallback(fallback FallbackFunc) ClientOption {
	return func(client *Client) {
		client.fallback = fallback
	}
}
