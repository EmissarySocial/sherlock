package metadata

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/benpate/remote"
	"github.com/stretchr/testify/require"
)

// TestNewConfig_NilOption confirms a nil option is skipped instead of panicking, and the others still apply
func TestNewConfig_NilOption(t *testing.T) {

	server := serveHTML(`<html><head><title>Hello</title></head></html>`)
	t.Cleanup(server.Close)

	require.NotPanics(t, func() {
		preview, err := Get(t.Context(), server.URL, nil, WithAllowPrivateIPs(true), nil)
		require.NoError(t, err)
		require.Equal(t, "Hello", preview.Title)

		_, err = Links(t.Context(), server.URL, nil, WithAllowPrivateIPs(true))
		require.NoError(t, err)
	})
}

// TestWithMaxResponseSize_BelowOneKeepsDefault confirms a cap below one keeps the default
func TestWithMaxResponseSize_BelowOneKeepsDefault(t *testing.T) {

	for _, value := range []int64{0, -1} {
		config := newConfig(WithMaxResponseSize(value))
		require.Equal(t, int64(DefaultMaxResponseSize), config.maxResponseSize())
	}
}

// TestWithRemoteOptions_ReachEveryRequest confirms the options are sent with the page, its
// ActivityStreams alternate, and its oEmbed endpoint
func TestWithRemoteOptions_ReachEveryRequest(t *testing.T) {

	received := make(map[string]string)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {

		received[r.URL.Path] = r.Header.Get("X-Test")

		switch r.URL.Path {

		case "/page":
			w.Header().Set("Content-Type", "text/html")
			_, _ = fmt.Fprint(w, `<html><head>
				<link rel="alternate" type="application/activity+json" href="/object">
				<link rel="alternate" type="application/json+oembed" href="/oembed">
			</head></html>`)

		case "/object":
			w.Header().Set("Content-Type", "application/activity+json")
			_, _ = fmt.Fprint(w, `{"type":"Article","name":"Silver Blaze"}`)

		case "/oembed":
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprint(w, `{"version":"1.0","type":"link","provider_name":"The Strand"}`)
		}
	}))
	t.Cleanup(server.Close)

	stamp := remote.Option{
		BeforeRequest: func(transaction *remote.Transaction) error {
			transaction.Header("X-Test", "yes")
			return nil
		},
	}

	preview, err := Get(t.Context(), server.URL+"/page", WithAllowPrivateIPs(true), WithRemoteOptions(stamp))

	require.NoError(t, err)
	require.Equal(t, "Silver Blaze", preview.Title)
	require.NotNil(t, preview.Provider)
	require.Equal(t, "The Strand", preview.Provider.Name)
	require.Equal(t, map[string]string{"/page": "yes", "/object": "yes", "/oembed": "yes"}, received)
}
