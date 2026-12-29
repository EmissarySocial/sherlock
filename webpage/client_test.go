package webpage

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/EmissarySocial/hannibal/streams"
	"github.com/EmissarySocial/sherlock/activitypub"
	"github.com/EmissarySocial/sherlock/feed"
	"github.com/EmissarySocial/sherlock/metadata"
	"github.com/benpate/derp"
	"github.com/stretchr/testify/require"
)

// site serves pages and feeds by path, and counts the requests for each.
type site struct {
	server *httptest.Server
	mutex  sync.Mutex
	pages  map[string]string // path -> HTML
	feeds  map[string]string // path -> Atom
	counts map[string]int
}

func newSite(t *testing.T) *site {
	t.Helper()

	result := &site{
		pages:  map[string]string{},
		feeds:  map[string]string{},
		counts: map[string]int{},
	}

	result.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {

		contentType, body := result.answer(r.URL.Path)

		if contentType == "" {
			http.NotFound(w, r)
			return
		}

		w.Header().Set("Content-Type", contentType)
		_, _ = w.Write([]byte(body))
	}))

	t.Cleanup(result.server.Close)
	return result
}

// answer counts a request for a path, and returns the content type and body served there, or
// an empty content type when nothing is
func (s *site) answer(path string) (string, string) {

	s.mutex.Lock()
	defer s.mutex.Unlock()

	s.counts[path]++

	if body, isPage := s.pages[path]; isPage {
		return "text/html; charset=utf-8", body
	}

	if body, isFeed := s.feeds[path]; isFeed {
		return "application/atom+xml", body
	}

	return "", ""
}

func (s *site) url(path string) string {
	return s.server.URL + path
}

func (s *site) count(path string) int {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	return s.counts[path]
}

// page returns HTML whose head names a canonical address and the given feeds
func page(canonical string, feeds ...string) string {
	var head strings.Builder
	if canonical != "" {
		head.WriteString(`<link rel="canonical" href="` + canonical + `">`)
	}
	for _, feedURL := range feeds {
		head.WriteString(`<link rel="alternate" type="application/atom+xml" href="` + feedURL + `">`)
	}
	return `<html><head>` + head.String() + `</head><body>Hello</body></html>`
}

// atom returns a feed that names its home page and has one entry
func atom(title string, home string) string {
	return `<?xml version="1.0" encoding="UTF-8"?>
<feed xmlns="http://www.w3.org/2005/Atom">
	<title>` + title + `</title>
	<link rel="alternate" href="` + home + `"/>
	<id>urn:example:feed</id>
	<entry>
		<id>urn:example:entry</id>
		<title>First Post</title>
		<link rel="alternate" href="` + home + `/first"/>
		<updated>2026-12-01T00:00:00Z</updated>
	</entry>
</feed>`
}

// newStack builds the wedge over a real ActivityPub client that reads feeds
func newStack(options ...activitypub.ClientOption) Client {
	options = append([]activitypub.ClientOption{
		activitypub.WithAllowPrivateIPs(true),
		activitypub.WithFallback(feed.Fallback),
	}, options...)

	return New(activitypub.New(options...), WithAllowPrivateIPs(true))
}

func TestLoad_PageLoadsAsItsFeed(t *testing.T) {

	s := newSite(t)
	s.pages["/channel"] = page("", "/channel/feed.xml")
	s.feeds["/channel/feed.xml"] = atom("Channel", s.url("/channel"))

	actor, err := newStack().Load(s.url("/channel"))

	require.NoError(t, err)
	require.True(t, actor.IsActor())
	require.Equal(t, s.url("/channel/feed.xml"), actor.ID(), "the actor is the feed, under the feed's own id")
	require.Equal(t, "Channel", actor.Name())
}

func TestLoad_CanonicalAddressMatchesHome(t *testing.T) {

	s := newSite(t)
	s.pages["/m/channel"] = page("/channel", "/feed.xml")
	s.feeds["/feed.xml"] = atom("Channel", s.url("/channel/"))

	actor, err := newStack().Load(s.url("/m/channel"))

	require.NoError(t, err)
	require.Equal(t, s.url("/feed.xml"), actor.ID(), "a page whose canonical address is the feed's home stands for the feed")
}

func TestLoad_ArticleIsNotItsSitesFeed(t *testing.T) {

	s := newSite(t)
	s.pages["/2026/article"] = page("", "/feed.xml")
	s.feeds["/feed.xml"] = atom("Site", s.url("/"))

	_, err := newStack().Load(s.url("/2026/article"))

	require.Error(t, err, "an article that links its site's feed is not the site")
	require.Equal(t, http.StatusBadGateway, derp.ErrorCode(err), "the inner error stands")
	require.Equal(t, 1, s.count("/feed.xml"), "the feed was read once, and refused")
}

func TestLoad_LaterFeedMayMatch(t *testing.T) {

	s := newSite(t)
	s.pages["/"] = page("", "/comments.xml", "/feed.xml")
	s.feeds["/comments.xml"] = atom("Comments", s.url("/comments"))
	s.feeds["/feed.xml"] = atom("Blog", s.url("/"))

	actor, err := newStack().Load(s.url("/"))

	require.NoError(t, err)
	require.Equal(t, s.url("/feed.xml"), actor.ID())
}

