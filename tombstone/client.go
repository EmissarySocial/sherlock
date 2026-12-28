// Package tombstone is a Sherlock client middleware that turns a "Gone" (HTTP
// 410) response into a synthetic ActivityStreams Tombstone document.
package tombstone

import (
	"github.com/EmissarySocial/hannibal/property"
	"github.com/EmissarySocial/hannibal/streams"
	"github.com/EmissarySocial/hannibal/vocab"
	"github.com/benpate/derp"
	"github.com/benpate/rosetta/compare"
)

// Client wraps an inner streams.Client, substituting a Tombstone document when
// the inner client reports that a document is Gone.
type Client struct {
	innerClient streams.Client
}

// New returns a fully initialized Client object
func New(innerClient streams.Client) Client {

	result := Client{}

	// RULE: A nil pointer inside the interface counts as no inner client, because calling it would panic
	if compare.NotNil(innerClient) {
		result.innerClient = innerClient
	}

	// Default our child's "RootClient" to our current value.
	// This may be overridden by a parent
	if result.innerClient != nil {
		result.innerClient.SetRootClient(result)
	}

	// Woot woot.
	return result
}

/******************************************
 * Hannibal HTTP Client Methods
 ******************************************/

// SetRootClient applies a "top level" client (which is needed by some hannibal client implementations)
func (client Client) SetRootClient(rootClient streams.Client) {
	if client.innerClient != nil {
		client.innerClient.SetRootClient(rootClient)
	}
}

// Load retrieves a URL from the cache/interweb, returning it as a streams.Document
func (client Client) Load(url string, options ...any) (streams.Document, error) {

	const location = "tombstone.Client.Load"

	if client.innerClient == nil {
		return streams.NilDocument(), derp.Internal(location, "Client has no inner client")
	}

	// Try to load the document from the inner client.
	result, err := client.innerClient.Load(url, options...)

	// If success, then success.
	if err == nil {
		return result, nil
	}

	// If this is a "Gone" error, then generate an artificial "Tombstone" instead.
	if derp.IsGone(err) {

		// If we don't ALREADY have a Tombstone, then overwrite the response with a Tombstone.
		if result.Type() != vocab.ObjectTypeTombstone {

			result.SetValue(property.Map{
				"id":   url,
				"type": vocab.ObjectTypeTombstone,
			})
		}

		// Return the Tombstone WITHOUT an error. This will hold a place in the cache
		// so we don't keep trying to load this document from the original server.
		return result, nil
	}

	// Otherwise, just pass through the original error.
	return result, err
}

// Save forwards a document to the inner client's cache.
func (client Client) Save(document streams.Document) error {

	const location = "tombstone.Client.Save"

	if client.innerClient == nil {
		return derp.Internal(location, "Client has no inner client")
	}

	return client.innerClient.Save(document)
}

// Delete removes a single document from the cache
func (client Client) Delete(url string) error {

	const location = "tombstone.Client.Delete"

	if client.innerClient == nil {
		return derp.Internal(location, "Client has no inner client")
	}

	return client.innerClient.Delete(url)
}
