package activitypub

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/EmissarySocial/hannibal"
	"github.com/EmissarySocial/hannibal/streams"
	"github.com/EmissarySocial/hannibal/vocab"
	"github.com/EmissarySocial/sherlock"
	"github.com/benpate/derp"
	"github.com/benpate/redact"
	"github.com/benpate/remote"
	"github.com/benpate/uri"
)

/******************************************
 * Origin Checks
 *
 * A host may speak only for its own ids.  A document
 * whose id names another host is trusted only when that
 * host serves the same id itself.
 ******************************************/

// fetchResponse is what a single ActivityPub GET returned.
type fetchResponse struct {
	raw           []byte         // The response body as it was read
	body          map[string]any // The decoded response body, when the response is ActivityPub
	header        http.Header    // The response headers
	finalURL      string         // The URL that answered, after any redirects
	httpResponse  *http.Response // The response itself, with its body already read. Nil when none arrived.
	isActivityPub bool           // TRUE if the response declared an ActivityPub content type
	unsigned      bool           // TRUE if the request was never sent, because it could not be signed
}

// fetch sends one GET that prefers the given content type, signed when a KeyPairFunc is configured.
func (client *Client) fetch(url string, accept string, options []any) (fetchResponse, error) {

	const location = "activitypub.Client.fetch"

	// The body is read as bytes, so that a response in any format can reach the fallback.
	// Letting remote choose a decoder from the Content-Type fails on everything but JSON.
	raw := []byte{}

	// The spread is important: `remote.Options(options)` compiles, passes the whole
	// slice as one `any`, matches no Option, and silently drops every caller option.
	remoteOptions := remote.Options(options...)

	// The fallback's cap goes first, so that a caller's own AfterRequest still runs after it
	if option, ok := client.fallbackSizeOption(); ok {
		remoteOptions = append([]remote.Option{option}, remoteOptions...)
	}

	unsigned := false

	// If we have a KeyPairFunc, then add the AuthorizedFetch option to the transaction.
	if client.keyPairFunc != nil {
		authorizedFetch, err := client.authorizedFetch()

		// RULE: A Client that was asked to sign never sends an unsigned request
		if err != nil {
			unsent := fetchResponse{header: make(http.Header), finalURL: url, unsigned: true}
			return unsent, derp.Wrap(err, location, "Request refused, because there is no key to sign it", redact.URLString(url))
		}

		// Record a signature that fails, so that Load can tell it from a server that did not answer
		sign := authorizedFetch.ModifyRequest
		authorizedFetch.ModifyRequest = func(txn *remote.Transaction, request *http.Request) (*http.Response, error) {
			response, err := sign(txn, request)
			unsigned = (err != nil)
			return response, err
		}

		remoteOptions = append(remoteOptions, authorizedFetch)
	}

	// Options run when the request is sent, after MaxResponseSize, so a caller can still
	// raise the cap for a document it knows to be larger
	txn := remote.Get(url).
		Accept(accept).
		UserAgent(client.userAgent).
		AllowPrivateIPs(client.allowPrivateIPs).
		MaxResponseSize(client.responseSizeLimit()).
		With(remoteOptions...).
		Result(&raw)

	// NOTE: The response is described even when the request failed, so that a caller can pass its
	// headers on.  It must be read after Send, never before.
	if err := txn.Send(); err != nil {
		response := newFetchResponse(txn, url, raw)
		response.unsigned = unsigned
		return response, err
	}

	response := newFetchResponse(txn, url, raw)

	// Decode the body only when the response says that it is ActivityPub
	if response.isActivityPub {
		if err := json.Unmarshal(raw, &response.body); err != nil {
			return response, malformedActivityPub(response, err.Error())
		}

		// RULE: "null" decodes without an error, but it is not an object
		if response.body == nil {
			return response, malformedActivityPub(response, "body is null")
		}
	}

	return response, nil
}

// authorizedFetch returns the option that signs one request, using the key from the KeyPairFunc.
func (client *Client) authorizedFetch() (remote.Option, error) {

	const location = "activitypub.Client.authorizedFetch"

	publicKeyID, privateKey, err := client.keyPairFunc()

	// RULE: Always a BadRequest, whatever code the function gave.  A 404, a 410, or a 5xx would read
	// as the answer of a server that was never asked.
	if err != nil {
		return remote.Option{}, derp.Wrap(err, location, "Loading signing key", "keyID: "+publicKeyID, derp.WithBadRequest())
	}

	return sherlock.AuthorizedFetch(publicKeyID, privateKey)
}