func TestLoad_FeedBudget(t *testing.T) {

	s := newSite(t)
	s.pages["/"] = page("", "/a.xml", "/b.xml", "/c.xml", "/d.xml")
	s.feeds["/a.xml"] = atom("A", s.url("/a"))
	s.feeds["/b.xml"] = atom("B", s.url("/b"))
	s.feeds["/c.xml"] = atom("C", s.url("/c"))
	s.feeds["/d.xml"] = atom("D", s.url("/"))

	_, err := newStack().Load(s.url("/"))

	require.Error(t, err)
	require.Zero(t, s.count("/d.xml"), "only the first three feeds are tried")
}

func TestLoad_LargePage(t *testing.T) {

	s := newSite(t)
	s.pages["/channel"] = strings.Replace(page("", "/feed.xml"), "Hello", strings.Repeat("x", 8192), 1)
	s.feeds["/feed.xml"] = atom("Channel", s.url("/channel"))

	// The ActivityPub client refuses the page whole, and the metadata engine reads its head
	actor, err := newStack(activitypub.WithMaxResponseSize(4096)).Load(s.url("/channel"))

	require.NoError(t, err)
	require.Equal(t, s.url("/feed.xml"), actor.ID())
}

func TestLoad_FragmentIsNeverAPage(t *testing.T) {

	s := newSite(t)
	s.pages["/channel"] = page("", "/feed.xml")
	s.feeds["/feed.xml"] = atom("Channel", s.url("/channel"))

	_, err := newStack().Load(s.url("/channel#item"))

	require.Error(t, err)
	require.Equal(t, 1, s.count("/channel"), "the page was fetched once, by the inner client")
	require.Zero(t, s.count("/feed.xml"))
}

func TestLoad_MissingPageIsNotReadAgain(t *testing.T) {

	s := newSite(t)

	_, err := newStack().Load(s.url("/missing"))

	require.True(t, derp.IsNotFound(err))
	require.Equal(t, 1, s.count("/missing"))
}

func TestLoad_PageThatNamesItself(t *testing.T) {

	s := newSite(t)
	s.pages["/channel"] = page("", "/channel")

	_, err := newStack().Load(s.url("/channel"))

	require.Error(t, err)
	require.Equal(t, 2, s.count("/channel"), "once by the inner client, once for its links, and never as its own feed")
}

func TestLoad_SuccessPassesThrough(t *testing.T) {

	s := newSite(t)
	s.feeds["/feed.xml"] = atom("Channel", s.url("/channel"))

	actor, err := newStack().Load(s.url("/feed.xml"))

	require.NoError(t, err)
	require.Equal(t, s.url("/feed.xml"), actor.ID())
	require.Equal(t, 1, s.count("/feed.xml"))
}

func TestLoad_HandleIsNeverAPage(t *testing.T) {

	inner := fakeClient{err: derp.BadGateway("test", "not readable")}
	_, err := New(inner).Load("@someone@example.com")

	require.Error(t, err)
}

func TestMayBeWebPage(t *testing.T) {

	require.True(t, mayBeWebPage("https://example.com/", derp.BadGateway("", "")))
	require.True(t, mayBeWebPage("http://example.com/", tooLarge(http.StatusOK)))
	require.False(t, mayBeWebPage("http://example.com/", tooLarge(http.StatusMultipleChoices)))
	require.False(t, mayBeWebPage("http://example.com/", tooLarge(http.StatusInternalServerError)))
	require.False(t, mayBeWebPage("http://example.com/", derp.Internal("", "connection refused")))
	require.False(t, mayBeWebPage("https://example.com/", derp.NotFound("", "")))
	require.False(t, mayBeWebPage("https://example.com/", derp.Forbidden("", "")))
	require.False(t, mayBeWebPage("https://example.com/", derp.Gone("", "")))
	require.False(t, mayBeWebPage("https://example.com/#x", derp.BadGateway("", "")))
	require.False(t, mayBeWebPage("@a@example.com", derp.BadGateway("", "")))
	require.False(t, mayBeWebPage("ftp://example.com/", derp.BadGateway("", "")))
}

// TestNamesPage confirms a feed's home may be the page as asked for, as it answered, or as it names itself
func TestNamesPage(t *testing.T) {

	links := metadata.PageLinks{
		RequestURL:   "https://example.com/asked",
		FinalURL:     "https://example.com/answered",
		CanonicalURL: "https://example.com/canonical",
	}

	require.True(t, namesPage("https://example.com/asked", links))
	require.True(t, namesPage("https://example.com/answered", links))
	require.True(t, namesPage("https://example.com/canonical", links))
	require.False(t, namesPage("https://example.com/", links))
	require.False(t, namesPage("", links))
}

// tooLarge returns the 500 that remote reports for a body over its limit, carrying the response
func tooLarge(statusCode int) error {
	response := &http.Response{StatusCode: statusCode}
	return derp.Wrap(derp.WrapHTTPError(derp.Internal("", "too large"), nil, response), "", "failed", derp.WithInternal())
}

// fakeClient answers every Load with the same result
type fakeClient struct {
	err error
}

func (client fakeClient) SetRootClient(streams.Client) {}

func (client fakeClient) Load(string, ...any) (streams.Document, error) {
	return streams.NilDocument(), client.err
}

func (client fakeClient) Save(streams.Document) error { return nil }

func (client fakeClient) Delete(string) error { return nil }
