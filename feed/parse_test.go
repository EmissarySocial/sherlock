package feed

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/benpate/derp"
	"github.com/stretchr/testify/require"
)

// fixture reads one file from testdata.
func fixture(t testing.TB, name string) []byte {
	t.Helper()
	body, err := os.ReadFile(filepath.Join("testdata", name)) // #nosec G304 -- test fixture, fixed directory
	require.NoError(t, err)
	return body
}

// mustParse parses one fixture, failing the test on an error.
func mustParse(t *testing.T, name string, baseURL string) Feed {
	t.Helper()
	result, err := Parse(fixture(t, name), baseURL)
	require.NoError(t, err, "parsing %s", name)
	return result
}

func TestParse_RSS2(t *testing.T) {

	feed := mustParse(t, "rss2.xml", "https://blog.example/feed.xml")

	require.Equal(t, FormatRSS, feed.Format)
	require.Equal(t, "Example & Co. Blog", feed.Title)
	require.Equal(t, "Notes from Example", feed.Description, "markup is removed from text values")
	require.Equal(t, "https://blog.example/", feed.HomeURL)
	require.Equal(t, "https://blog.example/feed.xml", feed.SelfURL)
	require.Equal(t, "https://blog.example/images/logo.png", feed.IconURL, "a relative image resolves against the base")
	require.Equal(t, "en-us", feed.Language)
	require.Equal(t, []string{"https://hub.example/"}, feed.Hubs, "atom:link rel=hub is read from an RSS body")
	require.Equal(t, 90*time.Minute, feed.TTL)
	require.Equal(t, time.Date(2026, 11, 2, 10, 0, 0, 0, time.UTC), feed.Updated)
	require.Len(t, feed.Items, 4)

	first := feed.Items[0]
	require.Equal(t, "tag:blog.example,2026:first", first.GUID)
	require.Equal(t, "https://blog.example/posts/first", first.URL, "a relative item link resolves")
	require.Equal(t, "First post", first.Title)
	require.Equal(t, "A short summary.", first.Summary)
	require.Equal(t, time.Date(2026, 11, 1, 8, 30, 0, 0, time.UTC), first.Published)
	require.Equal(t, []Author{{Name: "Jane Doe"}}, first.Authors, "the email address is left behind")
	require.Equal(t, []string{"World News", "go"}, first.Categories)
	require.Contains(t, first.ContentHTML, `href="https://blog.example/about"`, "relative links in content resolve")
	require.Contains(t, first.ContentHTML, `src="https://blog.example/pic.png"`)
	require.NotContains(t, first.ContentHTML, "script", "content is sanitized")
	require.NotContains(t, first.ContentHTML, "alert")
}

func TestParse_UndatedItemStaysUndated(t *testing.T) {

	feed := mustParse(t, "rss2.xml", "https://blog.example/feed.xml")
	undated := feed.Items[1]

	require.True(t, undated.Published.IsZero(), "a missing date is not invented")
	require.True(t, undated.Updated.IsZero())
	require.Equal(t, "Markup in the description", undated.Summary)
	require.Equal(t, "<p>Markup in the description</p>", undated.ContentHTML, "a marked-up description is also the content")
}

func TestParse_MalformedLinkDropsOnlyTheLink(t *testing.T) {

	feed := mustParse(t, "rss2.xml", "https://blog.example/feed.xml")
	bad := feed.Items[2]

	require.Equal(t, "Bad link", bad.Title)
	require.Empty(t, bad.URL, "the malformed link is dropped")
	require.Equal(t, "bad-link-guid", bad.GUID, "and the item survives")
}

func TestParse_RSS091(t *testing.T) {

	feed := mustParse(t, "rss091.xml", "https://old.example/rss")

	require.Equal(t, FormatRSS, feed.Format)
	require.Equal(t, "Old News", feed.Title)
	require.Empty(t, feed.SelfURL, "a feed that names no self link claims nothing")
	require.Empty(t, feed.Hubs)
	require.Zero(t, feed.TTL)
	require.Len(t, feed.Items, 1)
	require.Equal(t, "https://old.example/1", feed.Items[0].URL)
}

