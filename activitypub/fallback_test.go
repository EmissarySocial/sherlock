package activitypub

import (
	"crypto"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"

	"github.com/EmissarySocial/hannibal/streams"
	"github.com/EmissarySocial/hannibal/vocab"
	"github.com/EmissarySocial/sherlock/feed"
	"github.com/benpate/derp"
	"github.com/benpate/remote"
	"github.com/stretchr/testify/require"
)

// These tests use a toy format: a text/plain body "NAME|CLAIMED-ID". The fake fallback reads it,
// and declines any body that does not contain the separator.

// fallbackServer serves toy documents by path, and counts the requests for each.
type fallbackServer struct {
	t        *testing.T
	server   *httptest.Server
	mutex    sync.Mutex
	handlers map[string]http.HandlerFunc
	counts   map[string]int
	accepts  map[string][]string
}

// newFallbackServer starts a server that answers 404 until a path is given a handler.
func newFallbackServer(t *testing.T) *fallbackServer {
	t.Helper()

	result := &fallbackServer{
		t:        t,
		handlers: map[string]http.HandlerFunc{},
		counts:   map[string]int{},
		accepts:  map[string][]string{},
	}

	result.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {

		result.mutex.Lock()
		result.counts[r.URL.Path]++
		result.accepts[r.URL.Path] = append(result.accepts[r.URL.Path], r.Header.Get("Accept"))
		handler := result.handlers[r.URL.Path]
		result.mutex.Unlock()

		if handler == nil {
			http.NotFound(w, r)
			return
		}

		handler(w, r)
	}))

	t.Cleanup(result.server.Close)
	return result
}

// url returns a path on the server under its "127.0.0.1" name.
func (server *fallbackServer) url(path string) string {
	return server.server.URL + path
}

// otherHostURL returns a path on the server under its "localhost" name, which counts as another host.
func (server *fallbackServer) otherHostURL(path string) string {
	return strings.Replace(server.server.URL, "127.0.0.1", "localhost", 1) + path
}

// handle sets the handler for one path.
func (server *fallbackServer) handle(path string, handler http.HandlerFunc) {
	server.mutex.Lock()
	defer server.mutex.Unlock()
	server.handlers[path] = handler
}

// serve answers a path with an ActivityPub document.
func (server *fallbackServer) serve(path string, body string) {
	server.handle(path, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", vocab.ContentTypeActivityPub)
		_, _ = w.Write([]byte(body)) // the test fails on its assertions if this write does
	})
}

// serveToy serves a toy document with the given name and claimed id.
func (server *fallbackServer) serveToy(path string, name string, claimedID string) {
	server.handle(path, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		w.Header().Set("ETag", `"`+name+`"`)
		_, _ = w.Write([]byte(name + "|" + claimedID)) // the test fails on its assertions if this write does
	})
}

// requests returns how many requests one path has received.
func (server *fallbackServer) requests(path string) int {
	server.mutex.Lock()
	defer server.mutex.Unlock()
	return server.counts[path]
}

// toyFallback reads the toy format, and counts its calls.
type toyFallback struct {
	mutex sync.Mutex
	calls int
}

// read is the FallbackFunc of a toyFallback.
func (fallback *toyFallback) read(body []byte, _ http.Header, id string) (map[string]any, string, error) {

	fallback.mutex.Lock()
	fallback.calls++
	fallback.mutex.Unlock()

	name, claimedID, found := strings.Cut(string(body), "|")

	if !found {
		return nil, "", errors.New("not a toy document")
	}

	document := map[string]any{
		vocab.PropertyID:   id,
		vocab.PropertyType: vocab.ActorTypeService,
		vocab.PropertyName: name,
	}

	return document, claimedID, nil
}

// count returns how many times the fallback has been called.
func (fallback *toyFallback) count() int {
	fallback.mutex.Lock()
	defer fallback.mutex.Unlock()
	return fallback.calls
}

// toyClient returns a client that reads the toy format, and the fallback that counts its calls.
func toyClient(options ...ClientOption) (streams.Client, *toyFallback) {
	fallback := &toyFallback{}
	options = append([]ClientOption{WithAllowPrivateIPs(true), WithFallback(fallback.read)}, options...)
	return New(options...), fallback
}

