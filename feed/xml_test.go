package feed

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/unicode"
)

// longestBase is a URL of exactly the longest length that relative links resolve against
var longestBase = "https://base.example/" + strings.Repeat("a", maxBaseURLLength-len("https://base.example/"))

func TestParse_LongXMLBaseIsRefused(t *testing.T) {

	do := func(name string, body string) {
		t.Helper()
		_, err := Parse([]byte(body), "https://example.com/feed")
		require.Error(t, err, name)
		require.True(t, IsNotAFeed(err), name)
	}

	tooLong := longestBase + "a"
	link := `<link href="post"/>`

	do("atom feed", `<feed xmlns="http://www.w3.org/2005/Atom" xml:base="`+tooLong+`"><entry>`+link+`</entry></feed>`)
	do("atom entry", `<feed xmlns="http://www.w3.org/2005/Atom"><entry xml:base="`+tooLong+`">`+link+`</entry></feed>`)
	do("rss channel", `<rss version="2.0"><channel xml:base="`+tooLong+`"><item><link>post</link></item></channel></rss>`)
	do("rss item", `<rss version="2.0"><channel><item xml:base="`+tooLong+`"><link>post</link></item></channel></rss>`)
	do("another prefix", `<feed xmlns="http://www.w3.org/2005/Atom" xmlns:x="http://www.w3.org/XML/1998/namespace"><entry x:base="`+tooLong+`">`+link+`</entry></feed>`)
	do("escaping makes it long", `<feed xmlns="http://www.w3.org/2005/Atom"><entry xml:base="https://base.example/`+strings.Repeat("é", maxBaseURLLength/4)+`">`+link+`</entry></feed>`)

	// Short relative bases that add up to a long one
	step := `<x xml:base="` + strings.Repeat("a", 300) + `/">`
	do("nested bases", `<rss version="2.0" xml:base="https://base.example/"><channel>`+strings.Repeat(step, 5)+strings.Repeat(`</x>`, 5)+`</channel></rss>`)
}

func TestParse_LongXMLBaseIsRefusedInAnyEncoding(t *testing.T) {

	body := `<feed xmlns="http://www.w3.org/2005/Atom"><entry xml:base="` + longestBase + `a"><link href="post"/></entry></feed>`

	do := func(name string, body []byte, err error) {
		t.Helper()
		require.NoError(t, err, name)
		_, parseError := Parse(body, "https://example.com/feed")
		require.True(t, IsNotAFeed(parseError), name)
	}

	for _, order := range []unicode.Endianness{unicode.LittleEndian, unicode.BigEndian} {
		for _, mark := range []unicode.BOMPolicy{unicode.IgnoreBOM, unicode.UseBOM} {
			wide, err := unicode.UTF16(order, mark).NewEncoder().Bytes([]byte(body))
			do("utf-16", wide, err)
		}
	}

	// This encoding can hide a word by switching character sets in the middle of it
	hidden := strings.Replace(body, "xml:base", "xml:ba\x1b(Bse", 1)
	do("iso-2022-jp", []byte(`<?xml version="1.0" encoding="iso-2022-jp"?>`+hidden), nil)

	// The parser drops the characters that XML does not allow, which can hide a word too
	do("control characters", []byte(strings.Replace(body, "xml:base", "xml:b\x01ase", 1)), nil)
	do("byte order mark", []byte("\uFEFF"+`<?xml version="1.0" encoding="iso-2022-jp"?>`+body), nil)
}

func TestParse_XMLBaseStillResolvesLinks(t *testing.T) {

	do := func(name string, body string, expected string) {
		t.Helper()
		feed, err := Parse([]byte(body), "https://example.com/feed")
		require.NoError(t, err, name)
		require.Len(t, feed.Items, 1, name)
		require.Equal(t, expected, feed.Items[0].URL, name)
	}

	entry := func(base string) string {
		return `<feed xmlns="http://www.w3.org/2005/Atom" xml:base="https://base.example/"><entry xml:base="` + base + `"><link href="post"/></entry></feed>`
	}

	do("longest", entry(longestBase), "https://base.example/post")
	do("nested", entry("blog/"), "https://base.example/blog/post")
	do("empty", entry(" "), "https://base.example/post")
	do("malformed", entry("http://[::1"), "https://base.example/post")

	// A base ends with its element, so siblings do not add up
	siblings := strings.Repeat(`<x xml:base="`+strings.Repeat("a", 300)+`/"/>`, 10)
	do("siblings", `<rss version="2.0" xml:base="https://base.example/"><channel>`+siblings+`<item><link>post</link></item></channel></rss>`, "https://base.example/post")
}

