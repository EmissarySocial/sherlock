package metadata

import (
	"math"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestWithMaxResponseSize_Largest confirms the largest possible cap reads the page, and does not wrap
// around to a cap that reads nothing
func TestWithMaxResponseSize_Largest(t *testing.T) {

	server := serveHTML(`<html><head>
		<title>The Red-Headed League</title>
		<link rel="alternate" type="application/rss+xml" href="/feed.xml">
	</head></html>`)
	t.Cleanup(server.Close)

	for _, size := range []int64{math.MaxInt64 - 1, math.MaxInt64} {

		preview, err := Get(t.Context(), server.URL, WithAllowPrivateIPs(true), WithMaxResponseSize(size))
		require.NoError(t, err)
		require.Equal(t, "The Red-Headed League", preview.Title)

		links, err := Links(t.Context(), server.URL, WithAllowPrivateIPs(true), WithMaxResponseSize(size))
		require.NoError(t, err)
		require.Equal(t, []FeedLink{{URL: server.URL + "/feed.xml", MediaType: contentTypeRSS}}, links.Feeds)
	}
}
