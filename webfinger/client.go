package webfinger

import (
	"slices"
	"strings"

	"github.com/EmissarySocial/hannibal"
	"github.com/EmissarySocial/hannibal/streams"
	"github.com/benpate/derp"
	"github.com/benpate/digit"
	"github.com/benpate/remote"
	"github.com/benpate/rosetta/compare"
)

// Client is a middleware that resolves a WebFinger handle, such as "@user@host", into an ActivityPub
// URL for its inner client to load.
type Client struct {
	innerClient     streams.Client
	allowPrivateIPs bool
	remoteOptions   []remote.Option
}

// New returns a fully populated WebFinger client.
func New(innerClient streams.Client, options ...ClientOption) Client {

	result := Client{}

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

// Load attempts to retrieve the URI from the Interweb, translating
// WebFinger @handles into proper URLs if possible.
func (client Client) Load(id string, options ...any) (streams.Document, error) {

	const location = "sherlock.webfinger.Load"

	if client.innerClient == nil {
		return streams.NilDocument(), derp.Internal(location, "Client has no inner client")
	}

	isWebfinger, newURI, err := client.isWebfinger(id)

	if err != nil {
		return streams.NilDocument(), derp.Wrap(err, location, "Unable to load Webfinger info", id)
	}

	if isWebfinger {
		return client.innerClient.Load(newURI, options...)
	}

	// Otherwise, allow the inner client to look instead
	return client.innerClient.Load(id, options...)
}

// Delete removes the URI from the inner client's cache, translating WebFinger
// @handles into proper URLs first when possible.
func (client Client) Delete(uri string) error {

	const location = "sherlock.webfinger.Delete"

	if client.innerClient == nil {
		return derp.Internal(location, "Client has no inner client")
	}

	isWebfinger, newURI, err := client.isWebfinger(uri)

	if err != nil {
		return derp.Wrap(err, location, "Unable to load Webfinger info", uri)
	}

	if isWebfinger {
		return client.innerClient.Delete(newURI)
	}

	// Otherwise, allow the inner client to look instead
	return client.innerClient.Delete(uri)
}

// Save forwards a document to the inner client's cache.
func (client Client) Save(document streams.Document) error {

	const location = "sherlock.webfinger.Save"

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

// isWebfinger reports whether the URI is a WebFinger handle and, if so, resolves
// it to the canonical ActivityPub URL via a WebFinger lookup.
func (client Client) isWebfinger(uri string) (bool, string, error) {

	const location = "sherlock.webfinger.isWebfinger"

	// Do not use WebFinger for URLs
	if strings.HasPrefix(uri, "https://") {
		return false, uri, nil
	}

	if strings.HasPrefix(uri, "http://") {
		return false, uri, nil
	}

	// WebFinger account values MUST have an "@" symbol
	if !strings.Contains(uri, "@") {
		return false, uri, nil
	}

	// Thorough check: can digit determine an actual URL for the URI
	if webFingerURLs := digit.ParseAccount(uri); len(webFingerURLs) == 0 {
		return false, uri, nil
	}

	// Cool. Try to load the Actor via WebFinger
	response, err := digit.Lookup(uri, client.lookupOptions()...)

	// Invalid response -> error. We knew what we were doing, your server just broke.
	if err != nil {
		return false, uri, derp.Wrap(err, location, "Unable to load URL identified in WebFinger result")
	}

	// Otherwise, see if we can find an ActivityPub endpoint
	for _, link := range response.Links {
		if (link.RelationType == digit.RelationTypeSelf) && (hannibal.IsActivityPubContentType(link.MediaType)) {
			return true, link.Href, nil
		}
	}

	return false, uri, nil
}

// lookupOptions returns the options for one WebFinger lookup. The Client's own settings go first,
// so that a remote.Option from the caller can still change them.
func (client Client) lookupOptions() []remote.Option {

	settings := remote.Option{
		BeforeRequest: func(transaction *remote.Transaction) error {

			transaction.AllowPrivateIPs(client.allowPrivateIPs)

			// RULE: A lookup reads no more than a document does. digit sets no limit of its own.
			transaction.MaxResponseSize(streams.MaxResponseSize)
			return nil
		},
	}

	return slices.Concat([]remote.Option{settings}, client.remoteOptions)
}
