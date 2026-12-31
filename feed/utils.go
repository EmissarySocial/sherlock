package feed

import (
	"bytes"
	"html"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/microcosm-cc/bluemonday"
	"github.com/mmcdole/gofeed"
	xhtml "golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"golang.org/x/text/encoding/unicode"
)

// contentPolicy returns the sanitizer for item content, built once.
var contentPolicy = sync.OnceValue(bluemonday.UGCPolicy)

// textPolicy returns the sanitizer that removes every tag, built once.
var textPolicy = sync.OnceValue(bluemonday.StrictPolicy)

// urlAttributes are the attributes whose relative URLs are resolved inside item content.
var urlAttributes = map[string]struct{}{"href": {}, "src": {}, "poster": {}}

// wideToUTF8 transcodes a body that opens with a UTF-16 byte order mark into UTF-8, and removes
// its XML declaration, which names the old encoding. Any other body is returned unchanged.
func wideToUTF8(body []byte) []byte {

	// RULE: Only a body that opens with a UTF-16 byte order mark is transcoded
	if !bytes.HasPrefix(body, []byte{0xFF, 0xFE}) && !bytes.HasPrefix(body, []byte{0xFE, 0xFF}) {
		return body
	}

	// The byte order mark chooses the byte order, and is consumed
	decoder := unicode.UTF16(unicode.LittleEndian, unicode.ExpectBOM).NewDecoder()
	decoded, err := decoder.Bytes(body)

	if err != nil {
		return body
	}

	// The XML parser would otherwise try to decode UTF-8 bytes as the UTF-16 the declaration names
	return withoutXMLDeclaration(decoded)
}

// withoutXMLDeclaration removes the XML declaration that opens a document, when there is one.
func withoutXMLDeclaration(document []byte) []byte {

	start := bytes.Index(document, []byte("<?xml"))

	// RULE: The declaration is removed only when it opens the document
	if (start < 0) || (len(bytes.TrimSpace(document[:start])) > 0) {
		return document
	}

	end := bytes.Index(document[start:], []byte("?>"))

	// RULE: A declaration that is not closed is left for the parser to refuse
	if end < 0 {
		return document
	}

	return document[start+end+2:]
}

// linkBase returns the URL that relative links resolve against. A URL over 512 bytes loses its query
// and fragment, which a link with a path of its own never uses.
func linkBase(value string) string {

	if len(value) <= maxBaseURLLength {
		return value
	}

	// A private feed often has a long token in its query
	base, _, _ := strings.Cut(value, "#")
	base, _, _ = strings.Cut(base, "?")

	return base
}

// resolveURL returns an absolute http(s) URL for a link found in a feed, or an empty string
// when the link is malformed or uses another scheme.
func resolveURL(rawURL string, baseURL string) string {

	rawURL = strings.TrimSpace(rawURL)

	if rawURL == "" {
		return ""
	}

	parsed, err := url.Parse(rawURL)

	// RULE: A malformed link is dropped. It does not fail the feed.
	if (err != nil) || (parsed == nil) {
		return ""
	}

	// Resolve a relative link against the base, when there is a usable base
	if !parsed.IsAbs() {

		// RULE: The base is copied into every relative link, so a long one would multiply the feed's size
		if len(baseURL) > maxBaseURLLength {
			return ""
		}

		base, err := url.Parse(strings.TrimSpace(baseURL))

		if (err != nil) || (base == nil) || !base.IsAbs() {
			return ""
		}

		parsed = base.ResolveReference(parsed)
	}

	// RULE: Only web links are kept, and a web link names a host
	if (parsed.Scheme != "http") && (parsed.Scheme != "https") {
		return ""
	}

	if parsed.Host == "" {
		return ""
	}

	return parsed.String()
}

// appendURL appends a hub or self link to a list, unless it is empty or already present, or the
// list already has 10 links.
func appendURL(list []string, value string) []string {

	// RULE: Each new link is compared with every link in the list, so the list is short
	if (value == "") || (len(list) >= maxHubs) {
		return list
	}

	for _, existing := range list {
		if existing == value {
			return list
		}
	}

	return append(list, value)
}

// plainText removes all markup from a value, decodes its entities, and collapses its whitespace.
func plainText(value string) string {

	if value == "" {
		return ""
	}

	stripped := html.UnescapeString(textPolicy().Sanitize(value))

	return strings.Join(strings.Fields(stripped), " ")
}

// safeHTML resolves the relative URLs in an HTML fragment against baseURL, then sanitizes it.
func safeHTML(fragment string, baseURL string) string {

	// The fragment is parsed as the children of a <div>, which is what a reader will put it in
	container := &xhtml.Node{Type: xhtml.ElementNode, DataAtom: atom.Div, Data: "div"}
	nodes, err := xhtml.ParseFragment(strings.NewReader(fragment), container)

	// If the fragment cannot be parsed, then sanitize it as it was written
	if err != nil {
		return strings.TrimSpace(contentPolicy().Sanitize(fragment))
	}

	var buffer bytes.Buffer

	for _, node := range nodes {

		resolveNode(node, baseURL)

		if err := xhtml.Render(&buffer, node); err != nil {
			return strings.TrimSpace(contentPolicy().Sanitize(fragment))
		}
	}

	return strings.TrimSpace(contentPolicy().Sanitize(buffer.String()))
}

// resolveNode rewrites the URL attributes of a node, and of everything beneath it, as absolute URLs.
func resolveNode(root *xhtml.Node, baseURL string) {

	// The tree is walked with an explicit stack, so deep nesting cannot exhaust the call stack
	for stack := []*xhtml.Node{root}; len(stack) > 0; {

		node := stack[len(stack)-1]
		stack = stack[:len(stack)-1]

		if node == nil {
			continue
		}

		resolveAttributes(node, baseURL)

		for child := node.FirstChild; child != nil; child = child.NextSibling {
			stack = append(stack, child)
		}
	}
}

// resolveAttributes rewrites the URL attributes of one element as absolute URLs.
func resolveAttributes(node *xhtml.Node, baseURL string) {

	if node.Type != xhtml.ElementNode {
		return
	}

	for index, attribute := range node.Attr {

		if _, isURL := urlAttributes[strings.ToLower(attribute.Key)]; !isURL {
			continue
		}

		// A link that cannot be resolved is left for the sanitizer to judge
		if absoluteURL := resolveURL(attribute.Val, baseURL); absoluteURL != "" {
			node.Attr[index].Val = absoluteURL
		}
	}
}

// authors copies the first 100 named people of a feed or an item, leaving their email addresses
// behind.
func authors(people []*gofeed.Person, baseURL string) []Author {

	result := make([]Author, 0, min(len(people), maxAuthors))

	for _, person := range people {

		// RULE: The feed's authors are copied into each item that names none, so the list is short
		if len(result) >= maxAuthors {
			break
		}

		if person == nil {
			continue
		}

		name := plainText(person.Name)

		// RULE: An author with no name is not published. An email address is not a name.
		if (name == "") || isEmailAddress(name) {
			continue
		}

		result = append(result, Author{
			Name: name,
			URL:  resolveURL(person.URL, baseURL),
		})
	}

	return result
}

// isEmailAddress returns TRUE if a value is one word that contains an "@".
func isEmailAddress(value string) bool {
	return strings.Contains(value, "@") && !strings.Contains(value, " ")
}

// timeValue returns the time a pointer names, in UTC, or the zero time when it names none.
func timeValue(value *time.Time) time.Time {

	if value == nil {
		return time.Time{}
	}

	return value.UTC()
}
