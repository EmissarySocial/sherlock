package metadata

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLinks(t *testing.T) {

	server := serveHTML(`<html><head>
		<link rel="canonical" href="/channel/home">
		<meta property="og:url" content="/not-the-pick">
		<link rel="alternate" type="application/rss+xml" href="/feed.xml">
		<link rel="alternate" type="application/atom+xml" href="/atom.xml">
	</head></html>`)
	defer server.Close()

	result, err := Links(context.Background(), server.URL+"/page", WithAllowPrivateIPs(true))
	require.NoError(t, err)

	require.Equal(t, server.URL+"/page", result.RequestURL)
	require.Equal(t, server.URL+"/page", result.FinalURL)
	require.Equal(t, server.URL+"/channel/home", result.CanonicalURL, "rel=canonical outranks og:url")
	require.Equal(t, []FeedLink{
		{URL: server.URL + "/feed.xml", MediaType: "application/rss+xml"},
		{URL: server.URL + "/atom.xml", MediaType: "application/atom+xml"},
	}, result.Feeds)
}

func TestLinks_NoCanonical(t *testing.T) {

	server := serveHTML(`<html><head><title>Plain</title></head></html>`)
	defer server.Close()

	result, err := Links(context.Background(), server.URL, WithAllowPrivateIPs(true))
	require.NoError(t, err)
	require.Empty(t, result.CanonicalURL)
	require.Empty(t, result.Feeds)
}

func TestLinks_CanonicalOnAnotherOriginIsIgnored(t *testing.T) {

	server := serveHTML(`<html><head><link rel="canonical" href="https://elsewhere.example/page"></head></html>`)
	defer server.Close()

	result, err := Links(context.Background(), server.URL, WithAllowPrivateIPs(true))
	require.NoError(t, err)
	require.Empty(t, result.CanonicalURL, "a page cannot name another origin as its own address")
}

// A large page is truncated, not refused, so the links in its head are still read
func TestLinks_LargePageIsTruncated(t *testing.T) {

	body := `<html><head><link rel="alternate" type="application/rss+xml" href="/feed.xml"></head><body>` +
		strings.Repeat("x", 4096) + `</body></html>`

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(body))
	}))
	defer server.Close()

	result, err := Links(context.Background(), server.URL, WithAllowPrivateIPs(true), WithMaxResponseSize(1024))
	require.NoError(t, err)
	require.Equal(t, []FeedLink{{URL: server.URL + "/feed.xml", MediaType: "application/rss+xml"}}, result.Feeds)
}

func TestLinks_EmptyURL(t *testing.T) {
	_, err := Links(context.Background(), "")
	require.Error(t, err)
}
