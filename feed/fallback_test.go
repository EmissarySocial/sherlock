package feed

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFallback_Feed(t *testing.T) {

	document, claimedID, err := Fallback(fixture(t, "rss2.xml"), http.Header{}, "https://blog.example/rss")

	require.NoError(t, err)
	require.Equal(t, "https://blog.example/rss", document["id"], "the document is built under the id it was given")
	require.Equal(t, "https://blog.example/feed.xml", claimedID, "and the feed's own claim is reported beside it")
	require.Equal(t, "Service", document["type"])
}

func TestFallback_NoSelfLinkClaimsNothing(t *testing.T) {

	_, claimedID, err := Fallback(fixture(t, "rss091.xml"), http.Header{}, "https://old.example/rss")

	require.NoError(t, err)
	require.Empty(t, claimedID)
}

func TestFallback_LinkHeader(t *testing.T) {

	header := http.Header{}
	header.Add("Link", `<https://header-hub.example/>; rel="hub", </canonical.xml>; rel="self"`)

	document, claimedID, err := Fallback(fixture(t, "rss091.xml"), header, "https://old.example/rss")

	require.NoError(t, err)
	require.Equal(t, "https://old.example/canonical.xml", claimedID, "the header's self link is used when the body has none")
	require.Equal(t, map[string]any{"websub": "https://header-hub.example/"}, document["endpoints"])
}

func TestFallback_BodySelfLinkBeatsHeader(t *testing.T) {

	header := http.Header{}
	header.Add("Link", `<https://elsewhere.example/feed>; rel="self"`)

	_, claimedID, err := Fallback(fixture(t, "rss2.xml"), header, "https://blog.example/rss")

	require.NoError(t, err)
	require.Equal(t, "https://blog.example/feed.xml", claimedID)
}

func TestFallback_NotAFeed(t *testing.T) {

	document, claimedID, err := Fallback(fixture(t, "page.html"), http.Header{}, "https://example.com/")

	require.Error(t, err)
	require.True(t, IsNotAFeed(err), "the reason survives the wrap")
	require.Nil(t, document)
	require.Empty(t, claimedID)
}

func TestLinkHeader(t *testing.T) {

	check := func(value string, relation string, expected ...string) {
		t.Helper()
		header := http.Header{}
		header.Add("Link", value)
		require.ElementsMatch(t, expected, linkHeader(header, relation, "https://example.com/dir/feed"), value)
	}

	check(`<https://hub.example/>; rel="hub"`, "hub", "https://hub.example/")
	check(`<https://hub.example/>; rel=hub`, "hub", "https://hub.example/")
	check(`<https://hub.example/>; REL="HUB"`, "hub", "https://hub.example/")
	check(`<https://a.example/>; rel="self hub"`, "hub", "https://a.example/")
	check(`<https://a.example/>; rel="hub", <https://b.example/>; rel="hub"`, "hub", "https://a.example/", "https://b.example/")
	check(`<https://a.example/>; rel="hub", <https://a.example/>; rel="hub"`, "hub", "https://a.example/")
	check(`</hub>; rel="hub"`, "hub", "https://example.com/hub")
	check(`<https://a.example/>; type="text/html"; rel="hub"`, "hub", "https://a.example/")

	// Entries that name nothing usable
	check(`<https://a.example/>; rel="self"`, "hub")
	check(`https://a.example/; rel="hub"`, "hub")
	check(`<https://a.example/>`, "hub")
	check(`<https://a.example/; rel="hub"`, "hub")
	check(`x/hub>; rel="hub"`, "hub")
	check(`<https://a.example/>; title="hub"`, "hub")
	check(`<https://a.example/>; hub`, "hub")
	check(`<javascript:alert(1)>; rel="hub"`, "hub")
	check(`<>; rel="hub"`, "hub")
	check(``, "hub")
	check(`;;;,,,===`, "hub")

	require.Empty(t, linkHeader(nil, "hub", "https://example.com/"), "a nil header names nothing")
}

func TestFallback_ErrorOmitsCredentials(t *testing.T) {

	_, _, err := Fallback(fixture(t, "page.html"), http.Header{}, "https://example.com/feed?auth=SECRET")
	require.Error(t, err)

	report, marshalError := json.Marshal(err)
	require.NoError(t, marshalError)
	require.NotContains(t, string(report), "SECRET")
	require.Contains(t, string(report), "https://example.com/feed", "the feed can still be recognized")
}