func TestParse_RSS10(t *testing.T) {

	feed := mustParse(t, "rss10.xml", "https://rdf.example/feed.rdf")

	require.Equal(t, FormatRSS, feed.Format)
	require.Equal(t, "RDF Site", feed.Title)
	require.Equal(t, 30*time.Minute, feed.TTL, "hourly, twice per period")
	require.Len(t, feed.Items, 1)
	require.Equal(t, "RDF item", feed.Items[0].Title)
	require.Equal(t, time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC), feed.Items[0].Published)
}

func TestParse_AtomWithMediaRSS(t *testing.T) {

	feed := mustParse(t, "atom.xml", "https://video.example/feeds/videos.xml?channel_id=abc")

	require.Equal(t, FormatAtom, feed.Format)
	require.Equal(t, "Video Channel", feed.Title)
	require.Equal(t, "https://video.example/feeds/videos.xml?channel_id=abc", feed.SelfURL)
	require.Equal(t, "https://video.example/channel/abc", feed.HomeURL)
	require.Equal(t, []string{"https://pubsubhubbub.example/subscribe"}, feed.Hubs)
	require.Equal(t, []Author{{Name: "Channel Owner", URL: "https://video.example/channel/abc"}}, feed.Authors)
	require.Len(t, feed.Items, 1)

	item := feed.Items[0]
	require.Equal(t, "yt:video:xyz", item.GUID)
	require.Equal(t, "https://video.example/watch?v=xyz", item.URL)
	require.Equal(t, []Enclosure{{URL: "https://video.example/v/xyz.mp4", MediaType: "video/mp4", Length: 1024}}, item.Enclosures)
	require.Equal(t, "https://img.example/xyz/hq.jpg", item.ImageURL)
	require.Equal(t, 125*time.Second, item.Duration)
	require.Equal(t, time.Date(2026, 11, 2, 18, 0, 0, 0, time.UTC), item.Published)
	require.Equal(t, time.Date(2026, 11, 3, 9, 0, 0, 0, time.UTC), item.Updated)
}

func TestParse_Atom03(t *testing.T) {

	feed := mustParse(t, "atom03.xml", "https://atom03.example/atom.xml")

	require.Equal(t, FormatAtom, feed.Format)
	require.Equal(t, "Atom 0.3", feed.Title)
	require.Len(t, feed.Items, 1)
	require.Equal(t, "tag:atom03.example,2026:1", feed.Items[0].GUID)
	require.Equal(t, "https://atom03.example/1", feed.Items[0].URL)
}

func TestParse_JSONFeed11(t *testing.T) {

	feed := mustParse(t, "jsonfeed11.json", "https://json.example/feed.json")

	require.Equal(t, FormatJSON, feed.Format)
	require.Equal(t, "JSON Blog", feed.Title)
	require.Equal(t, "https://json.example/", feed.HomeURL)
	require.Equal(t, "https://json.example/feed.json", feed.SelfURL)
	require.Equal(t, "https://json.example/icon.png", feed.IconURL)
	require.Equal(t, []string{"https://websub.example/hub"}, feed.Hubs, "only WebSub hubs are kept")
	require.Equal(t, []Author{{Name: "Sam Json", URL: "https://json.example/sam"}}, feed.Authors)
	require.Len(t, feed.Items, 1)

	item := feed.Items[0]
	require.Equal(t, "https://json.example/posts/1", item.GUID)
	require.Equal(t, "JSON post", item.Title)
	require.Equal(t, "JSON summary", item.Summary)
	require.Equal(t, "<p>JSON <em>content</em></p>", item.ContentHTML)
	require.Equal(t, []string{"json", "feeds"}, item.Categories)
	require.Equal(t, "https://json.example/1.jpg", item.ImageURL)
	require.Equal(t, []Enclosure{{URL: "https://json.example/1.mp3", MediaType: "audio/mpeg", Length: 2048}}, item.Enclosures)
}

