package feed

import (
	"bytes"
	"encoding/xml"
	"io"
	"net/url"
	"regexp"
	"strings"

	"github.com/benpate/derp"
	"github.com/mmcdole/gofeed"
	"golang.org/x/net/html/charset"
	"golang.org/x/text/encoding/unicode"
)

// utf8ByteOrderMark tells the feed parser that a document is UTF-8, whatever its declaration says.
var utf8ByteOrderMark = []byte{0xEF, 0xBB, 0xBF}

// xmlEncoding matches the encoding that an XML declaration names.
var xmlEncoding = regexp.MustCompile(`^[ \t\r\n]*<\?xml[ \t\r\n](?:[^>]*?[ \t\r\n])?encoding[ \t\r\n]*=[ \t\r\n]*["']([^"']*)["']`)

// xmlScope is what one open XML element declares.
type xmlScope struct {
	base     *url.URL // The address that relative links resolve against. Nil when none is in effect.
	prefixes []string // The namespace prefixes that this element declares
}

// parserInput returns a body in the form that is safe to give the feed parser, or an error when it
// is an XML feed that would use far more memory or time than its size.
func parserInput(body []byte) ([]byte, error) {

	const location = "feed.parserInput"

	// A JSON Feed has no xml:base and no namespaces
	if gofeed.DetectFeedType(bytes.NewReader(body)) == gofeed.FeedTypeJSON {
		return body, nil
	}

	// RULE: The parser must read the same text that is checked here. The byte order mark stops it
	// from choosing an encoding of its own.
	document := withoutProlog(decodeXML(body))
	result := append(bytes.Clone(utf8ByteOrderMark), document...)

	// Anything that is not a feed is left for the parser to refuse
	switch gofeed.DetectFeedType(bytes.NewReader(result)) {
	case gofeed.FeedTypeAtom, gofeed.FeedTypeRSS:
	default:
		return result, nil
	}

	if err := checkXML(document); err != nil {
		return nil, derp.Wrap(err, location, "Feed is not safe to parse")
	}

	return result, nil
}

// decodeXML returns an XML document as UTF-8 with no byte order mark, and without the characters
// that XML does not allow. It chooses an encoding in the same order that the feed parser does.
func decodeXML(body []byte) []byte {

	if document, hasMark := bytes.CutPrefix(body, utf8ByteOrderMark); hasMark {
		return legalXML(document)
	}

	// UTF-16 with no byte order mark shows itself by the zero in each of its first two characters
	if len(body) >= 4 {

		if (body[0] != 0) && (body[1] == 0) && (body[2] != 0) && (body[3] == 0) {
			return legalXML(decodeUTF16(body, unicode.LittleEndian))
		}

		if (body[0] == 0) && (body[1] != 0) && (body[2] == 0) && (body[3] != 0) {
			return legalXML(decodeUTF16(body, unicode.BigEndian))
		}
	}

	return legalXML(decodeDeclared(body))
}

// decodeUTF16 decodes a UTF-16 document that has no byte order mark, or returns it unchanged when
// it cannot be decoded.
func decodeUTF16(body []byte, order unicode.Endianness) []byte {

	decoded, err := unicode.UTF16(order, unicode.IgnoreBOM).NewDecoder().Bytes(body)

	if err != nil {
		return body
	}

	return decoded
}

// decodeDeclared decodes a document from the encoding that its XML declaration names, or returns
// it unchanged when that is UTF-8, unknown, or missing.
func decodeDeclared(body []byte) []byte {

	match := xmlEncoding.FindSubmatch(body[:min(len(body), sniffLength)])

	if len(match) < 2 {
		return body
	}

	encoding, name := charset.Lookup(string(match[1]))

	// RULE: A declaration written in single bytes cannot be right about UTF-16
	if (encoding == nil) || (name == "utf-8") || (name == "utf-16le") || (name == "utf-16be") || (name == "replacement") {
		return body
	}

	decoded, err := encoding.NewDecoder().Bytes(body)

	if err != nil {
		return body
	}

	return decoded
}

// legalXML returns a copy of a document without the characters that XML does not allow. Broken
// UTF-8 becomes U+FFFD.
func legalXML(document []byte) []byte {

	return bytes.Map(func(character rune) rune {

		switch {

		case (character == '\t') || (character == '\n') || (character == '\r'):
			return character

		case (character < ' ') || (character == 0xFFFE) || (character == 0xFFFF):
			return -1
		}

		return character
	}, document)
}

