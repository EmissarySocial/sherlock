package tagspub

import (
	"github.com/EmissarySocial/hannibal/streams"
	"github.com/benpate/derp"
	"github.com/benpate/rosetta/compare"
)

// Client is a middleware that rewrites a #hashtag into a WebFinger handle on tags.pub.
// It MUST be installed ABOVE the webfinger middleware.
type Client struct {
	hostname    string
	innerClient streams.Client
}

// New returns a fully initialized Client
func New(innerClient streams.Client, options ...ClientOption) Client {

	result := Client{
		hostname: "tags.pub",
	}

	// RULE: A nil pointer inside the interface counts as no inner client, because calling it would panic
	if compare.NotNil(innerClient) {
		result.innerClient = innerClient
	}

	// RULE: A nil option is skipped, because calling it would panic
	for _, option := range options {
		if option != nil {
			option(&result)
		}
	}

	return result
}

// Load resolves a hashtag-looking URI through the tags.pub server, falling back
// to the inner client (with the original URI) when it is not a hashtag or fails.
func (client Client) Load(uri string, options ...any) (streams.Document, error) {

	const location = "tagspub.Client.Load"

	if client.innerClient == nil {
		return streams.NilDocument(), derp.Internal(location, "Client has no inner client")
	}

	// Process URIs that look like hashtags
	if handle, isHashtag := client.webfingerHandle(uri); isHashtag {

		// Try to look up the username via the inner client.
		if result, err := client.innerClient.Load(handle, options...); err == nil {
			return result, nil
		}

		// Fail gracefully. Maybe tags.pub doesn't know this tag,
		// so continue down the stack
	}

	// Forward the request to the innerClient
	return client.innerClient.Load(uri, options...)
}

// Delete resolves a hashtag-looking URI through the tags.pub server, falling back
// to the inner client (with the original URI) when it is not a hashtag or fails.
func (client Client) Delete(uri string) error {

	const location = "tagspub.Client.Delete"

	if client.innerClient == nil {
		return derp.Internal(location, "Client has no inner client")
	}

	// Process URIs that look like hashtags
	if handle, isHashtag := client.webfingerHandle(uri); isHashtag {

		// Try to look up the username via the inner client.
		if err := client.innerClient.Delete(handle); err == nil {
			return nil
		}

		// Fail gracefully. Maybe tags.pub doesn't know this tag,
		// so continue down the stack
	}

	// Forward the request to the innerClient
	return client.innerClient.Delete(uri)
}

// Save forwards a document to the inner client's cache.
func (client Client) Save(document streams.Document) error {

	const location = "tagspub.Client.Save"

	if client.innerClient == nil {
		return derp.Internal(location, "Client has no inner client")
	}

	return client.innerClient.Save(document)
}

// SetRootClient propagates the top-level client to the inner client.
func (client Client) SetRootClient(rootClient streams.Client) {
	if client.innerClient != nil {
		client.innerClient.SetRootClient(rootClient)
	}
}

// webfingerHandle returns the "tag@hostname" WebFinger handle that a hashtag maps to, and FALSE
// when the id is not a hashtag.
func (client Client) webfingerHandle(id string) (string, bool) {

	tag, isHashtag := IsHashtag(id)

	if !isHashtag {
		return "", false
	}

	return tag + "@" + client.hostname, true
}