func TestParse_JSONFeed10(t *testing.T) {

	feed := mustParse(t, "jsonfeed10.json", "https://json10.example/feed.json")

	require.Equal(t, FormatJSON, feed.Format)
	require.Equal(t, "JSON Feed 1.0", feed.Title)
	require.Empty(t, feed.Hubs)
	require.Len(t, feed.Items, 1)
	require.Equal(t, "1", feed.Items[0].GUID)
}

func TestParse_Podcast(t *testing.T) {

	feed := mustParse(t, "podcast.xml", "https://pod.example/feed")

	require.Equal(t, "The Example Podcast", feed.Title)
	require.Equal(t, "https://pod.example/cover.jpg", feed.IconURL)
	require.Len(t, feed.Items, 1)

	episode := feed.Items[0]
	require.Equal(t, "ep-1", episode.GUID)
	require.Empty(t, episode.URL, "an episode with no link has none")
	require.Equal(t, []Enclosure{{URL: "https://cdn.pod.example/ep1.mp3", MediaType: "audio/mpeg", Length: 12345678}}, episode.Enclosures)
	require.Equal(t, time.Hour+2*time.Minute+3*time.Second, episode.Duration)
	require.Equal(t, "https://pod.example/ep1.jpg", episode.ImageURL)
}

func TestParse_Encodings(t *testing.T) {

	latin := mustParse(t, "latin1.xml", "https://latin.example/feed")
	require.Equal(t, "Café Latin", latin.Title, "ISO-8859-1 is transcoded")
	require.Equal(t, "Crème", latin.Items[0].Title)

	bom := mustParse(t, "utf8bom.xml", "https://bom.example/feed")
	require.Equal(t, "BOM Feed", bom.Title, "a UTF-8 byte order mark is skipped")

	wide := mustParse(t, "utf16.xml", "https://wide.example/feed")
	require.Equal(t, "Wide Feed", wide.Title, "UTF-16 is transcoded")
}

func TestParse_NotAFeed(t *testing.T) {

	check := func(name string, body []byte, kind string) {
		t.Helper()
		result, err := Parse(body, "https://example.com/")
		require.Error(t, err, name)
		require.True(t, IsNotAFeed(err), name)
		require.Contains(t, derp.Details(err), kind, name)
		require.Empty(t, result.Items, name)
	}

	check("html", fixture(t, "page.html"), bodyKindHTML)
	check("json object", []byte(`{"type":"Person","id":"https://example.com/a"}`), bodyKindJSON)
	check("json feed without a version", []byte(`{"title":"x","items":[]}`), bodyKindJSON)
	check("json array", []byte(`[1,2,3]`), bodyKindJSON)
	check("empty", []byte{}, bodyKindUnknown)
	check("nil", nil, bodyKindUnknown)
	check("whitespace", []byte("  \n\t "), bodyKindUnknown)
	check("plain text", []byte("hello world"), bodyKindUnknown)
	check("truncated xml", []byte(`<?xml version="1.0"?><rss version="2.0"><channel><title>x`), bodyKindUnknown)
	check("invalid utf-8", []byte{0xff, 0xfe, 0xfd, 0x00, 0x01}, bodyKindUnknown)
}

func TestIsNotAFeed_OtherErrors(t *testing.T) {
	require.False(t, IsNotAFeed(nil))
	require.False(t, IsNotAFeed(derp.NotFound("here", "not found")))
	require.False(t, IsNotAFeed(derp.BadRequest("here", "bad request")))
}

