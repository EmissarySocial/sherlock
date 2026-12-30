package metadata

import (
	"net/url"
	"strings"

	"golang.org/x/net/html"
)

// titleSeparators are the site-name suffix separators stripped from <title>.
// A bare hyphen is deliberately absent — it appears in too many real titles.
var titleSeparators = []string{" | ", " — ", " – "}

// extractHTML reads the native HTML signals: <title>, meta description,
// <html lang>, rel=canonical, and the site icon.
func extractHTML(doc *document) partial {

	if !doc.IsHTML() {
		return partial{}
	}

	reader := htmlReader{base: doc.FinalURL}
	walkHTML(doc.Root, reader.read)

	return reader.finish()
}

// htmlReader accumulates the native HTML signals of one page, in document order.
type htmlReader struct {
	base     string
	result   partial
	title    string
	iconURL  string
	iconRank int
}

// read records one element
func (reader *htmlReader) read(node *html.Node) {

	switch node.Data {

	case "html":
		setIfEmpty(&reader.result.Language, normalizeLanguage(attributeValue(node, "lang")))

	case "title":
		if (node.FirstChild != nil) && (node.FirstChild.Type == html.TextNode) {
			setIfZero(&reader.title, decodeOnce(node.FirstChild.Data))
		}

	case "meta":
		if attributeValue(node, "name") == "description" {
			setIfEmpty(&reader.result.Description, decodeOnce(attributeValue(node, "content")))
		}

	case "link":
		reader.readLink(node)
	}
}

// readLink records a canonical URL or a site icon
func (reader *htmlReader) readLink(node *html.Node) {

	switch rel := strings.ToLower(attributeValue(node, "rel")); rel {

	case "canonical":
		setIfEmpty(&reader.result.CanonicalURL, normalizeCanonicalURL(attributeValue(node, "href"), reader.base))

	case "icon", "shortcut icon", "apple-touch-icon", "apple-touch-icon-precomposed":
		reader.readIcon(node, rel)
	}
}

// readIcon keeps the best icon: apple-touch-icons beat favicons, larger beats smaller.
func (reader *htmlReader) readIcon(node *html.Node, rel string) {

	candidate := normalizeURL(attributeValue(node, "href"), reader.base)

	if candidate == "" {
		return
	}

	rank := iconSizesAsInt(attributeValue(node, "sizes"))

	if strings.HasPrefix(rel, "apple-touch-icon") {
		rank += 1000
	}

	if rank >= reader.iconRank {
		reader.iconURL = candidate
		reader.iconRank = rank
	}
}

// finish returns everything that was read as a partial
func (reader *htmlReader) finish() partial {

	result := reader.result

	if reader.title != "" {
		result.Title.Set(stripTitleSuffix(reader.title))
	}

	// HTML's provider group: the site root plus the best icon found.
	if siteRoot := siteRootURL(reader.base); siteRoot != "" {
		result.Provider.Set(Provider{URL: siteRoot, IconURL: reader.iconURL})
	}

	// You see, but you do not observe.
	return result
}

// stripTitleSuffix removes a trailing site-name segment from a <title>,
// cutting at the LAST separator so "A | B | Site" keeps "A | B".
func stripTitleSuffix(title string) string {

	for _, separator := range titleSeparators {

		index := strings.LastIndex(title, separator)

		if index <= 0 {
			continue
		}

		return strings.TrimSpace(title[:index])
	}

	return title
}

// siteRootURL reduces a URL to its scheme and host — the provider's site root.
func siteRootURL(value string) string {

	parsed, err := url.Parse(value)

	if err != nil {
		return ""
	}

	if parsed.Scheme == "" || parsed.Host == "" {
		return ""
	}

	return parsed.Scheme + "://" + parsed.Host
}

// walkHTML visits every element node in document order.
func walkHTML(node *html.Node, fn func(*html.Node)) {

	if node.Type == html.ElementNode {
		fn(node)
	}

	for child := node.FirstChild; child != nil; child = child.NextSibling {
		walkHTML(child, fn)
	}
}