// TestFallback_ReadsANonActivityPubResponse confirms that a successful response in another format
// loads as the fallback's document, with one request and no caller option.
func TestFallback_ReadsANonActivityPubResponse(t *testing.T) {

	server := newFallbackServer(t)
	server.serveToy("/feed", "plain", "")
	client, _ := toyClient()

	result, err := client.Load(server.url("/feed"))

	require.NoError(t, err)
	require.Equal(t, server.url("/feed"), result.ID(), "a body that claims no id is named by the URL that answered")
	require.Equal(t, "plain", result.Name())
	require.Equal(t, `"plain"`, result.HTTPHeader().Get("ETag"), "the response headers ride on the document")
	require.Equal(t, 1, server.requests("/feed"), "the bytes already read are the bytes the fallback gets")
}

// TestFallback_ClaimOfItsOwnURL confirms that a body naming the URL that served it costs no second request.
func TestFallback_ClaimOfItsOwnURL(t *testing.T) {

	server := newFallbackServer(t)
	server.serveToy("/feed", "self", server.url("/feed"))
	client, _ := toyClient()

	result, err := client.Load(server.url("/feed"))

	require.NoError(t, err)
	require.Equal(t, server.url("/feed"), result.ID())
	require.Equal(t, 1, server.requests("/feed"))
}

// TestFallback_ConfirmedClaim confirms that a body claiming another URL gets that id once that URL
// serves a document claiming the same, and that the claimed URL's copy is the one kept.
func TestFallback_ConfirmedClaim(t *testing.T) {

	server := newFallbackServer(t)
	server.serveToy("/alias", "copy-at-alias", server.url("/canonical"))
	server.serveToy("/canonical", "copy-at-canonical", server.url("/canonical"))
	client, _ := toyClient()

	result, err := client.Load(server.url("/alias"))

	require.NoError(t, err)
	require.Equal(t, server.url("/canonical"), result.ID())
	require.Equal(t, "copy-at-canonical", result.Name())
	require.Equal(t, `"copy-at-canonical"`, result.HTTPHeader().Get("ETag"), "the headers are the kept copy's")
	require.Equal(t, 1, server.requests("/alias"))
	require.Equal(t, 1, server.requests("/canonical"), "the claim is confirmed with one request")
}

// TestFallback_ClaimOnTheSameHostIsStillConfirmed confirms that a body cannot take a sibling's id
// by sharing its host: the sibling's own copy is returned, not the claimant's.
func TestFallback_ClaimOnTheSameHostIsStillConfirmed(t *testing.T) {

	// One host often serves many people's feeds, so the same-host shortcut of trustedDocument
	// does not apply here.
	server := newFallbackServer(t)
	server.serveToy("/mallory", "mallory", server.url("/victim"))
	server.serveToy("/victim", "victim", "")
	client, _ := toyClient()

	result, err := client.Load(server.url("/mallory"))

	require.NoError(t, err)
	require.Equal(t, server.url("/victim"), result.ID())
	require.Equal(t, "victim", result.Name(), "the victim's id comes with the victim's content")
}

// TestFallback_UnconfirmedClaimIsIgnored confirms that a claim its own URL does not back is
// dropped, and the document keeps the URL that answered.
func TestFallback_UnconfirmedClaimIsIgnored(t *testing.T) {

	check := func(name string, prepare func(server *fallbackServer) string) {
		t.Helper()

		server := newFallbackServer(t)
		claimedID := prepare(server)
		server.serveToy("/alias", "copy-at-alias", claimedID)
		client, _ := toyClient()

		result, err := client.Load(server.url("/alias"))

		require.NoError(t, err, name)
		require.Equal(t, server.url("/alias"), result.ID(), name)
		require.Equal(t, "copy-at-alias", result.Name(), name)
	}

	check("the claimed URL is missing", func(server *fallbackServer) string {
		return server.url("/missing")
	})

	check("the claimed URL claims a third id", func(server *fallbackServer) string {
		server.serveToy("/canonical", "third", server.url("/elsewhere"))
		return server.url("/canonical")
	})

	check("the claimed URL serves something the fallback cannot read", func(server *fallbackServer) string {
		server.handle("/canonical", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<html></html>")) // the test fails on its assertions if this write does
		})
		return server.url("/canonical")
	})

	check("the claimed URL serves ActivityPub", func(server *fallbackServer) string {
		server.handle("/canonical", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", vocab.ContentTypeActivityPub)
			_, _ = w.Write([]byte(`{"type":"Person"}`)) // the test fails on its assertions if this write does
		})
		return server.url("/canonical")
	})

	check("the claimed URL redirects to another host", func(server *fallbackServer) string {
		server.serveToy("/landing", "landing", "")
		server.handle("/canonical", func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, server.otherHostURL("/landing"), http.StatusFound)
		})
		return server.url("/canonical")
	})

	check("the claimed URL redirects, and its copy claims nothing", func(server *fallbackServer) string {
		server.serveToy("/landing", "landing", "")
		server.handle("/canonical", func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "/landing", http.StatusFound)
		})
		return server.url("/canonical")
	})

	check("the claim is not a URL", func(_ *fallbackServer) string {
		return "not a url"
	})
}