// newFetchResponse describes the answer to a transaction that has been sent.
func newFetchResponse(txn *remote.Transaction, url string, raw []byte) fetchResponse {

	header := txn.ResponseHeader()

	return fetchResponse{
		raw:           raw,
		body:          make(map[string]any),
		header:        header,
		finalURL:      finalURL(txn, url),
		httpResponse:  txn.Response(),
		isActivityPub: hannibal.IsActivityPubContentType(header.Get(contentTypeHeader)),
	}
}

// malformedActivityPub reports a response that declared itself ActivityPub, with a body that could not
// be decoded. It is the 502 that remote.IsUndecodableResponse recognizes.
func malformedActivityPub(response fetchResponse, problem string) error {

	const location = "activitypub.malformedActivityPub"

	httpError := unusableAnswer(response, "but the body is not a valid JSON object")

	// RULE: Report 502 (Bad Gateway), for the same reason that notActivityPub does
	return derp.Wrap(httpError, location, httpError.Message, problem, derp.WithBadGateway())
}

// notActivityPub reports a response that arrived intact, and is neither ActivityPub nor
// anything the fallback can read. It is the 502 that remote.IsUndecodableResponse recognizes.
func notActivityPub(response fetchResponse) error {

	const location = "activitypub.notActivityPub"

	httpError := unusableAnswer(response, "which is not an ActivityPub document")

	// RULE: Report 502 (Bad Gateway). The server sent something unusable, and callers tell that
	// apart from a refusal and from a fault of their own.
	return derp.Wrap(httpError, location, httpError.Message, derp.WithBadGateway())
}

// unusableAnswer describes a response that arrived, naming its Content-Type and what is wrong with it.
func unusableAnswer(response fetchResponse, problem string) derp.HTTPError {

	// Name what arrived, so the explanation says more than the status line
	answered := "with no Content-Type"

	if contentType := response.header.Get(contentTypeHeader); contentType != "" {
		// RULE: The server writes this header, so it is cut short and stripped of broken characters
		answered = strings.ToValidUTF8(contentType[:min(len(contentType), contentTypeMaxLength)], "")
	}

	// RULE: The response may be missing, and its request with it
	var request *http.Request

	if response.httpResponse != nil {
		request = response.httpResponse.Request
	}

	httpError := derp.NewHTTPError(request, response.httpResponse)
	httpError.Message = "Server answered " + answered + ", " + problem

	// The body speaks for itself. Badly.
	return httpError
}

// trustedDocument returns a fetched document only when the host that served it may speak for its
// id, fetching the id from its own host once when the two differ.
func (client *Client) trustedDocument(url string, response fetchResponse, options []any) (streams.Document, error) {

	const location = "activitypub.Client.trustedDocument"

	// NOTE: Every rejection is Forbidden, never NotFound.  A caching layer may delete the URL it
	// was loading on a NotFound, and a forged document must not be able to trigger that.

	claimedID, err := documentID(response.body)

	if err != nil {
		return client.rejected(response), derp.Wrap(err, location, "Document id is unusable", redact.URLString(url), derp.WithForbidden())
	}

	// A document with no id claims nothing, so there is nothing to check
	if claimedID == "" {
		return client.newDocument(response), nil
	}

	// RULE: A host speaks for its own ids
	if sameHost(claimedID, response.finalURL) {
		return client.newDocument(response), nil
	}

	// Otherwise only the id's own host may vouch for it. Try the original host once
	confirmation, err := client.fetch(claimedID, vocab.ContentTypeActivityPub, options)

	if err != nil {
		return client.rejected(response), derp.Wrap(err, location, "Confirming document id with its own host", redact.URLString(url), redact.URLString(claimedID), derp.WithForbidden())
	}

	// RULE: The confirmation must be an ActivityPub document
	if !confirmation.isActivityPub {
		return client.rejected(response), derp.Forbidden(location, "Document id is not confirmed by its own host", redact.URLString(url), redact.URLString(claimedID))
	}

	// RULE: The confirmation must name the same id, served from that id's own host
	if confirmedID, err := documentID(confirmation.body); (err != nil) || (confirmedID != claimedID) {
		return client.rejected(response), derp.Forbidden(location, "Document id is not confirmed by its own host", redact.URLString(url), redact.URLString(claimedID), redact.URLString(confirmedID))
	}

	if !sameHost(claimedID, confirmation.finalURL) {
		return client.rejected(response), derp.Forbidden(location, "Document id is not confirmed by its own host", redact.URLString(url), redact.URLString(claimedID), redact.URLString(confirmation.finalURL))
	}

	// The id's own host has spoken, so its copy is the one we keep
	return client.newDocument(confirmation), nil
}