// withoutProlog removes everything before the root element of an XML document, or returns it
// unchanged when text or a mistake comes first.
func withoutProlog(document []byte) []byte {

	// The start of each token is where the one before it ended
	for decoder, start := newDecoder(document), int64(0); ; start = decoder.InputOffset() {
		token, err := decoder.Token()

		if err != nil {
			return document
		}

		switch typed := token.(type) {

		// The parser looks for the root in the first 4 KB, and a comment there can be longer
		case xml.StartElement:
			return document[start:]

		// RULE: A document that opens with text is not a feed
		case xml.CharData:
			if len(bytes.TrimSpace(typed)) > 0 {
				return document
			}
		}
	}
}

// newDecoder returns a decoder with the feed parser's own settings, so that both see the same elements.
func newDecoder(document []byte) *xml.Decoder {

	result := xml.NewDecoder(bytes.NewReader(document))
	result.Strict = false
	result.Entity = xml.HTMLEntity
	result.CharsetReader = func(_ string, input io.Reader) (io.Reader, error) {
		return input, nil
	}

	return result
}

// checkXML returns an error if any element's xml:base is longer than 512 bytes, or if more than
// 200 namespace prefixes are in effect at once.
func checkXML(document []byte) error {

	const location = "feed.checkXML"

	decoder := newDecoder(document)

	// The number of open elements that declare each prefix
	prefixes := make(map[string]int)

	for scopes := []xmlScope{{}}; ; {
		token, err := decoder.Token()

		// The parser reads the same tokens, so it stops here too, and reports a problem better
		if err != nil {
			return nil
		}

		switch typed := token.(type) {

		case xml.StartElement:
			scope := childScope(scopes[len(scopes)-1].base, typed.Attr)
			scopes = append(scopes, scope)

			for _, prefix := range scope.prefixes {
				prefixes[prefix]++
			}

			if err := checkScope(scope, len(prefixes)); err != nil {
				return derp.Wrap(err, location, "Checking XML element")
			}

		case xml.EndElement:

			// RULE: The outermost scope is never removed
			if len(scopes) > 1 {
				closePrefixes(prefixes, scopes[len(scopes)-1].prefixes)
				scopes = scopes[:len(scopes)-1]
			}
		}
	}
}

// childScope returns the scope of an element, given its parent's base and its own attributes.
func childScope(parentBase *url.URL, attributes []xml.Attr) xmlScope {

	result := xmlScope{base: parentBase}
	hasBase := false

	for _, attribute := range attributes {

		if attribute.Name.Space == "xmlns" {
			result.prefixes = append(result.prefixes, attribute.Name.Local)
			continue
		}

		// The default namespace has no prefix
		if (attribute.Name.Space == "") && (attribute.Name.Local == "xmlns") {
			result.prefixes = append(result.prefixes, "")
			continue
		}

		// Only the first xml:base counts, as in the parser
		if !hasBase && isXMLBase(attribute.Name) {
			hasBase = true
			result.base = resolveBase(parentBase, attribute.Value)
		}
	}

	return result
}

// checkScope returns an error if an element's base, or the number of prefixes in effect, is over
// the limit.
func checkScope(scope xmlScope, prefixCount int) error {

	const location = "feed.checkScope"

	// RULE: The parser copies the base into every relative link beneath it
	if (scope.base != nil) && (len(scope.base.String()) > maxBaseURLLength) {
		return derp.BadRequest(location, "Feed has an xml:base that is too long")
	}

	// RULE: The parser copies every prefix in effect each time that an element declares one
	if prefixCount > maxNamespaces {
		return derp.BadRequest(location, "Feed declares too many XML namespaces")
	}

	// Mostly harmless.
	return nil
}

// closePrefixes removes the prefixes that a closed element declared from the count of those in effect.
func closePrefixes(prefixes map[string]int, closed []string) {

	for _, prefix := range closed {

		prefixes[prefix]--

		if prefixes[prefix] < 1 {
			delete(prefixes, prefix)
		}
	}
}

// isXMLBase returns TRUE for the name of an xml:base attribute, under any prefix.
func isXMLBase(name xml.Name) bool {
	return (name.Local == "base") && ((name.Space == "xml") || (name.Space == "http://www.w3.org/XML/1998/namespace"))
}

// resolveBase returns the base that an xml:base declares inside its parent's base. An empty or
// malformed one leaves the parent's base in effect.
func resolveBase(parent *url.URL, value string) *url.URL {

	// RULE: Trim only what the parser trims, so that both resolve the same base
	value = strings.Trim(value, " \t\r\n")

	if value == "" {
		return parent
	}

	base, err := url.Parse(value)

	if (err != nil) || (base == nil) {
		return parent
	}

	if parent == nil {
		return base
	}

	// All your base are belong to us.
	return parent.ResolveReference(base)
}
