package feed

import (
	"context"
	"net/http"

	"github.com/benpate/derp"
	"github.com/benpate/redact"
	"github.com/benpate/remote"
	"github.com/benpate/uri"
)

// Fetch performs one unsigned GET for a feed, conditional on the validators in the Request.
// A 304 and a 410 are outcomes, not errors.
func Fetch(ctx context.Context, request Request, options ...FetchOption) (Response, error) {

	const location = "feed.Fetch"

	// RULE: The feed is named by a valid URL
	if uri.NotValidURL(request.URL) {
		return Response{}, derp.BadRequest(location, "Feed URL is not valid", redact.URLString(request.URL))
	}

	config := newFetchConfig(options)

	// Read the body as bytes. Letting remote choose a decoder from the Content-Type fails on feeds.
	body := []byte{}

	txn := remote.Get(request.URL).
		WithContext(ctx).
		UserAgent(config.userAgent).
		Header("Accept", acceptFeeds).
		AllowPrivateIPs(config.allowPrivateIPs).
		MaxResponseSize(config.maxResponseSize).
		Result(&body)

	// Send the validators from the last response, so an unchanged feed costs no body
	if request.ETag != "" {
		txn.Header("If-None-Match", request.ETag)
	}

	if request.LastModified != "" {
		txn.Header("If-Modified-Since", request.LastModified)
	}

	// NOTE: remote reports every answer outside 2xx as an error, so the status is read first
	if err := txn.Send(); err != nil {

		response := newResponse(txn, request.URL)

		switch txn.ResponseStatusCode() {

		case http.StatusNotModified:
			response.Outcome = OutcomeNotModified
			return response, nil

		case http.StatusGone:
			response.Outcome = OutcomeGone
			return response, nil
		}

		return response, derp.Wrap(err, location, "Fetching feed", redact.URLString(request.URL))
	}

	response := newResponse(txn, request.URL)
	response.Outcome = OutcomeUpdated
	response.Body = body

	return response, nil
}

// newResponse describes the answer to a transaction that has been sent, without its body.
func newResponse(txn *remote.Transaction, requested string) Response {
	return Response{
		FinalURL: finalURL(txn, requested),
		Header:   txn.ResponseHeader(),
	}
}

// finalURL returns the URL that answered a transaction after any redirects, or the requested
// URL when the response does not say.
func finalURL(txn *remote.Transaction, requested string) string {

	response := txn.Response()

	if (response == nil) || (response.Request == nil) || (response.Request.URL == nil) {
		return requested
	}

	return response.Request.URL.String()
}
