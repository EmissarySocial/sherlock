package activitypub

import (
	"net/http"
	"strings"
	"testing"

	"github.com/EmissarySocial/hannibal/streams"
	"github.com/benpate/derp"
	"github.com/stretchr/testify/require"
)

// fallbackTestSize is a response size above streams.MaxResponseSize and below the raised cap
const fallbackTestSize = streams.MaxResponseSize + 1024

// servePaddedToy serves a toy document of the given size and content type
func servePaddedToy(server *fallbackServer, path string, contentType string, size int) {
	server.handle(path, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", contentType)
		_, _ = w.Write([]byte(strings.Repeat("a", size-1) + "|"))
	})
}

// TestFallbackSize_RaisesTheCapForAFeed confirms a large response in another format reaches the fallback
func TestFallbackSize_RaisesTheCapForAFeed(t *testing.T) {

	server := newFallbackServer(t)
	servePaddedToy(server, "/feed", "application/rss+xml; charset=utf-8", fallbackTestSize)
	client, fallback := toyClient(WithFallbackResponseSize(2 * streams.MaxResponseSize))

	result, err := client.Load(server.url("/feed"))

	require.NoError(t, err)
	require.Equal(t, fallbackTestSize-1, len(result.Name()))
	require.Equal(t, 1, fallback.count())
}

// TestFallbackSize_DefaultKeepsTheCap confirms that without the option, the same response is refused
func TestFallbackSize_DefaultKeepsTheCap(t *testing.T) {

	server := newFallbackServer(t)
	servePaddedToy(server, "/feed", "application/rss+xml", fallbackTestSize)
	client, fallback := toyClient()

	_, err := client.Load(server.url("/feed"))

	require.Error(t, err)
	require.Zero(t, fallback.count())
}

// TestFallbackSize_ActivityPubKeepsTheCap confirms an ActivityPub document is never read under the raised cap
func TestFallbackSize_ActivityPubKeepsTheCap(t *testing.T) {

	server := servePaddedActor(t, streams.MaxResponseSize+1)
	client, _ := toyClient(WithFallbackResponseSize(2 * streams.MaxResponseSize))

	_, err := client.Load(server.URL)

	require.Error(t, err)
}

// TestFallbackSize_WebPageKeepsTheCap confirms an HTML page is not read under the raised cap
func TestFallbackSize_WebPageKeepsTheCap(t *testing.T) {

	server := newFallbackServer(t)
	servePaddedToy(server, "/page", "text/html; charset=utf-8", fallbackTestSize)
	client, fallback := toyClient(WithFallbackResponseSize(2 * streams.MaxResponseSize))

	_, err := client.Load(server.url("/page"))

	require.Error(t, err)
	require.Zero(t, fallback.count())
}

// TestFallbackSize_NoFallbackKeepsTheCap confirms the option does nothing for a Client with no fallback
func TestFallbackSize_NoFallbackKeepsTheCap(t *testing.T) {

	server := newFallbackServer(t)
	servePaddedToy(server, "/feed", "application/rss+xml", fallbackTestSize)
	client := New(WithAllowPrivateIPs(true), WithFallbackResponseSize(2*streams.MaxResponseSize))

	_, err := client.Load(server.url("/feed"))

	require.Error(t, err)
}

// TestUsesFallbackSize confirms which content types are read under the fallback's cap
func TestUsesFallbackSize(t *testing.T) {
	require.True(t, usesFallbackSize("application/rss+xml"))
	require.True(t, usesFallbackSize("text/xml; charset=utf-8"))
	require.True(t, usesFallbackSize(""))
	require.False(t, usesFallbackSize("application/activity+json"))
	require.False(t, usesFallbackSize(`application/ld+json; profile="https://www.w3.org/ns/activitystreams"`))
	require.False(t, usesFallbackSize("TEXT/HTML; charset=utf-8"))
	require.False(t, usesFallbackSize("application/xhtml+xml"))
}

// TestFallbackSize_ErrorKeepsTheCap confirms an error's body is never read under the raised cap
func TestFallbackSize_ErrorKeepsTheCap(t *testing.T) {

	do := func(statusCode int) {
		t.Run(http.StatusText(statusCode), func(t *testing.T) {

			server := newFallbackServer(t)
			server.handle("/feed", func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/rss+xml")
				w.WriteHeader(statusCode)
				_, _ = w.Write([]byte(strings.Repeat("a", fallbackTestSize)))
			})
			client, fallback := toyClient(WithFallbackResponseSize(2 * streams.MaxResponseSize))

			_, err := client.Load(server.url("/feed"))

			require.Error(t, err)
			require.Equal(t, "Response body exceeds maximum size", derp.RootMessage(err))
			require.Zero(t, fallback.count())
		})
	}

	// 300 is the first status past the successful ones
	do(http.StatusMultipleChoices)
	do(http.StatusNotFound)
}
