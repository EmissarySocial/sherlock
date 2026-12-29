package metadata

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/net/html"
)

// htmlDocument parses a page into the document that the discovery functions read.
func htmlDocument(t *testing.T, body string, finalURL string) *document {
	t.Helper()
	root, err := html.Parse(strings.NewReader(body))
	require.NoError(t, err)
	return &document{RequestURL: finalURL, FinalURL: finalURL, Root: root, Header: http.Header{}}
}

func TestDiscoverFeeds(t *testing.T) {

	doc := htmlDocument(t, `<html><head>
		<link rel="alternate" type="application/rss+xml" title="Posts &amp; Notes" href="/feed/">
		<link rel="alternate" type="application/activity+json" href="/actor">
		<link rel="ALTERNATE nofollow" type="Application/Atom+XML; charset=utf-8" href="https://other.example/atom.xml">
		<link rel="alternate" type="application/feed+json" href="feed.json">
		<link rel="stylesheet" type="application/rss+xml" href="/not-an-alternate">
		<link rel="alternate" type="text/html" href="/not-a-feed">
		<link rel="alternate" type="application/rss+xml" href="javascript:alert(1)">
		<link rel="alternate" type="application/rss+xml">
	</head></html>`, "https://blog.example/dir/page")

	require.Equal(t, []FeedLink{
		{URL: "https://blog.example/feed/", MediaType: "application/rss+xml", Title: "Posts & Notes"},
		{URL: "https://other.example/atom.xml", MediaType: "application/atom+xml; charset=utf-8"},
		{URL: "https://blog.example/dir/feed.json", MediaType: "application/feed+json"},
	}, discoverFeeds(doc), "every feed is reported, in document order, and nothing else is")
}

func TestDiscoverFeeds_None(t *testing.T) {
	require.Nil(t, discoverFeeds(htmlDocument(t, `<html><head><title>x</title></head></html>`, "https://blog.example/")))
	require.Nil(t, discoverFeeds(&document{ActivityStream: map[string]any{"type": "Note"}}), "a document that is not HTML advertises nothing")
}

func TestDiscoverHubs(t *testing.T) {

	doc := htmlDocument(t, `<html><head>
		<link rel="hub" href="https://hub.example/">
		<link rel="hub self" href="/local-hub">
		<link rel="hub" href="https://hub.example/">
		<link rel="hub" href="mailto:hub@example.com">
	</head></html>`, "https://blog.example/page")

	doc.Header.Add("Link", `<https://header-hub.example/>; rel="hub", <https://blog.example/feed>; rel="self"`)
	doc.Header.Add("Link", `<https://hub.example/>; rel=hub`)

	require.Equal(t, []string{
		"https://hub.example/",
		"https://blog.example/local-hub",
		"https://header-hub.example/",
	}, discoverHubs(doc))
}

func TestDiscoverHubs_None(t *testing.T) {
	require.Nil(t, discoverHubs(htmlDocument(t, `<html></html>`, "https://blog.example/")))
	require.Nil(t, discoverHubs(&document{}), "a document with no tree and no headers names nothing")
}

func TestFindAlternateLink_StillFindsActivityStreams(t *testing.T) {

	doc := htmlDocument(t, `<html><head>
		<link rel="alternate" type="application/rss+xml" href="/feed/">
		<link rel="alternate" type="application/activity+json" href="/actor">
		<link rel="alternate" type="application/ld+json" href="/second">
	</head></html>`, "https://blog.example/page")

	require.Equal(t, "https://blog.example/actor", findAlternateLink(doc.Root, doc.FinalURL), "the first ActivityStreams alternate wins")
	require.Empty(t, findAlternateLink(htmlDocument(t, `<html></html>`, "https://blog.example/").Root, "https://blog.example/"))
}

func TestIsFeed(t *testing.T) {
	require.True(t, isFeed("application/rss+xml"))
	require.True(t, isFeed("application/atom+xml; charset=UTF-8"))
	require.True(t, isFeed("APPLICATION/FEED+JSON"))
	require.False(t, isFeed("application/json"))
	require.False(t, isFeed("application/activity+json"))
	require.False(t, isFeed("text/html"))
	require.False(t, isFeed(""))
	require.False(t, isFeed(";;;"))
}