func TestParse_ResultSharesNothingAcrossCalls(t *testing.T) {

	body := fixture(t, "rss2.xml")

	first, err := Parse(body, "https://blog.example/feed.xml")
	require.NoError(t, err)

	second, err := Parse(body, "https://blog.example/feed.xml")
	require.NoError(t, err)

	// Writing into one result must not reach the other
	first.Items[0].Categories[0] = "changed"
	first.Hubs[0] = "changed"

	require.Equal(t, "World News", second.Items[0].Categories[0])
	require.Equal(t, "https://hub.example/", second.Hubs[0])
}

func TestBodyKind(t *testing.T) {
	require.Equal(t, bodyKindHTML, bodyKind([]byte("  <!DOCTYPE HTML><html>")))
	require.Equal(t, bodyKindHTML, bodyKind([]byte("<HTML lang=en>")))
	require.Equal(t, bodyKindJSON, bodyKind([]byte("\n{}")))
	require.Equal(t, bodyKindUnknown, bodyKind([]byte("<rss>")))
	require.Equal(t, bodyKindUnknown, bodyKind(nil))
}

func TestSyndicationPeriod(t *testing.T) {
	require.Equal(t, time.Hour, syndicationPeriod("Hourly"))
	require.Equal(t, 24*time.Hour, syndicationPeriod("daily"))
	require.Equal(t, 7*24*time.Hour, syndicationPeriod("weekly"))
	require.Equal(t, 30*24*time.Hour, syndicationPeriod("monthly"))
	require.Equal(t, 365*24*time.Hour, syndicationPeriod("yearly"))
	require.Zero(t, syndicationPeriod("fortnightly"))
	require.Zero(t, syndicationPeriod(""))
}

func TestRSSTTL_ZeroFrequencyDoesNotDivideByZero(t *testing.T) {

	body := []byte(`<rss version="2.0" xmlns:sy="http://purl.org/rss/1.0/modules/syndication/"><channel><title>t</title>` +
		`<sy:updatePeriod>daily</sy:updatePeriod><sy:updateFrequency>0</sy:updateFrequency></channel></rss>`)

	feed, err := Parse(body, "https://example.com/feed")
	require.NoError(t, err)
	require.Equal(t, 24*time.Hour, feed.TTL)
}

func TestRSSTTL_NegativeAndJunkAreIgnored(t *testing.T) {

	for _, ttl := range []string{"-5", "0", "soon", "", "99999999999999999999"} {
		body := []byte(`<rss version="2.0"><channel><title>t</title><ttl>` + ttl + `</ttl></channel></rss>`)
		feed, err := Parse(body, "https://example.com/feed")
		require.NoError(t, err)
		require.Zero(t, feed.TTL, "ttl %q", ttl)
	}
}

// TestRSSTTL_ZeroFallsThrough confirms a <ttl> of zero says nothing, so the syndication module is read
func TestRSSTTL_ZeroFallsThrough(t *testing.T) {

	body := []byte(`<rss version="2.0" xmlns:sy="http://purl.org/rss/1.0/modules/syndication/"><channel><title>t</title>` +
		`<ttl>0</ttl><sy:updatePeriod>daily</sy:updatePeriod><sy:updateFrequency>2</sy:updateFrequency></channel></rss>`)

	feed, err := Parse(body, "https://example.com/feed")
	require.NoError(t, err)
	require.Equal(t, 12*time.Hour, feed.TTL)
}

// TestParse_ItemLinksResolveAgainstTheHomePage confirms an item's relative link belongs to the page
// that the feed names, or to the feed's own URL when it names none
func TestParse_ItemLinksResolveAgainstTheHomePage(t *testing.T) {

	do := func(name string, home string, expected string) {
		t.Run(name, func(t *testing.T) {
			body := []byte(`<rss version="2.0"><channel><title>t</title>` + home +
				`<item><title>First</title><link>/first</link></item></channel></rss>`)

			feed, err := Parse(body, "https://feeds.example/rss")
			require.NoError(t, err)
			require.Len(t, feed.Items, 1)
			require.Equal(t, expected, feed.Items[0].URL)
		})
	}

	do("home page", `<link>https://blog.example/</link>`, "https://blog.example/first")
	do("no home page", ``, "https://feeds.example/first")
}

