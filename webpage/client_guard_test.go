package webpage

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/EmissarySocial/hannibal/streams"
	"github.com/EmissarySocial/sherlock/activitypub"
	"github.com/EmissarySocial/sherlock/feed"
	"github.com/stretchr/testify/require"
)

// TestNew_NilInnerClient confirms a Client with no inner client reports an error instead of panicking
func TestNew_NilInnerClient(t *testing.T) {

	for name, client := range map[string]Client{
		"New(nil)":              New(nil),
		"New(nil *activitypub)": New((*activitypub.Client)(nil)),
		"New(nil, nil)":         New(nil, nil),
		"Client{}":              {},
	} {
		t.Run(name, func(t *testing.T) {
			require.NotPanics(t, func() { client.SetRootClient(nil) })

			_, err := client.Load("https://example.com/")
			require.Error(t, err)
			require.Error(t, client.Save(streams.NewDocument(map[string]any{})))
			require.Error(t, client.Delete("https://example.com/"))
		})
	}
}

// TestLoad_DeadlineCoversTheFeeds confirms a slow feed is abandoned when the Client's timeout ends
func TestLoad_DeadlineCoversTheFeeds(t *testing.T) {

	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/channel":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(page("", "/feed.xml")))
		case "/feed.xml":
			// The feed answers only after the client has given up
			select {
			case <-r.Context().Done():
			case <-time.After(5 * time.Second):
			}
			w.Header().Set("Content-Type", "application/atom+xml")
			_, _ = w.Write([]byte(atom("Channel", server.URL+"/channel")))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)

	inner := activitypub.New(activitypub.WithAllowPrivateIPs(true), activitypub.WithFallback(feed.Fallback))
	client := New(inner, WithAllowPrivateIPs(true), WithTimeout(300*time.Millisecond))

	start := time.Now()
	_, err := client.Load(server.URL + "/channel")

	require.Error(t, err)
	require.Less(t, time.Since(start), 3*time.Second)
}
