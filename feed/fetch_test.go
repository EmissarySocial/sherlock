package feed

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/benpate/derp"
	"github.com/stretchr/testify/require"
)

// feedServer serves one RSS body with validators, and counts the full bodies it sends.
func feedServer(t *testing.T, bodiesSent *atomic.Int32) *httptest.Server {
	t.Helper()

	body := fixture(t, "rss2.xml")

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {

		switch r.URL.Path {

		case "/feed":
			w.Header().Set("ETag", `"v1"`)
			w.Header().Set("Last-Modified", "Mon, 02 Nov 2026 10:00:00 GMT")
			w.Header().Set("Cache-Control", "public, max-age=600")

			if (r.Header.Get("If-None-Match") == `"v1"`) || (r.Header.Get("If-Modified-Since") != "") {
				w.WriteHeader(http.StatusNotModified)
				return
			}

			bodiesSent.Add(1)
			w.Header().Set("Content-Type", "application/rss+xml")
			_, _ = w.Write(body) // the test fails on its assertions if this write does

		case "/moved":
			http.Redirect(w, r, "/feed", http.StatusMovedPermanently)

		case "/gone":
			w.WriteHeader(http.StatusGone)

		case "/busy":
			w.Header().Set("Retry-After", "120")
			w.WriteHeader(http.StatusTooManyRequests)

		case "/headers":
			w.Header().Set("X-Seen-Accept", r.Header.Get("Accept"))
			w.Header().Set("X-Seen-User-Agent", r.Header.Get("User-Agent"))
			w.Header().Set("X-Seen-Signature", r.Header.Get("Signature"))
			_, _ = w.Write([]byte("ok")) // the test fails on its assertions if this write does

		default:
			http.NotFound(w, r)
		}
	}))

	t.Cleanup(server.Close)
	return server
}

func TestFetch_Updated(t *testing.T) {

	var bodiesSent atomic.Int32
	server := feedServer(t, &bodiesSent)

	response, err := Fetch(context.Background(), Request{URL: server.URL + "/feed"}, WithAllowPrivateIPs(true))

	require.NoError(t, err)
	require.Equal(t, OutcomeUpdated, response.Outcome)
	require.Equal(t, server.URL+"/feed", response.FinalURL)
	require.Equal(t, `"v1"`, response.ETag())
	require.Equal(t, "Mon, 02 Nov 2026 10:00:00 GMT", response.LastModified())
	require.Equal(t, 10*time.Minute, response.MaxAge())

	feed, err := Parse(response.Body, response.FinalURL)
	require.NoError(t, err, "the bytes Fetch returns are the bytes Parse reads")
	require.Equal(t, "Example & Co. Blog", feed.Title)
}

func TestFetch_NotModified(t *testing.T) {

	var bodiesSent atomic.Int32
	server := feedServer(t, &bodiesSent)

	check := func(request Request) {
		t.Helper()
		response, err := Fetch(context.Background(), request, WithAllowPrivateIPs(true))
		require.NoError(t, err, "a 304 is an outcome, not an error")
		require.Equal(t, OutcomeNotModified, response.Outcome)
		require.Empty(t, response.Body)
		require.Equal(t, `"v1"`, response.ETag(), "the validators of a 304 are still reported")
	}

	check(Request{URL: server.URL + "/feed", ETag: `"v1"`})
	check(Request{URL: server.URL + "/feed", LastModified: "Mon, 02 Nov 2026 10:00:00 GMT"})

	require.Zero(t, bodiesSent.Load(), "an unchanged feed costs no body")
}

func TestFetch_FollowsRedirect(t *testing.T) {

	var bodiesSent atomic.Int32
	server := feedServer(t, &bodiesSent)

	response, err := Fetch(context.Background(), Request{URL: server.URL + "/moved"}, WithAllowPrivateIPs(true))

	require.NoError(t, err)
	require.Equal(t, OutcomeUpdated, response.Outcome)
	require.Equal(t, server.URL+"/feed", response.FinalURL, "the URL that answered is reported")
}

func TestFetch_Gone(t *testing.T) {

	var bodiesSent atomic.Int32
	server := feedServer(t, &bodiesSent)

	response, err := Fetch(context.Background(), Request{URL: server.URL + "/gone"}, WithAllowPrivateIPs(true))

	require.NoError(t, err, "a 410 is an outcome, not an error")
	require.Equal(t, OutcomeGone, response.Outcome)
	require.Empty(t, response.Body)
}