func TestRSSTTL_LargeValueIsClamped(t *testing.T) {

	require.Equal(t, 8760*time.Hour, maxTTL, "the longest interval is one year")

	// 2147483647 minutes overflows a time.Duration when it is multiplied
	for _, ttl := range []string{"2147483647", "600000"} {
		body := []byte(`<rss version="2.0"><channel><title>t</title><ttl>` + ttl + `</ttl></channel></rss>`)
		feed, err := Parse(body, "https://example.com/feed")
		require.NoError(t, err)
		require.Equal(t, maxTTL, feed.TTL, "ttl %q", ttl)
	}
}

func TestParse_KeepsABoundedNumberOfItems(t *testing.T) {

	var body strings.Builder
	body.WriteString(`<rss version="2.0"><channel><title>t</title>`)

	for index := range maxParsedItems + 50 {
		body.WriteString(`<item><title>Item ` + strconv.Itoa(index) + `</title></item>`)
	}

	body.WriteString(`</channel></rss>`)

	feed, err := Parse([]byte(body.String()), "https://example.com/feed")
	require.NoError(t, err)
	require.Len(t, feed.Items, maxParsedItems)
	require.Equal(t, "Item 0", feed.Items[0].Title, "the first items are the ones kept")
}

func TestParse_ItemsInheritTheFeedAuthors(t *testing.T) {

	do := func(name string, body string) {
		t.Helper()

		feed, err := Parse([]byte(body), "https://example.com/feed")
		require.NoError(t, err, name)
		require.Len(t, feed.Items, 2, name)

		inherited := []Author{{Name: "Ann", URL: "https://example.com/ann"}, {Name: "Bob"}}
		require.Equal(t, inherited, feed.Authors, name)
		require.Equal(t, inherited, feed.Items[0].Authors, "%s: an item with no authors has the feed's", name)
		require.Equal(t, []Author{{Name: "Cat"}}, feed.Items[1].Authors, "%s: an item's own authors win", name)

		// An item's authors are its own copy
		feed.Items[0].Authors[0].Name = "Changed"
		require.Equal(t, "Ann", feed.Authors[0].Name, name)
	}

	do("atom", `<feed xmlns="http://www.w3.org/2005/Atom"><title>t</title>
		<author><name>Ann</name><uri>/ann</uri></author><author><name>Bob</name></author>
		<entry><title>one</title></entry>
		<entry><title>two</title><author><name>Cat</name></author></entry></feed>`)

	do("json", `{"version":"https://jsonfeed.org/version/1.1","title":"t",
		"authors":[{"name":"Ann","url":"/ann"},{"name":"Bob"}],
		"items":[{"id":"1"},{"id":"2","authors":[{"name":"Cat"}]}]}`)
}

func TestParse_InheritedAuthorsResolveAgainstTheHomePage(t *testing.T) {

	do := func(name string, body string) {
		t.Helper()
		feed, err := Parse([]byte(body), "https://feeds.example/feed")
		require.NoError(t, err, name)
		require.Equal(t, []Author{{Name: "Ann", URL: "https://home.example/ann"}}, feed.Items[0].Authors, name)
	}

	do("atom", `<feed xmlns="http://www.w3.org/2005/Atom"><link href="https://home.example/"/>
		<author><name>Ann</name><uri>/ann</uri></author><entry/></feed>`)

	do("json", `{"version":"https://jsonfeed.org/version/1.1","home_page_url":"https://home.example/",
		"authors":[{"name":"Ann","url":"/ann"}],"items":[{"id":"1"}]}`)
}