// TestFallback_ClaimOnAnotherHost confirms that a claim of another host's URL is confirmed by
// that host, and returns that host's copy.
func TestFallback_ClaimOnAnotherHost(t *testing.T) {

	server := newFallbackServer(t)
	server.serveToy("/mirror", "mirror", server.url("/original"))
	server.serveToy("/original", "original", server.url("/original"))
	client, _ := toyClient()

	result, err := client.Load(server.otherHostURL("/mirror"))

	require.NoError(t, err)
	require.Equal(t, server.url("/original"), result.ID())
	require.Equal(t, "original", result.Name())
}

// TestFallback_RedirectedClaimThatNamesItself confirms that a claimed URL may redirect within its
// own host, when the copy it lands on claims the same id.
func TestFallback_RedirectedClaimThatNamesItself(t *testing.T) {

	server := newFallbackServer(t)
	server.serveToy("/alias", "alias", server.url("/canonical"))
	server.serveToy("/landing", "landing", server.url("/canonical"))
	server.handle("/canonical", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/landing", http.StatusFound)
	})
	client, _ := toyClient()

	result, err := client.Load(server.url("/alias"))

	require.NoError(t, err)
	require.Equal(t, server.url("/canonical"), result.ID())
	require.Equal(t, "landing", result.Name())
}

// TestFallback_DeclinedResponseFails confirms that a body the fallback cannot read is the same
// failure it was before, and still reaches the inner client.
func TestFallback_DeclinedResponseFails(t *testing.T) {

	server := newFallbackServer(t)
	server.handle("/page", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<html></html>")) // the test fails on its assertions if this write does
	})

	client, fallback := toyClient()
	result, err := client.Load(server.url("/page"))

	require.Error(t, err, "an HTML page is not a document")
	require.True(t, result.IsNil())
	require.Equal(t, 1, fallback.count())

	// The failure is the 502 that callers already tell apart from a refusal, and it names what arrived
	var httpError derp.HTTPError
	require.Equal(t, http.StatusBadGateway, derp.ErrorCode(err))
	require.True(t, remote.IsUndecodableResponse(err))
	require.ErrorAs(t, err, &httpError)
	require.Equal(t, http.StatusOK, httpError.Response.StatusCode)
	require.Equal(t, "text/html", httpError.Response.Header.Get("Content-Type"))
	require.Equal(t, 1, server.requests("/page"), "a declined response is not fetched again")

	inner := &fakeClient{loadResult: streams.NewDocument(map[string]any{vocab.PropertyID: "inner"})}
	client, _ = toyClient(WithInnerClient(inner))
	result, err = client.Load(server.url("/page"))

	require.NoError(t, err)
	require.Equal(t, "inner", result.ID())
	require.Equal(t, server.url("/page"), inner.loadedID)
}

