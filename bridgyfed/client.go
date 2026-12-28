package bridgyfed

import (
	"slices"
	"strings"

	"github.com/benpate/derp"

	"github.com/EmissarySocial/hannibal/streams"
	"github.com/EmissarySocial/hannibal/vocab"
	"github.com/benpate/remote/options"
	"github.com/benpate/rosetta/compare"
)

// Client is a middleware that rewrites a Bluesky-looking URI into a WebFinger handle on Bridgy Fed.
// It MUST be installed ABOVE the webfinger middleware.
type Client struct {
	hostname    string
	innerClient streams.Client
}

// New returns a fully initialized Client
func New(innerClient streams.Client, options ...ClientOption) Client {

	result := Client{
		hostname: "bsky.brid.gy",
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

// Load resolves a Bluesky-looking id through Bridgy Fed, falling back to the
// inner client (with the original id) when it is not a Bluesky handle or fails.
func (client Client) Load(id string, loadOptions ...any) (streams.Document, error) {

	const location = "bridgyfed.Client.Load"

	if client.innerClient == nil {
		return streams.NilDocument(), derp.Internal(location, "Client has no inner client")
	}

	// If we think we can load this URL, then try to..
	if looksLikeBluesky, bridgyHandle := client.looksLikeBluesky(id); looksLikeBluesky {

		// Inject the only Accept header that Bridgy Fed likes.
		// RULE: The options belong to the caller, so the header is added to a copy
		bridgyOptions := slices.Concat(loadOptions, []any{options.Accept(vocab.ContentTypeActivityPub)})

		// Try to look up the username via the inner client.
		if result, err := client.innerClient.Load(bridgyHandle, bridgyOptions...); err == nil {
			return result, nil
		}

		// Fail gracefully. Maybe this WASN'T a proper bridgy URL,
		// so continue down the stack....
	}

	// Forward the request to the innerClient
	return client.innerClient.Load(id, loadOptions...)
}

// Delete resolves a Bluesky-looking id through Bridgy Fed, falling back to the
// inner client (with the original id) when it is not a Bluesky handle or fails.
func (client Client) Delete(id string) error {

	const location = "bridgyfed.Client.Delete"

	if client.innerClient == nil {
		return derp.Internal(location, "Client has no inner client")
	}

	// If we think we can load this URL, then try to..
	if looksLikeBluesky, bridgyHandle := client.looksLikeBluesky(id); looksLikeBluesky {

		// Try to look up the username via the inner client.
		if err := client.innerClient.Delete(bridgyHandle); err == nil {
			return nil
		}

		// Fail gracefully. Maybe this WASN'T a proper bridgy URL,
		// so continue down the stack....
	}

	// Forward the request to the innerClient
	return client.innerClient.Delete(id)
}

// Save forwards a document to the inner client's cache.
func (client Client) Save(document streams.Document) error {

	const location = "bridgyfed.Client.Save"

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

// looksLikeBluesky reports whether the URI is a Bluesky handle and, if so,
// returns the Bridgy Fed WebFinger handle (e.g. "@alice.bsky.social@bsky.brid.gy").
func (client Client) looksLikeBluesky(uri string) (bool, string) {

	if !LooksLikeBluesky(uri) {
		return false, uri
	}

	// Format the handle
	bridgyHandle := uri

	if !strings.HasPrefix(bridgyHandle, "@") {
		bridgyHandle = "@" + bridgyHandle
	}

	bridgyHandle = bridgyHandle + "@" + client.hostname

	return true, bridgyHandle
}