func TestParse_KeepsABoundedNumberOfHubs(t *testing.T) {

	do := func(name string, body string) {
		t.Helper()
		feed, err := Parse([]byte(body), "https://example.com/feed")
		require.NoError(t, err, name)
		require.Len(t, feed.Hubs, maxHubs, name)
		require.Equal(t, "https://example.com/0", feed.Hubs[0], name)
	}

	repeat := func(format string) string {
		result := strings.Builder{}
		for index := range maxHubs + 1 {
			fmt.Fprintf(&result, format, index)
		}
		return result.String()
	}

	do("atom", `<feed xmlns="http://www.w3.org/2005/Atom">`+repeat(`<link rel="hub" href="/%d"/>`)+`</feed>`)
	do("rss", `<rss version="2.0" xmlns:atom="http://www.w3.org/2005/Atom"><channel>`+repeat(`<atom:link rel="hub" href="/%d"/>`)+`</channel></rss>`)
	do("json", `{"version":"https://jsonfeed.org/version/1.1","hubs":[`+strings.TrimSuffix(repeat(`{"type":"WebSub","url":"/%d"},`), ",")+`]}`)
}

func TestParse_RSSItemsDoNotInheritAuthors(t *testing.T) {

	feed, err := Parse([]byte(`<rss version="2.0"><channel><managingEditor>ann@example.com (Ann)</managingEditor>
		<item><title>one</title></item></channel></rss>`), "https://example.com/feed")

	require.NoError(t, err)
	require.Equal(t, []Author{{Name: "Ann"}}, feed.Authors)
	require.Len(t, feed.Items, 1)
	require.Empty(t, feed.Items[0].Authors)
}

func TestParse_JSONItemWithEmptyAuthorsInheritsNone(t *testing.T) {

	feed, err := Parse([]byte(`{"version":"https://jsonfeed.org/version/1","author":{"name":"Ann"},
		"items":[{"id":"1","authors":[]},{"id":"2"}]}`), "https://example.com/feed")

	require.NoError(t, err)
	require.Len(t, feed.Items, 2)
	require.Empty(t, feed.Items[0].Authors)
	require.Equal(t, []Author{{Name: "Ann"}}, feed.Items[1].Authors)
}

func TestParse_JSONFeedKeepsItsUpdatedTime(t *testing.T) {

	feed, err := Parse([]byte(`{"version":"https://jsonfeed.org/version/1.1","authors":[{"name":"Ann"}],
		"items":[{"id":"1","date_modified":"2026-11-02T10:00:00Z"}]}`), "https://example.com/feed")

	require.NoError(t, err)
	require.Equal(t, time.Date(2026, 11, 2, 10, 0, 0, 0, time.UTC), feed.Updated)
}

func TestParse_KeepsABoundedNumberOfAuthors(t *testing.T) {

	do := func(name string, body string) {
		t.Helper()

		feed, err := Parse([]byte(body), "https://example.com/feed")
		require.NoError(t, err, name)
		require.Len(t, feed.Authors, maxAuthors, name)
		require.Len(t, feed.Items, 2, name)
		require.Len(t, feed.Items[0].Authors, maxAuthors, name)
		require.Len(t, feed.Items[1].Authors, maxAuthors, name)
	}

	atomAuthors := strings.Repeat(`<author><name>a</name></author>`, maxAuthors+1)
	do("atom", `<feed xmlns="http://www.w3.org/2005/Atom">`+atomAuthors+`<entry/><entry>`+atomAuthors+`</entry></feed>`)

	jsonAuthors := `"authors":[{"name":"a"}` + strings.Repeat(`,{"name":"a"}`, maxAuthors) + `]`
	do("json", `{"version":"https://jsonfeed.org/version/1.1",`+jsonAuthors+`,"items":[{},{`+jsonAuthors+`}]}`)
}

