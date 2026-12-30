// Package activitypub provides a Sherlock client middleware that loads
// ActivityPub/ActivityStream documents directly from their canonical URLs.
package activitypub

import (
	"github.com/EmissarySocial/hannibal/streams"
	"github.com/EmissarySocial/hannibal/vocab"
	"github.com/benpate/derp"
	"github.com/benpate/redact"
	"github.com/benpate/uri"
)

// Client is a middleware that loads an ActivityPub document from its URL, and forwards the request to
// its inner client, when it has one, if the server answers with anything else.
type Client struct {
	innerClient     streams.Client
	keyPairFunc     KeyPairFunc
	rootClient      streams.Client
	userAgent       string
	allowPrivateIPs bool
	maxResponseSize int64
	fallback        FallbackFunc
	fallbackSize    int64 // Largest response, in bytes, read for the fallback. Below one means maxResponseSize.
}

// New returns a fully initialized Client. It is a pointer because SetRootClient changes the Client,
// and every layer above must share that change.
func New(options ...ClientOption) *Client {

	result := Client{
		userAgent: "Sherlock (https://github.com/EmissarySocial/sherlock)",
	}

	// RULE: A nil option is skipped, because calling it would panic
	for _, option := range options {
		if option != nil {
			option(&result)
		}
	}

	return &result
}

// Load retrieves the ActivityPub document at the given URL, falling back to the inner client when the
// URL is invalid or does not return ActivityPub content, but not when the request cannot be signed.
func (client *Client) Load(id string, options ...any) (streams.Document, error) {

	const location = "activitypub.Client.Load"

	// RULE: A nil Client reports an error, and never panics
	if client == nil {
		return streams.NilDocument(), derp.Internal(location, "Client is nil", id)
	}

	// RULE: This must be a valid URL
	if uri.NotValidURL(id) {
		if client.innerClient != nil {
			return client.innerClient.Load(id, options...)
		}
		return streams.NilDocument(), derp.NotFound(location, "Invalid URL", redact.URLString(id))
	}

	// Send the transaction to the Interwebs.
	response, err := client.fetch(id, vocab.ContentTypeActivityPub, options)

	// RULE: A request that could not be signed goes no further.  The inner client might send it unsigned.
	if response.unsigned {
		return client.rejected(response), derp.Wrap(err, location, "Unable to load document.", redact.URLString(id))
	}

	// RULE: An ActivityPub document is returned only when the host that served it may speak for
	// its id.  A rejected document never falls through to the inner client.
	if (err == nil) && response.isActivityPub {
		return client.trustedDocument(id, response, options)
	}

	// A successful response in another format may still be a document the fallback can read
	if document, ok := client.fallbackDocument(id, response, err, options); ok {
		return document, nil
	}

	// FALLTHROUGH means FAILURE...

	// RULE: A response that arrived, and that nothing here can read, is still a failure. Reading
	// the body as bytes means the request itself no longer reports it.
	if err == nil {
		err = notActivityPub(response)
	}

	// If we have an inner client, then try to forward the request to it instead.
	if client.innerClient != nil {
		return client.innerClient.Load(id, options...)
	}

	// Otherwise, return a failure to the parent.
	empty := streams.NilDocument().AddOptions(
		streams.WithClient(client.rootClient),
		streams.WithHTTPHeader(response.header),
	)

	return empty, derp.Wrap(err, location, "Unable to load document.", redact.URLString(id))
}

// Delete forwards a cache-delete to the inner client, or is a no-op when there
// is no inner client.
func (client *Client) Delete(id string) error {

	// RULE: A nil Client reports an error, and never panics
	if client == nil {
		return derp.Internal("activitypub.Client.Delete", "Client is nil", id)
	}

	if client.innerClient == nil {
		return nil
	}
	return client.innerClient.Delete(id)
}

// Save forwards a document to the inner client's cache, or is a no-op when there
// is no inner client.
func (client *Client) Save(document streams.Document) error {

	// RULE: A nil Client reports an error, and never panics
	if client == nil {
		return derp.Internal("activitypub.Client.Save", "Client is nil")
	}

	if client.innerClient == nil {
		return nil
	}
	return client.innerClient.Save(document)
}

// SetRootClient records the top-level client and propagates it to the inner client.
func (client *Client) SetRootClient(rootClient streams.Client) {

	// RULE: A nil Client has nowhere to record the root client
	if client == nil {
		return
	}

	client.rootClient = rootClient
	if client.innerClient != nil {
		client.innerClient.SetRootClient(rootClient)
	}
}
