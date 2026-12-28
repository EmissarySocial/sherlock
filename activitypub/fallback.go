package activitypub

import (
	"net/http"

	"github.com/EmissarySocial/hannibal/streams"
	"github.com/EmissarySocial/hannibal/vocab"
	"github.com/benpate/derp"
)

/******************************************
 * Fallback Documents
 *
 * A successful response that is not ActivityPub is offered
 * to the Client's FallbackFunc.  The id such a document
 * claims is used only when its own URL confirms it.
 ******************************************/

// fallbackDocument offers a response that is not ActivityPub to the FallbackFunc, and returns
// TRUE with the document when the fallback can read it.
func (client *Client) fallbackDocument(url string, response fetchResponse, fetchError error, options []any) (streams.Document, bool) {

	// RULE: With no fallback, there is nothing to offer
	if client.fallback == nil {
		return streams.NilDocument(), false
	}

	response, ok := client.fallbackResponse(url, response, fetchError, options)

	if !ok {
		return streams.NilDocument(), false
	}

	// Build the document under the URL that answered
	body, claimedID, err := client.fallback(response.raw, response.header, response.finalURL)

	if err != nil {
		return streams.NilDocument(), false
	}

	// RULE: A body that claims another URL as its id gets that id only when that URL agrees
	if (claimedID != "") && (claimedID != response.finalURL) {
		if confirmed, ok := client.confirmedFallback(claimedID, options); ok {
			return confirmed, true
		}
	}

	return client.fallbackResult(body, response)
}

// fallbackResponse returns TRUE with a response the fallback may read: a successful answer
// that is not ActivityPub. A 406 is retried once, accepting any content type.
func (client *Client) fallbackResponse(url string, response fetchResponse, fetchError error, options []any) (fetchResponse, bool) {

	// A server that refuses the ActivityPub content type may still serve something else
	if derp.ErrorCode(fetchError) == http.StatusNotAcceptable {
		response, fetchError = client.fetch(url, acceptAnything, options)
	}

	// RULE: Only a successful answer is offered. A failed request is not sent again.
	if fetchError != nil {
		return response, false
	}

	// RULE: An ActivityPub response is judged by trustedDocument, not here
	if response.isActivityPub {
		return response, false
	}

	return response, true
}

// confirmedFallback fetches the id that a fallback document claimed, once, and returns TRUE
// with that URL's own copy when it is the same kind of document and claims the same id.
func (client *Client) confirmedFallback(claimedID string, options []any) (streams.Document, bool) {

	response, err := client.fetch(claimedID, vocab.ContentTypeActivityPub, options)
	response, ok := client.fallbackResponse(claimedID, response, err, options)

	if !ok {
		return streams.NilDocument(), false
	}

	// RULE: Only the claimed id's own host may confirm it
	if !sameHost(claimedID, response.finalURL) {
		return streams.NilDocument(), false
	}

	body, confirmedID, err := client.fallback(response.raw, response.header, claimedID)

	if err != nil {
		return streams.NilDocument(), false
	}

	// RULE: A copy that claims no id confirms only the URL that served it
	if (confirmedID == "") && (response.finalURL != claimedID) {
		return streams.NilDocument(), false
	}

	// RULE: A copy that claims an id must claim this one
	if (confirmedID != "") && (confirmedID != claimedID) {
		return streams.NilDocument(), false
	}

	// The claimed URL has spoken, so its copy is the one we keep
	return client.fallbackResult(body, response)
}

// fallbackResult wraps a fallback's map as a document, and returns FALSE when its id is unusable.
func (client *Client) fallbackResult(body map[string]any, response fetchResponse) (streams.Document, bool) {

	// RULE: The id must be one that callers will read back unchanged
	if id, err := documentID(body); (err != nil) || (id == "") {
		return streams.NilDocument(), false
	}

	response.body = body
	return client.newDocument(response), true
}