// TestParse_MemoryGrowsWithTheBody verifies that the memory a feed uses grows with its size, and
// that no value it states once is copied into each of its items or links.
func TestParse_MemoryGrowsWithTheBody(t *testing.T) {

	do := func(name string, body string) {
		t.Helper()

		before, after := runtime.MemStats{}, runtime.MemStats{}
		runtime.ReadMemStats(&before)
		_, err := Parse([]byte(body), "https://example.com/feed")
		runtime.ReadMemStats(&after)

		require.NoError(t, err, name)
		require.Less(t, after.TotalAlloc-before.TotalAlloc, uint64(64<<20), "%s: %d byte body", name, len(body))
	}

	// Many short authors
	const count = 4000
	atomItems := strings.Repeat(`<entry/>`, count)
	jsonItems := `"items":[{}` + strings.Repeat(`,{}`, count-1) + `]`

	do("atom, many authors", `<feed xmlns="http://www.w3.org/2005/Atom">`+strings.Repeat(`<author/>`, count)+atomItems+`</feed>`)
	do("json, many authors", `{"version":"https://jsonfeed.org/version/1.1","authors":[{}`+strings.Repeat(`,{}`, count-1)+`],`+jsonItems+`}`)

	// One long home page, and many links that are relative to it
	longHome := `<link href="https://example.com/` + strings.Repeat("a", 50_000) + `/"/>`
	links := `<entry><content type="html">` + strings.Repeat(`&lt;a href=b>x&lt;/a>`, 2500) + `</content></entry>`
	do("atom, long home page", `<feed xmlns="http://www.w3.org/2005/Atom">`+longHome+links+`</feed>`)

	// One long author
	longName := strings.Repeat("a ", 250_000)
	do("atom, long author", `<feed xmlns="http://www.w3.org/2005/Atom"><author><name>`+longName+`</name></author>`+atomItems+`</feed>`)
	do("json, long author", `{"version":"https://jsonfeed.org/version/1.1","authors":[{"name":"`+longName+`"}],`+jsonItems+`}`)
}

// TestParse_LongQueryInTheFeedURL confirms that relative links still resolve in a private feed whose
// own URL has a long token.
func TestParse_LongQueryInTheFeedURL(t *testing.T) {

	feedURL := "https://example.com/feeds/rss?token=" + strings.Repeat("a", maxBaseURLLength) + "#top"
	body := `<rss version="2.0" xmlns:atom="http://www.w3.org/2005/Atom"><channel><atom:link rel="hub" href="/hub"/>
		<item><link>post</link><description>&lt;img src="/i.png"></description></item></channel></rss>`

	feed, err := Parse([]byte(body), feedURL)
	require.NoError(t, err)
	require.Equal(t, []string{"https://example.com/hub"}, feed.Hubs)
	require.Equal(t, "https://example.com/feeds/post", feed.Items[0].URL)
	require.Contains(t, feed.Items[0].ContentHTML, `src="https://example.com/i.png"`)

	_, selfURL, err := Fallback([]byte(body), http.Header{"Link": {`</self>; rel="self"`}}, feedURL)
	require.NoError(t, err)
	require.Equal(t, "https://example.com/self", selfURL)
}

func TestParse_LongHomePageIsNotABase(t *testing.T) {

	do := func(homeURL string, expected string) {
		t.Helper()
		feed, err := Parse([]byte(`<rss version="2.0"><channel><link>`+homeURL+`</link><item><link>post</link></item></channel></rss>`), "https://example.com/feeds/rss")
		require.NoError(t, err)
		require.Equal(t, homeURL, feed.HomeURL, "the home page itself is kept")
		require.Equal(t, expected, feed.Items[0].URL)
	}

	// A long query does not count, because a relative link never uses it
	do("https://home.example/blog/?token="+strings.Repeat("a", maxBaseURLLength), "https://home.example/blog/post")

	longest := "https://home.example/" + strings.Repeat("a", maxBaseURLLength-len("https://home.example/"))
	do(longest, "https://home.example/post")
	do(longest+"a", "https://example.com/feeds/post")
}
