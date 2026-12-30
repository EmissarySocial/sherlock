package metadata

import (
	"strings"
	"time"

	"github.com/benpate/rosetta/null"
	"golang.org/x/net/html"
)

// extractOpenGraph reads Open Graph, article:*, and fediverse:creator meta
// tags from the parsed tree into a sparse partial.
func extractOpenGraph(doc *document) partial {

	if !doc.IsHTML() {
		return partial{}
	}

	reader := openGraphReader{base: doc.FinalURL}
	forEachMetaTag(doc.Root, reader.read)

	return reader.finish()
}

// openGraphReader accumulates the Open Graph tags of one page, in document order.
type openGraphReader struct {
	base        string
	result      partial
	thumbnail   *Thumbnail
	embed       *Embed
	embedIsFile bool
	ogType      string
}

// read records one meta tag
func (reader *openGraphReader) read(key, content string) {

	switch key {

	case "og:title":
		setIfEmpty(&reader.result.Title, decodeOnce(content))

	case "og:description":
		setIfEmpty(&reader.result.Description, decodeOnce(content))

	case "og:url":
		setIfEmpty(&reader.result.CanonicalURL, normalizeCanonicalURL(content, reader.base))

	case "og:locale":
		setIfEmpty(&reader.result.Language, normalizeLanguage(content))

	case "og:type":
		setIfZero(&reader.ogType, strings.ToLower(strings.TrimSpace(content)))

	case "og:site_name":
		reader.readSiteName(content)

	case "og:image", "og:image:url", "og:image:secure_url":
		reader.thumbnail = firstThumbnail(reader.thumbnail, content, reader.base)

	case "og:image:width", "og:image:height", "og:image:alt":
		reader.readImageDetail(key, content)

	case "og:video", "og:video:url", "og:video:secure_url":
		reader.readVideo(content)

	case "og:video:type", "og:video:width", "og:video:height":
		reader.readVideoDetail(key, content)

	case "article:published_time":
		setTimeIfNull(&reader.result.PublishedAt, content)

	case "article:modified_time":
		setTimeIfNull(&reader.result.ModifiedAt, content)

	case "fediverse:creator":
		setIfEmpty(&reader.result.CreatorHandle, strings.TrimSpace(content))
	}
}

// readSiteName records the first usable og:site_name as the provider
func (reader *openGraphReader) readSiteName(content string) {

	if reader.result.Provider.IsPresent() {
		return
	}

	if name := decodeOnce(content); name != "" {
		reader.result.Provider.Set(Provider{Name: name})
	}
}

// readImageDetail records a sub-property of the current og:image
func (reader *openGraphReader) readImageDetail(key, content string) {

	if reader.thumbnail == nil {
		return
	}

	switch key {
	case "og:image:width":
		setIfZero(&reader.thumbnail.Width, parseInt(content))
	case "og:image:height":
		setIfZero(&reader.thumbnail.Height, parseInt(content))
	case "og:image:alt":
		setIfZero(&reader.thumbnail.Alt, decodeOnce(content))
	}
}

// readVideo records the first usable og:video
func (reader *openGraphReader) readVideo(content string) {

	if reader.embed != nil {
		return
	}

	if videoURL := normalizeURL(content, reader.base); videoURL != "" {
		reader.embed = &Embed{IframeURL: videoURL}
		reader.embedIsFile = looksLikeMediaFile(videoURL)
	}
}

// readVideoDetail records a sub-property of the current og:video
func (reader *openGraphReader) readVideoDetail(key, content string) {

	if reader.embed == nil {
		return
	}

	switch key {
	case "og:video:type":
		reader.embedIsFile = reader.embedIsFile || strings.HasPrefix(content, "video/")
	case "og:video:width":
		setIfZero(&reader.embed.Width, parseInt(content))
	case "og:video:height":
		setIfZero(&reader.embed.Height, parseInt(content))
	}
}