// TestLoad_NonActivityPubAnswerIsABadGateway confirms that a client with no fallback reports a
// page as the same 502, whatever Content-Type the server names.
func TestLoad_NonActivityPubAnswerIsABadGateway(t *testing.T) {

	// check defines one Content-Type, and what the error message says arrived
	check := func(name string, contentType string, want string) {
		t.Helper()
		t.Run(name, func(t *testing.T) {
			server := newFallbackServer(t)
			server.handle("/page", func(w http.ResponseWriter, _ *http.Request) {
				w.Header()["Content-Type"] = []string{contentType}
				_, _ = w.Write([]byte("<html></html>")) // the test fails on its assertions if this write does
			})

			_, err := New(WithAllowPrivateIPs(true)).Load(server.url("/page"))

			require.Equal(t, http.StatusBadGateway, derp.ErrorCode(err))
			require.True(t, remote.IsUndecodableResponse(err))

			var httpError derp.HTTPError
			require.ErrorAs(t, err, &httpError)
			require.Contains(t, httpError.Message, want)
			require.True(t, utf8.ValidString(httpError.Message))
			require.Equal(t, server.url("/page"), httpError.Request.URL, "the report names what was asked for")
		})
	}

	check("a web page", "text/html; charset=utf-8", "Server answered text/html; charset=utf-8,")
	check("plain text", "text/plain", "Server answered text/plain,")
	check("a long header is cut short", "text/"+strings.Repeat("x", 500), "Server answered text/"+strings.Repeat("x", contentTypeMaxLength-5)+",")
	check("a header cut inside a character stays valid", "text/"+strings.Repeat("x", contentTypeMaxLength-6)+"é", "Server answered text/"+strings.Repeat("x", contentTypeMaxLength-6)+",")
}

// TestNotActivityPub_NoResponse confirms a missing response is reported, and does not panic.
func TestNotActivityPub_NoResponse(t *testing.T) {
	require.NotPanics(t, func() {
		err := notActivityPub(fetchResponse{header: http.Header{}})
		require.Equal(t, http.StatusBadGateway, derp.ErrorCode(err))
	})
}

// TestFallback_OnlySuccessfulResponsesAreOffered confirms that a failed request never reaches
// the fallback, and is not sent a second time.
func TestFallback_OnlySuccessfulResponsesAreOffered(t *testing.T) {

	server := newFallbackServer(t)
	server.handle("/broken", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("name|")) // the test fails on its assertions if this write does
	})

	client, fallback := toyClient()

	for _, path := range []string{"/missing", "/broken"} {
		result, err := client.Load(server.url(path))
		require.Error(t, err, path)
		require.True(t, result.IsNil(), path)
		require.Equal(t, 1, server.requests(path), path)
	}

	require.Zero(t, fallback.count())
}

// TestFallback_ActivityPubIsNotOffered confirms that an ActivityPub response is still judged by
// the origin check, and never by the fallback.
func TestFallback_ActivityPubIsNotOffered(t *testing.T) {

	server := newFallbackServer(t)
	server.handle("/actor", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", vocab.ContentTypeActivityPub)
		_, _ = w.Write([]byte(`{"id":"` + server.url("/actor") + `","type":"Person","name":"a|b"}`)) // the test fails on its assertions if this write does
	})

	client, fallback := toyClient()
	result, err := client.Load(server.url("/actor"))

	require.NoError(t, err)
	require.Equal(t, vocab.ActorTypePerson, result.Type())
	require.Zero(t, fallback.count())
}

// TestFallback_MalformedActivityPubIsAnError confirms that a response declaring ActivityPub whose
// body is not JSON fails, and is not handed to the fallback as though it were another format.
func TestFallback_MalformedActivityPubIsAnError(t *testing.T) {

	server := newFallbackServer(t)
	server.handle("/actor", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", vocab.ContentTypeActivityPub)
		_, _ = w.Write([]byte(`name|`)) // the test fails on its assertions if this write does
	})

	client, fallback := toyClient()
	result, err := client.Load(server.url("/actor"))

	require.Error(t, err)
	require.True(t, result.IsNil())
	require.Zero(t, fallback.count())
}