func TestFetch_Errors(t *testing.T) {

	var bodiesSent atomic.Int32
	server := feedServer(t, &bodiesSent)

	// A missing feed
	response, err := Fetch(context.Background(), Request{URL: server.URL + "/missing"}, WithAllowPrivateIPs(true))
	require.Error(t, err)
	require.True(t, derp.IsNotFound(err))
	require.Empty(t, response.Outcome)
	require.Empty(t, response.Body)

	// A rate limit reports the host's own delay
	_, err = Fetch(context.Background(), Request{URL: server.URL + "/busy"}, WithAllowPrivateIPs(true))
	require.Error(t, err)
	isLimited, retryAfter := derp.IsTooManyRequests(err)
	require.True(t, isLimited)
	require.Equal(t, 120*time.Second, retryAfter)

	// A URL that is not one
	for _, bad := range []string{"", "not a url", "ftp://example.com/feed", "@user@example.com"} {
		_, err = Fetch(context.Background(), Request{URL: bad})
		require.Error(t, err, bad)
	}
}

func TestFetch_PrivateAddressesAreRefusedByDefault(t *testing.T) {

	var bodiesSent atomic.Int32
	server := feedServer(t, &bodiesSent)

	_, err := Fetch(context.Background(), Request{URL: server.URL + "/feed"})

	require.Error(t, err)
	require.Zero(t, bodiesSent.Load(), "the request does not reach a loopback server")
}

func TestFetch_ResponseSizeCap(t *testing.T) {

	var bodiesSent atomic.Int32
	server := feedServer(t, &bodiesSent)

	_, err := Fetch(context.Background(), Request{URL: server.URL + "/feed"}, WithAllowPrivateIPs(true), WithMaxResponseSize(64))
	require.Error(t, err, "a feed past the cap is refused")

	// A cap below one keeps the default, which this small feed fits under
	response, err := Fetch(context.Background(), Request{URL: server.URL + "/feed"}, WithAllowPrivateIPs(true), WithMaxResponseSize(0))
	require.NoError(t, err)
	require.NotEmpty(t, response.Body)
}

func TestFetch_RequestHeaders(t *testing.T) {

	var bodiesSent atomic.Int32
	server := feedServer(t, &bodiesSent)

	response, err := Fetch(context.Background(), Request{URL: server.URL + "/headers"}, WithAllowPrivateIPs(true), WithUserAgent("Test Agent"))

	require.NoError(t, err)
	require.Equal(t, acceptFeeds, response.Header.Get("X-Seen-Accept"))
	require.Equal(t, "Test Agent", response.Header.Get("X-Seen-User-Agent"))
	require.Empty(t, response.Header.Get("X-Seen-Signature"), "a feed fetch is unsigned")
}

func TestFetch_CancelledContext(t *testing.T) {

	var bodiesSent atomic.Int32
	server := feedServer(t, &bodiesSent)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := Fetch(ctx, Request{URL: server.URL + "/feed"}, WithAllowPrivateIPs(true))
	require.Error(t, err)
}

func TestNewFetchConfig(t *testing.T) {

	defaults := newFetchConfig(nil)
	require.Equal(t, defaultUserAgent, defaults.userAgent)
	require.Equal(t, DefaultMaxResponseSize, defaults.maxResponseSize)
	require.False(t, defaults.allowPrivateIPs)

	// A nil option is skipped, and a cap below one keeps the default
	config := newFetchConfig([]FetchOption{nil, WithMaxResponseSize(-1), WithAllowPrivateIPs(true)})
	require.Equal(t, DefaultMaxResponseSize, config.maxResponseSize)
	require.True(t, config.allowPrivateIPs)

	// One byte is the smallest cap
	require.Equal(t, int64(1), newFetchConfig([]FetchOption{WithMaxResponseSize(1)}).maxResponseSize)
}

// TestFetch_ErrorsOmitCredentials confirms that no error reports a credential from a feed's URL
func TestFetch_ErrorsOmitCredentials(t *testing.T) {

	var bodiesSent atomic.Int32
	server := feedServer(t, &bodiesSent)

	do := func(name string, feedURL string, options ...FetchOption) {
		t.Helper()

		_, err := Fetch(context.Background(), Request{URL: feedURL}, options...)
		require.Error(t, err, name)

		report, marshalError := json.Marshal(err)
		require.NoError(t, marshalError, name)
		require.NotContains(t, string(report), "SECRET", name)
		require.NotContains(t, err.Error(), "SECRET", name)
	}

	withPassword := strings.Replace(server.URL, "http://", "http://user:SECRET@", 1)

	do("missing", server.URL+"/missing?auth=SECRET", WithAllowPrivateIPs(true))
	do("password", withPassword+"/missing", WithAllowPrivateIPs(true))
	do("too large", server.URL+"/feed?auth=SECRET", WithAllowPrivateIPs(true), WithMaxResponseSize(64))
	do("refused address", server.URL+"/feed?auth=SECRET")
	do("no such port", "http://127.0.0.1:1/feed?auth=SECRET", WithAllowPrivateIPs(true))
	do("wrong scheme", "ftp://example.com/feed?auth=SECRET")
	do("malformed", "http://[::1/feed?auth=SECRET")
}