// finish returns everything that was read as a partial
func (reader *openGraphReader) finish() partial {

	result := reader.result

	if reader.thumbnail != nil {
		result.Thumbnail.Set(*reader.thumbnail)
	}

	result.Embed = finalizeOpenGraphEmbed(reader.embed, reader.embedIsFile)
	result.Kind = openGraphKind(reader.ogType)

	// It is a capital mistake to theorize before one has data.
	return result
}

// finalizeOpenGraphEmbed assigns the embed's mode from what og:video turned
// out to be: a direct media file becomes a stream, anything else a player.
func finalizeOpenGraphEmbed(embed *Embed, isFile bool) null.Object[Embed] {

	if embed == nil {
		return null.Object[Embed]{}
	}

	if isFile {
		embed.Mode = EmbedStream
		embed.StreamURL = embed.IframeURL
		embed.IframeURL = ""
		return null.NewObject(*embed)
	}

	embed.Mode = EmbedIframe
	return null.NewObject(*embed)
}

// openGraphKind maps an og:type value onto the semantic Kind.
func openGraphKind(ogType string) null.Object[Kind] {

	if ogType == "" {
		return null.Object[Kind]{}
	}

	kind := KindWebsite

	switch {
	case ogType == "article":
		kind = KindArticle
	case ogType == "profile":
		kind = KindProfile
	case ogType == "book":
		kind = KindArticle
	case strings.HasPrefix(ogType, "video"):
		kind = KindVideo
	case strings.HasPrefix(ogType, "music"):
		kind = KindAudio
	}

	return null.NewObject(kind)
}

/******************************************
 * Meta Tag Traversal
 ******************************************/

// forEachMetaTag walks the tree in document order, calling fn for every
// <meta> with a property (or name) and content.
func forEachMetaTag(node *html.Node, fn func(key, content string)) {

	// Spec, not tolerance: the two specs disagree by design. OGP is RDFa and
	// uses property= (ogp.me); the Twitter Cards markup reference uses name=.
	// Reading both is conformance with both, not leniency toward sloppy peers.

	if node.Type == html.ElementNode && node.Data == "meta" {

		key := attributeValue(node, "property")

		if key == "" {
			key = attributeValue(node, "name")
		}

		if key != "" {
			if content := attributeValue(node, "content"); content != "" {
				fn(key, content)
			}
		}
	}

	for child := node.FirstChild; child != nil; child = child.NextSibling {
		forEachMetaTag(child, fn)
	}
}

// attributeValue returns the value of the named attribute, or "".
func attributeValue(node *html.Node, name string) string {

	for _, attr := range node.Attr {
		if attr.Key == name {
			return attr.Val
		}
	}

	return ""
}

// setIfEmpty assigns value to the target field only when the field is still
// null and the value is non-empty.
func setIfEmpty(target *null.String, value string) {

	if target.IsPresent() {
		return
	}

	if value == "" {
		return
	}

	target.Set(value)
}

// setIfZero assigns value to the target only when the target is still zero.
func setIfZero[T comparable](target *T, value T) {

	var zero T

	if *target == zero {
		*target = value
	}
}

// setTimeIfNull parses value into the target only when the target is still null.
func setTimeIfNull(target *null.Object[time.Time], value string) {

	if target.IsNull() {
		*target = parseTime(value)
	}
}

// firstThumbnail returns the current thumbnail, or a new one for imageURL when there is none yet.
func firstThumbnail(current *Thumbnail, imageURL, base string) *Thumbnail {

	if current != nil {
		return current
	}

	if imageURL = normalizeURL(imageURL, base); imageURL != "" {
		return &Thumbnail{URL: imageURL}
	}

	return nil
}

// parseInt converts a numeric attribute to an int, tolerating junk (0).
func parseInt(value string) int {

	result := 0

	for _, c := range strings.TrimSpace(value) {

		if c < '0' || c > '9' {
			return 0
		}

		result = result*10 + int(c-'0')

		// RULE: bail before an absurd digit string can overflow. This is a
		// BOUND, not a tolerance — never widened for a peer's sake.
		if result > maxDimension {
			return 0
		}
	}

	return result
}