// TestFallback_NotAcceptableIsRetriedOnce confirms that a 406 to the ActivityPub Accept header is
// retried one time accepting anything.
func TestFallback_NotAcceptableIsRetriedOnce(t *testing.T) {

	server := newFallbackServer(t)
	server.handle("/strict", func(w http.ResponseWriter, r *http.Request) {

		if r.Header.Get("Accept") != acceptAnything {
			w.WriteHeader(http.StatusNotAcceptable)
			return
		}

		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("strict|")) // the test fails on its assertions if this write does
	})

	server.handle("/never", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotAcceptable)
	})

	client, _ := toyClient()

	result, err := client.Load(server.url("/strict"))
	require.NoError(t, err)
	require.Equal(t, "strict", result.Name())
	require.Equal(t, 2, server.requests("/strict"))
	require.Equal(t, []string{vocab.ContentTypeActivityPub, acceptAnything}, server.accepts["/strict"])

	result, err = client.Load(server.url("/never"))
	require.Error(t, err)
	require.True(t, result.IsNil())
	require.Equal(t, 2, server.requests("/never"), "the retry happens once")
}

// TestFallback_NotAcceptableWithoutAFallbackIsNotRetried confirms that a client with no fallback
// sends one request, as it always did.
func TestFallback_NotAcceptableWithoutAFallbackIsNotRetried(t *testing.T) {

	server := newFallbackServer(t)
	server.handle("/never", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotAcceptable)
	})
	server.serveToy("/feed", "plain", "")

	client := New(WithAllowPrivateIPs(true))

	_, err := client.Load(server.url("/never"))
	require.Error(t, err)
	require.Equal(t, 1, server.requests("/never"))

	result, err := client.Load(server.url("/feed"))
	require.Error(t, err, "with no fallback, another format is still a failure")
	require.True(t, result.IsNil())
}

// TestFallback_UnusableIDIsDeclined confirms that a fallback document whose id callers could not
// read back unchanged is refused.
func TestFallback_UnusableIDIsDeclined(t *testing.T) {

	server := newFallbackServer(t)
	server.serveToy("/feed", "plain", "")

	check := func(name string, document map[string]any) {
		t.Helper()

		client := New(WithAllowPrivateIPs(true), WithFallback(func([]byte, http.Header, string) (map[string]any, string, error) {
			return document, "", nil
		}))

		result, err := client.Load(server.url("/feed"))
		require.Error(t, err, name)
		require.True(t, result.IsNil(), name)
	}

	check("nil document", nil)
	check("no id", map[string]any{vocab.PropertyType: "Service"})
	check("empty id", map[string]any{vocab.PropertyID: ""})
	check("id is not a string", map[string]any{vocab.PropertyID: 7})
	check("id is not a URL", map[string]any{vocab.PropertyID: "not a url"})
	check("id changes when sanitized", map[string]any{vocab.PropertyID: "https://example.com/<script>"})
}

// TestFallback_ResponseSizeCapApplies confirms that the fallback path reads under the same cap
// as every other response.
func TestFallback_ResponseSizeCapApplies(t *testing.T) {

	server := newFallbackServer(t)
	server.serveToy("/feed", strings.Repeat("x", 200), "")

	client, fallback := toyClient(WithMaxResponseSize(64))
	result, err := client.Load(server.url("/feed"))

	require.Error(t, err)
	require.True(t, result.IsNil())
	require.Zero(t, fallback.count())
}

// TestFallback_Feed confirms that a real feed loads as an actor through feed.Fallback, and that its
// items are fragments of the actor's own id.
func TestFallback_Feed(t *testing.T) {

	server := newFallbackServer(t)
	server.handle("/feed.xml", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		_, _ = w.Write([]byte(`<rss version="2.0" xmlns:atom="http://www.w3.org/2005/Atom"><channel><title>A Feed</title>` + // the test fails on its assertions if this write does
			`<link>` + server.url("/") + `</link><atom:link rel="self" href="` + server.url("/feed.xml") + `"/>` +
			`<item><title>One</title><guid>https://victim.example/posts/1</guid></item></channel></rss>`))
	})

	client := New(WithAllowPrivateIPs(true), WithFallback(feed.Fallback))
	result, err := client.Load(server.url("/feed.xml"))

	require.NoError(t, err)
	require.Equal(t, server.url("/feed.xml"), result.ID())
	require.Equal(t, vocab.ActorTypeService, result.Type())
	require.Equal(t, "A Feed", result.Name())
	require.True(t, result.Outbox().IsMap(), "the outbox is embedded")
	require.Equal(t, 1, server.requests("/feed.xml"))

	item := result.Outbox().Get(vocab.PropertyOrderedItems).Head()
	require.Equal(t, "One", item.Name())
	require.True(t, strings.HasPrefix(item.ID(), server.url("/feed.xml")+"#"), "the item's id is minted, not the GUID it claimed")
}