func TestHasRelation(t *testing.T) {
	require.True(t, hasRelation("alternate", "alternate"))
	require.True(t, hasRelation("  nofollow   ALTERNATE ", "alternate"))
	require.False(t, hasRelation("alternates", "alternate"))
	require.False(t, hasRelation("", "alternate"))
}

func TestLinkHeaderTargets(t *testing.T) {
	require.Equal(t, []string{"https://a.example/", "/b"}, linkHeaderTargets([]string{`<https://a.example/>; rel="hub", </b>; type="x"; rel=hub`}, "hub"))
	require.Empty(t, linkHeaderTargets([]string{`https://a.example/; rel="hub"`, `<https://a.example/>`, `<x>; rel="self"`, `;;,,==`, ``}, "hub"))
	require.Empty(t, linkHeaderTargets([]string{`<https://a.example/; rel="hub"`, `https://a.example/>; rel="hub"`}, "hub"))
	require.Empty(t, linkHeaderTargets([]string{`<https://a.example/>; title="hub"`, `<https://a.example/>; hub`}, "hub"))
	require.Empty(t, linkHeaderTargets(nil, "hub"))
}

func TestMetadata_FeedsAndHubs(t *testing.T) {

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Link", `<https://header-hub.example/>; rel="hub"`)
		_, _ = w.Write([]byte(`<html><head><title>A Blog</title>
			<link rel="alternate" type="application/rss+xml" title="RSS" href="/feed.xml">
			<link rel="alternate" type="application/atom+xml" href="/atom.xml">
			<link rel="hub" href="https://page-hub.example/">
		</head><body></body></html>`))
	}))
	defer server.Close()

	preview := fetchMetadata(t, server.URL)

	require.Equal(t, "A Blog", preview.Title)
	require.Equal(t, []FeedLink{
		{URL: server.URL + "/feed.xml", MediaType: "application/rss+xml", Title: "RSS"},
		{URL: server.URL + "/atom.xml", MediaType: "application/atom+xml"},
	}, preview.Feeds, "the page's feeds are reported and none is followed")
	require.Equal(t, []string{"https://page-hub.example/", "https://header-hub.example/"}, preview.Hubs)
}

func TestMetadata_PageWithoutFeeds(t *testing.T) {

	server := serveHTML(`<html><head><title>No feeds</title></head><body></body></html>`)
	defer server.Close()

	preview := fetchMetadata(t, server.URL)

	require.Nil(t, preview.Feeds)
	require.Nil(t, preview.Hubs)
}

// FuzzDiscoverFeeds checks that no page can make feed discovery panic or report a link that
// is not an absolute web link.
func FuzzDiscoverFeeds(f *testing.F) {

	f.Add(`<link rel="alternate" type="application/rss+xml" href="/feed">`, `<https://hub.example/>; rel="hub"`)
	f.Add(`<link rel=hub href=//hub.example>`, `;;;`)
	f.Add(`<link rel="alternate" type="application/atom+xml" href="javascript:alert(1)">`, ``)

	f.Fuzz(func(t *testing.T, body string, linkHeader string) {

		root, err := html.Parse(strings.NewReader(body))

		if err != nil {
			return
		}

		doc := &document{FinalURL: "https://fuzz.example/page", Root: root, Header: http.Header{}}
		doc.Header.Add("Link", linkHeader)

		for _, link := range discoverFeeds(doc) {
			if !strings.HasPrefix(link.URL, "http://") && !strings.HasPrefix(link.URL, "https://") {
				t.Fatalf("feed link %q is not a web link", link.URL)
			}
		}

		for _, hub := range discoverHubs(doc) {
			if !strings.HasPrefix(hub, "http://") && !strings.HasPrefix(hub, "https://") {
				t.Fatalf("hub %q is not a web link", hub)
			}
		}
	})
}