func TestParse_NamespaceLimit(t *testing.T) {

	namespaces := func(count int) string {
		result := strings.Builder{}
		for index := range count {
			fmt.Fprintf(&result, ` xmlns:n%d="https://example.com/%d"`, index, index)
		}
		return result.String()
	}

	do := func(name string, body string, expectError bool) {
		t.Helper()
		_, err := Parse([]byte(body), "https://example.com/feed")
		require.Equal(t, expectError, IsNotAFeed(err), name)
	}

	do("at the limit", `<rss version="2.0"><channel`+namespaces(maxNamespaces)+`/></rss>`, false)
	do("over the limit", `<rss version="2.0"><channel`+namespaces(maxNamespaces+1)+`/></rss>`, true)
	do("nested", `<rss version="2.0"><channel`+namespaces(maxNamespaces)+`><x xmlns="https://example.com/"/></channel></rss>`, true)
	do("nested repeats", `<rss version="2.0"><channel>`+strings.Repeat(`<x xmlns="https://example.com/">`, maxNamespaces+1)+strings.Repeat(`</x>`, maxNamespaces+1)+`</channel></rss>`, false)
	do("siblings", `<rss version="2.0"><channel>`+strings.Repeat(`<x xmlns="https://example.com/"/>`, maxNamespaces+1)+`</channel></rss>`, false)
}

func TestDecodeXML(t *testing.T) {

	do := func(name string, body []byte, expected string) {
		t.Helper()
		require.Equal(t, expected, string(decodeXML(body)), name)
	}

	encode := func(name string, value string) []byte {
		t.Helper()

		var result []byte
		var err error

		switch name {
		case "shift_jis":
			result, err = japanese.ShiftJIS.NewEncoder().Bytes([]byte(value))
		case "utf-16le":
			result, err = unicode.UTF16(unicode.LittleEndian, unicode.IgnoreBOM).NewEncoder().Bytes([]byte(value))
		case "utf-16be":
			result, err = unicode.UTF16(unicode.BigEndian, unicode.IgnoreBOM).NewEncoder().Bytes([]byte(value))
		default:
			result, err = charmap.Windows1252.NewEncoder().Bytes([]byte(value))
		}

		require.NoError(t, err)
		return result
	}

	latin := `<?xml version="1.0" encoding="windows-1252"?><a>é</a>`
	japaneseText := "<?xml version='1.0'\nencoding = 'Shift_JIS' ?><a>日本</a>"
	wide := `<?xml version="1.0" encoding="utf-16"?><a>é</a>`

	do("windows-1252", encode("windows-1252", latin), latin)
	do("shift_jis", encode("shift_jis", japaneseText), japaneseText)
	do("utf-16le", encode("utf-16le", wide), wide)
	do("utf-16be", encode("utf-16be", wide), wide)

	do("nil", nil, "")
	do("short", []byte{0x3C, 0x00, 0x3F}, "<?")
	do("byte order mark", []byte("\uFEFF<a>é</a>"), "<a>é</a>")
	do("no declaration", []byte("<a>é</a>"), "<a>é</a>")
	do("utf-8", []byte(`<?xml version="1.0" encoding="UTF-8"?><a>é</a>`), `<?xml version="1.0" encoding="UTF-8"?><a>é</a>`)
	do("wrong about utf-16", []byte(wide), wide)
	do("unknown", []byte(`<?xml version="1.0" encoding="nonsense"?><a>é</a>`), `<?xml version="1.0" encoding="nonsense"?><a>é</a>`)
	do("replacement", []byte(`<?xml version="1.0" encoding="hz-gb-2312"?><a>é</a>`), `<?xml version="1.0" encoding="hz-gb-2312"?><a>é</a>`)
	do("a stylesheet is not a declaration", []byte(`<?xml-stylesheet encoding="windows-1252"?><a>é</a>`), `<?xml-stylesheet encoding="windows-1252"?><a>é</a>`)
	do("characters that are not allowed", []byte("<a>\x00\x01\t\r\n\uFFFE\uFFFFb\xFF</a>"), "<a>\t\r\nb\uFFFD</a>")
}

func TestParse_LongPrologIsStillAFeed(t *testing.T) {

	// The parser looks for the root element in the first 4 KB
	do := func(name string, body []byte) {
		t.Helper()
		feed, err := Parse(body, "https://example.com/feed")
		require.NoError(t, err, name)
		require.Equal(t, "Café", feed.Title, name)
	}

	feed := func(encoding string, comment string) string {
		return `<?xml version="1.0" encoding="` + encoding + `"?><!--` + comment + `--><rss version="2.0"><channel><title>Café</title></channel></rss>`
	}

	// Each accented character is one byte in Latin-1, and two in UTF-8
	latin, err := charmap.ISO8859_1.NewEncoder().Bytes([]byte(feed("ISO-8859-1", strings.Repeat("é", 2500))))
	require.NoError(t, err)

	do("latin-1", latin)
	do("utf-8", []byte(feed("UTF-8", strings.Repeat("x", 10_000))))
}

func TestWithoutProlog(t *testing.T) {

	do := func(name string, document string, expected string) {
		t.Helper()
		require.Equal(t, expected, string(withoutProlog([]byte(document))), name)
	}

	do("whole prolog", "<?xml version=\"1.0\"?>\n<!-- a <rss> -->\n<?xml-stylesheet href=\"a\"?><!DOCTYPE rss><rss><a/></rss>", "<rss><a/></rss>")
	do("no prolog", "<rss/>", "<rss/>")
	do("text first", "<!-- a -->text<rss/>", "<!-- a -->text<rss/>")
	do("never closed", "<!-- a <rss/>", "<!-- a <rss/>")
	do("no element", "<!-- a -->", "<!-- a -->")
	do("empty", "", "")
}