// TestLoad_MalformedActivityPubIsABadGateway confirms that an ActivityPub answer with an unusable body
// is the same 502 as any other unreadable answer, and carries the response that arrived.
func TestLoad_MalformedActivityPubIsABadGateway(t *testing.T) {

	do := func(name string, body string) {
		t.Helper()
		t.Run(name, func(t *testing.T) {
			server := newFallbackServer(t)
			server.handle("/actor", func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", vocab.ContentTypeActivityPub)
				_, _ = w.Write([]byte(body)) // the test fails on its assertions if this write does
			})

			result, err := New(WithAllowPrivateIPs(true)).Load(server.url("/actor"))

			require.True(t, result.IsNil())
			require.Equal(t, http.StatusBadGateway, derp.ErrorCode(err))
			require.True(t, remote.IsUndecodableResponse(err))

			var httpError derp.HTTPError
			require.ErrorAs(t, err, &httpError)
			require.Equal(t, http.StatusOK, httpError.Response.StatusCode)
			require.Equal(t, vocab.ContentTypeActivityPub, httpError.Response.Header.Get("Content-Type"))
			require.Equal(t, server.url("/actor"), httpError.Request.URL)
			require.Contains(t, httpError.Message, "not a valid JSON object")
		})
	}

	do("empty", "")
	do("cut short", `{"id":"https://example.com/`)
	do("a web page", "<html></html>")
	do("an array", `[{"id":"https://example.com/a"}]`)
	do("null", "null")
}

// TestLoad_ErrorsOmitCredentials confirms that no error reports a credential from the URL of a feed
// that failed to load.
func TestLoad_ErrorsOmitCredentials(t *testing.T) {

	server := newFallbackServer(t)
	server.handle("/page", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<html></html>")) // the test fails on its assertions if this write does
	})
	server.handle("/malformed", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", vocab.ContentTypeActivityPub)
	})

	server.serve("/number-id", `{"id":7}`)
	server.serve("/urn-id", `{"id":"urn:x?auth=SECRET"}`)
	server.serve("/markup-id", `{"id":"https://example.com/<b>?auth=SECRET"}`)
	server.serve("/missing-id", `{"id":"`+server.otherHostURL("/missing?auth=SECRET")+`"}`)
	server.serve("/page-id", `{"id":"`+server.otherHostURL("/page?auth=SECRET")+`"}`)
	server.serve("/liar-id", `{"id":"`+server.otherHostURL("/other?auth=SECRET")+`"}`)
	server.serve("/other", `{"id":"https://example.com/?auth=SECRET"}`)

	do := func(name string, id string, options ...ClientOption) {
		t.Helper()

		_, err := New(append([]ClientOption{WithAllowPrivateIPs(true)}, options...)...).Load(id)
		require.Error(t, err, name)

		report, marshalError := json.Marshal(err)
		require.NoError(t, marshalError, name)
		require.NotContains(t, string(report), "SECRET", name)
	}

	noKey := func() (string, crypto.PrivateKey, error) {
		return "", nil, derp.Internal("test", "No key")
	}

	do("missing", server.url("/missing?auth=SECRET"))
	do("unreadable", server.url("/page?auth=SECRET"))
	do("malformed", server.url("/malformed?auth=SECRET"))
	do("unsigned", server.url("/page?auth=SECRET"), WithKeyPairFunc(noKey))
	do("invalid", "ftp://example.com/feed?auth=SECRET")
	do("id is not a string", server.url("/number-id?auth=SECRET"))
	do("id is not a URL", server.url("/urn-id?auth=SECRET"))
	do("id has markup", server.url("/markup-id?auth=SECRET"))
	do("id is missing at its own host", server.url("/missing-id?auth=SECRET"))
	do("id is a web page", server.url("/page-id?auth=SECRET"))
	do("id names another", server.url("/liar-id?auth=SECRET"))
}