// responseSizeLimit returns the largest response, in bytes, that this Client reads.
func (client *Client) responseSizeLimit() int64 {

	// RULE: If the MaxResponseSize is not set (or negative) then use the ActivityStreams default (1MB)
	if client.maxResponseSize < 1 {
		return streams.MaxResponseSize
	}

	return client.maxResponseSize
}

// fallbackSizeOption returns an option that raises the cap for a successful response that is not
// ActivityPub, once its headers have arrived and before its body is read, or FALSE when it would not.
func (client *Client) fallbackSizeOption() (remote.Option, bool) {

	// RULE: Only the fallback reads a response in another format, so without one nothing is raised
	if (client.fallback == nil) || (client.fallbackSize <= client.responseSizeLimit()) {
		return remote.Option{}, false
	}

	option := remote.Option{
		AfterRequest: func(txn *remote.Transaction, response *http.Response) error {

			// RULE: An error's body is never read for the fallback, so it keeps the client's own cap
			if (response.StatusCode < http.StatusOK) || (response.StatusCode >= http.StatusMultipleChoices) {
				return nil
			}

			if usesFallbackSize(response.Header.Get(contentTypeHeader)) {
				txn.MaxResponseSize(client.fallbackSize)
			}

			return nil
		},
	}

	return option, true
}

// usesFallbackSize reports whether a response of this type is read under the fallback's cap: neither
// ActivityPub, nor a web page, which the webpage layer reads for itself.
func usesFallbackSize(contentType string) bool {

	if hannibal.IsActivityPubContentType(contentType) {
		return false
	}

	mediaType, _, _ := strings.Cut(strings.ToLower(contentType), ";")
	mediaType = strings.TrimSpace(mediaType)

	return (mediaType != "text/html") && (mediaType != "application/xhtml+xml")
}

// rejected returns the empty document that accompanies a rejection, carrying the response headers.
func (client *Client) rejected(response fetchResponse) streams.Document {
	return streams.NilDocument(
		streams.WithClient(client.rootClient),
		streams.WithHTTPHeader(response.header),
	)
}

// newDocument wraps a trusted response as a document bound to the root client.
func (client *Client) newDocument(response fetchResponse) streams.Document {
	return streams.NewDocument(
		response.body,
		streams.WithClient(client.rootClient),
		streams.WithHTTPHeader(response.header),
	)
}

// finalURL returns the URL that answered a transaction after any redirects, or the requested URL
// when the response does not say.
func finalURL(txn *remote.Transaction, requested string) string {

	response := txn.Response()

	if (response == nil) || (response.Request == nil) || (response.Request.URL == nil) {
		return requested
	}

	return response.Request.URL.String()
}

// documentID returns the id a document claims for itself, or an error when that id is not a string,
// not a valid URL, or changed by the HTML sanitizer.
func documentID(body map[string]any) (string, error) {

	const location = "activitypub.documentID"

	// JSON-LD allows "@id" in place of "id". Document.ID reads it when "id" is missing or empty, so
	// this does too, and a document cannot dodge the check by using it
	value, exists := body[vocab.PropertyID]

	if !exists || (value == "") {
		value, exists = body[vocab.PropertyID_Alternate]
	}

	if !exists {
		return "", nil
	}

	// RULE: An id is a string
	id, isString := value.(string)

	if !isString {
		return "", derp.BadRequest(location, "Document id must be a string")
	}

	if id == "" {
		return "", nil
	}

	// RULE: An id is a valid URL, which gives it a host to check
	if uri.NotValidURL(id) {
		return "", derp.BadRequest(location, "Document id must be a valid URL", redact.URLString(id))
	}

	// RULE: An id carries no markup. Document.ID returns the id as written, so the sanitizer
	// runs here: an id that it would change is refused
	if sanitized := streams.NewDocument(id).String(); sanitized != id {
		return "", derp.BadRequest(location, "Document id must survive sanitizing unchanged", redact.URLString(id))
	}

	return id, nil
}

// sameHost returns TRUE if two URLs name the same host, ignoring case and port.
func sameHost(first string, second string) bool {

	host := uri.Hostname(first)

	// A URL with no host vouches for nothing
	if host == "" {
		return false
	}

	return host == uri.Hostname(second)
}
