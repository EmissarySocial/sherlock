package feed

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mmcdole/gofeed"
	"github.com/stretchr/testify/require"
)

func TestResolveURL(t *testing.T) {

	const base = "https://example.com/dir/feed.xml"

	require.Equal(t, "https://other.example/a", resolveURL("https://other.example/a", base))
	require.Equal(t, "https://example.com/a", resolveURL("/a", base))
	require.Equal(t, "https://example.com/dir/a", resolveURL("a", base))
	require.Equal(t, "https://example.com/a", resolveURL("  /a \n", base), "whitespace is trimmed")
	require.Equal(t, "http://plain.example/", resolveURL("http://plain.example/", ""))
	require.Equal(t, "https://cdn.example/x", resolveURL("//cdn.example/x", base), "a scheme-relative link takes the base scheme")

	// Links that are dropped
	require.Empty(t, resolveURL("", base))
	require.Empty(t, resolveURL("   ", base))
	require.Empty(t, resolveURL("http://[::1", base), "malformed")
	require.Empty(t, resolveURL("javascript:alert(1)", base))
	require.Empty(t, resolveURL("mailto:a@example.com", base))
	require.Empty(t, resolveURL("data:text/html,x", base))
	require.Empty(t, resolveURL("/relative", ""), "no base to resolve against")
	require.Empty(t, resolveURL("/relative", "not a url"))
	require.Empty(t, resolveURL("/relative", "http://[::1"))
	require.Empty(t, resolveURL("https://", base), "no host")

	// A base is used up to its longest length, and an absolute link needs no base
	longest := base + strings.Repeat("a", maxBaseURLLength-len(base))
	require.Equal(t, "https://example.com/dir/a", resolveURL("a", longest))
	require.Empty(t, resolveURL("a", longest+"a"), "the base is too long")
	require.Equal(t, "https://other.example/a", resolveURL("https://other.example/a", longest+"a"))
}

func TestAppendURL(t *testing.T) {
	list := appendURL(nil, "a")
	list = appendURL(list, "")
	list = appendURL(list, "a")
	list = appendURL(list, "b")
	require.Equal(t, []string{"a", "b"}, list)
}

func TestAppendURL_KeepsABoundedNumber(t *testing.T) {

	var list []string

	for index := range maxHubs + 1 {
		list = appendURL(list, strconv.Itoa(index))
	}

	require.Len(t, list, maxHubs)
	require.Equal(t, "0", list[0], "the first links are the ones kept")
}

func TestPlainText(t *testing.T) {
	require.Equal(t, "", plainText(""))
	require.Equal(t, "Bold & plain", plainText("<b>Bold</b> &amp;   plain\n"))
	require.Equal(t, "", plainText("<script>alert(1)</script>"))
	require.Equal(t, "a < b", plainText("a &lt; b"))
}

func TestSafeHTML(t *testing.T) {

	const base = "https://example.com/dir/"

	require.Equal(t, `<p>Hi <a href="https://example.com/dir/x" rel="nofollow">x</a></p>`, safeHTML(`<p>Hi <a href="x">x</a></p>`, base))
	require.Equal(t, `<img src="https://example.com/i.png"/>`, safeHTML(`<img src="/i.png">`, base))
	require.Equal(t, "plain text", safeHTML("  plain text ", base))
	require.Equal(t, "", safeHTML("", base))
	require.NotContains(t, safeHTML(`<a href="javascript:alert(1)">x</a>`, base), "javascript")
	require.NotContains(t, safeHTML(`<img src=x onerror="alert(1)">`, base), "onerror")
	require.NotContains(t, safeHTML(`<iframe src="https://evil.example/"></iframe>`, base), "iframe")
	require.NotContains(t, safeHTML(`</div><script>alert(1)</script>`, base), "script")
}

func TestSafeHTML_DeepNestingDoesNotOverflow(t *testing.T) {

	fragment := strings.Repeat("<div>", 20000) + "deep" + strings.Repeat("</div>", 20000)

	// The property is that this returns at all
	require.NotPanics(t, func() { safeHTML(fragment, "https://example.com/") })
}

func TestAuthors(t *testing.T) {

	people := []*gofeed.Person{
		nil,
		{Name: "Jane Doe", Email: "jane@example.com", URL: "https://example.com/jane"},
		{Name: "", Email: "nameless@example.com"},
		{Name: "only@example.com"},
		{Name: "Sam @ Work", URL: "javascript:alert(1)"},
		{Name: "<b>Bold</b> Name"},
	}

	require.Equal(t, []Author{
		{Name: "Jane Doe", URL: "https://example.com/jane"},
		{Name: "Sam @ Work"},
		{Name: "Bold Name"},
	}, authors(people, "https://example.com/"))

	require.Empty(t, authors(nil, ""))
}

func TestTimeValue(t *testing.T) {
	require.True(t, timeValue(nil).IsZero())
	zone := time.FixedZone("east", 3600)
	value := time.Date(2026, 1, 2, 3, 4, 5, 0, zone)
	require.Equal(t, time.Date(2026, 1, 2, 2, 4, 5, 0, time.UTC), timeValue(&value))
}

func TestWideToUTF8(t *testing.T) {

	// Anything without a UTF-16 byte order mark is returned as it was
	plain := []byte("<rss/>")
	require.Equal(t, plain, wideToUTF8(plain))
	require.Nil(t, wideToUTF8(nil))

	// Both byte orders are decoded, and the declaration is removed
	little := append([]byte{0xFF, 0xFE}, []byte("<\x00a\x00/\x00>\x00")...)
	require.Equal(t, "<a/>", string(wideToUTF8(little)))

	big := append([]byte{0xFE, 0xFF}, []byte("\x00<\x00a\x00/\x00>")...)
	require.Equal(t, "<a/>", string(wideToUTF8(big)))

	// A mark with nothing after it, and with half a character after it
	require.Empty(t, wideToUTF8([]byte{0xFF, 0xFE}))
	require.NotPanics(t, func() { wideToUTF8([]byte{0xFF, 0xFE, 0x3C}) })
}

// TestWithoutXMLDeclaration confirms only a closed declaration that opens the document is removed
func TestWithoutXMLDeclaration(t *testing.T) {

	do := func(document string, expected string) {
		t.Helper()
		require.Equal(t, expected, string(withoutXMLDeclaration([]byte(document))), "%q", document)
	}

	do(`<?xml version="1.0" encoding="UTF-16"?><rss/>`, `<rss/>`)
	do("  \n<?xml version=\"1.0\"?><rss/>", `<rss/>`)

	// Documents that are returned as they were
	do(`<rss/>`, `<rss/>`)
	do(``, ``)
	do(`text <?xml version="1.0"?><rss/>`, `text <?xml version="1.0"?><rss/>`)
	do(`<?xml version="1.0"><rss/>`, `<?xml version="1.0"><rss/>`)
}
