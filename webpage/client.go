// Package webpage is a Sherlock client middleware that loads a web page as the actor of the feed
// it advertises, when that feed names the page as its home.
package webpage

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/EmissarySocial/hannibal/streams"
	"github.com/EmissarySocial/sherlock/metadata"
	"github.com/benpate/derp"
	"github.com/benpate/remote"
	"github.com/benpate/rosetta/compare"
)

// Client wraps an inner streams.Client. When the inner client cannot read a URL as a document, it
// reads the URL as a web page, and loads the feed that the page advertises in its place.
type Client struct {
	innerClient     streams.Client
	userAgent       string
	allowPrivateIPs bool
	timeout         time.Duration
}

// New returns a fully initialized Client
func New(innerClient streams.Client, options ...ClientOption) Client {

	result := Client{
		userAgent: "Sherlock (https://github.com/EmissarySocial/sherlock)",
		timeout:   defaultTimeout,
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

	// Default our child's "RootClient" to our current value.
	// This may be overridden by a parent
	if result.innerClient != nil {
		result.innerClient.SetRootClient(result)
	}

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

// Load retrieves a document from the inner client, or, when the URL answers with a web page, the
// actor of the feed that the page advertises.
func (client Client) Load(url string, options ...any) (streams.Document, error) {

	const location = "webpage.Client.Load"

	if client.innerClient == nil {
		return streams.NilDocument(), derp.Internal(location, "Client has no inner client")
	}

	result, err := client.innerClient.Load(url, options...)

	if err == nil {
		return result, nil
	}

	// RULE: Only an answer that the inner client could not read may be a web page
	if !mayBeWebPage(url, err) {
		return result, err
	}

	// RULE: A page that names no feed of its own is not an actor, and the inner error stands
	if actor, found := client.loadPageFeed(url, options); found {
		return actor, nil
	}

	return result, err
}

// Save forwards a document to the inner client's cache.
func (client Client) Save(document streams.Document) error {

	const location = "webpage.Client.Save"

	if client.innerClient == nil {
		return derp.Internal(location, "Client has no inner client")
	}

	return client.innerClient.Save(document)
}

// Delete removes a single document from the cache
func (client Client) Delete(url string) error {

	const location = "webpage.Client.Delete"

	if client.innerClient == nil {
		return derp.Internal(location, "Client has no inner client")
	}

	return client.innerClient.Delete(url)
}

/******************************************
 * Web Pages
 ******************************************/

// mayBeWebPage returns TRUE if a URL that the inner client failed to load may still be a web page.
func mayBeWebPage(url string, err error) bool {

	// RULE: Only a web address can be a page.  A handle has already been looked up above.
	if !strings.HasPrefix(url, "https://") && !strings.HasPrefix(url, "http://") {
		return false
	}

	// RULE: A fragment names part of a document, such as a feed item, and never a page
	if strings.Contains(url, "#") {
		return false
	}

	// RULE: Only a server that answered with something unreadable may have sent a page: a body that
	// is not ActivityPub (502), or a 2xx body larger than the inner client reads (500).  A refusal,
	// a missing page, a Gone page, or a server that never answered is not read again.
	switch derp.ErrorCode(err) {

	case http.StatusBadGateway:
		return true

	case http.StatusInternalServerError:
		return answeredSuccessfully(err)
	}

	return false
}

// answeredSuccessfully returns TRUE if an error carries a 2xx response.  A failure to connect, a
// timeout, or a server's own 500 carries none.
func answeredSuccessfully(err error) bool {

	var httpError derp.HTTPError

	if !errors.As(err, &httpError) {
		return false
	}

	statusCode := httpError.Response.StatusCode
	return (statusCode >= http.StatusOK) && (statusCode < http.StatusMultipleChoices)
}

// loadPageFeed reads a page's links, and returns the actor of the first feed that names the page
// as its home.  Each feed loads through the inner client, so a page's feed never reads a page.
func (client Client) loadPageFeed(url string, options []any) (streams.Document, bool) {

	// RULE: One deadline covers the page and every feed it names, so a page cannot stretch one
	// Load across several slow servers
	ctx, cancel := context.WithTimeout(context.Background(), client.timeout)
	defer cancel()

	// The spread is important: without it, remote.Options matches nothing
	links, err := metadata.Links(
		ctx,
		url,
		metadata.WithUserAgent(client.userAgent),
		metadata.WithAllowPrivateIPs(client.allowPrivateIPs),
		metadata.WithRemoteOptions(remote.Options(options...)...),
	)

	if err != nil {
		return streams.NilDocument(), false
	}

	// The deadline goes last, so that it outlasts any context a caller's own option sets
	feedOptions := append(append(make([]any, 0, len(options)+1), options...), withDeadline(ctx))

	// RULE: A page offers a few feeds at most, so the budget is spent here and not by recursion
	for index, feedLink := range links.Feeds {

		if index >= maxFeeds {
			break
		}

		// RULE: A page that names itself as its feed has already failed to load
		if feedLink.URL == url {
			continue
		}

		// RULE: A feed that would start after the deadline is never asked for
		if ctx.Err() != nil {
			break
		}

		actor, err := client.innerClient.Load(feedLink.URL, feedOptions...)

		if err != nil {
			continue
		}

		// RULE: The page stands for the feed only when the feed names the page as its home.  An
		// article page that links its site's feed is not the site.
		if actor.IsActor() && namesPage(actor.URL(), links) {
			return actor, true
		}
	}

	return streams.NilDocument(), false
}

// withDeadline returns a remote.Option that sends each request under the given context
func withDeadline(ctx context.Context) remote.Option {
	return remote.Option{
		BeforeRequest: func(txn *remote.Transaction) error {
			txn.WithContext(ctx)
			return nil
		},
	}
}

// namesPage returns TRUE if a feed's home URL is the page's own address, as it was asked for,
// where it answered, or as it names itself.
func namesPage(homeURL string, links metadata.PageLinks) bool {
	return samePage(homeURL, links.RequestURL) ||
		samePage(homeURL, links.FinalURL) ||
		samePage(homeURL, links.CanonicalURL)
}
