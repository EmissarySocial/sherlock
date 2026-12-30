package metadata

import (
	"github.com/benpate/rosetta/null"
)

// extractTwitter reads Twitter Card meta tags, scoped to what nothing else
// carries (D7): the player embed, image alt text, and the card-type Kind hint.
func extractTwitter(doc *document) partial {

	if !doc.IsHTML() {
		return partial{}
	}

	reader := twitterReader{base: doc.FinalURL}
	forEachMetaTag(doc.Root, reader.read)

	return reader.finish()
}

// twitterReader accumulates the Twitter Card tags of one page, in document order.
type twitterReader struct {
	base      string
	result    partial
	embed     *Embed
	thumbnail *Thumbnail
	streamURL string
	imageAlt  string
	cardType  string
}

// read records one meta tag
func (reader *twitterReader) read(key, content string) {

	switch key {

	case "twitter:title":
		setIfEmpty(&reader.result.Title, decodeOnce(content))

	case "twitter:description":
		setIfEmpty(&reader.result.Description, decodeOnce(content))

	case "twitter:card":
		setIfZero(&reader.cardType, content)

	case "twitter:player", "twitter:player:width", "twitter:player:height":
		reader.readPlayer(key, content)

	case "twitter:player:stream":
		setIfZero(&reader.streamURL, normalizeURL(content, reader.base))

	case "twitter:image":
		reader.thumbnail = firstThumbnail(reader.thumbnail, content, reader.base)

	case "twitter:image:alt":
		setIfZero(&reader.imageAlt, decodeOnce(content))
	}
}

// readPlayer records the first usable twitter:player, and the size that follows it
func (reader *twitterReader) readPlayer(key, content string) {

	if reader.embed == nil {

		if key != "twitter:player" {
			return
		}

		if playerURL := normalizeURL(content, reader.base); playerURL != "" {
			reader.embed = &Embed{Mode: EmbedIframe, IframeURL: playerURL}
		}

		return
	}

	switch key {
	case "twitter:player:width":
		setIfZero(&reader.embed.Width, parseInt(content))
	case "twitter:player:height":
		setIfZero(&reader.embed.Height, parseInt(content))
	}
}

// finish returns everything that was read as a partial
func (reader *twitterReader) finish() partial {

	result := reader.result

	// A stream without a player is still an embed — a direct media file.
	if (reader.embed == nil) && (reader.streamURL != "") {
		reader.embed = &Embed{Mode: EmbedStream, StreamURL: reader.streamURL}
	}

	if reader.embed != nil {
		result.Embed.Set(*reader.embed)
	}

	result.Kind = twitterKind(reader.cardType, reader.embed)

	// Alt text binds to the twitter:image group only.
	if reader.thumbnail != nil {
		reader.thumbnail.Alt = reader.imageAlt
		result.Thumbnail.Set(*reader.thumbnail)
	}

	// The curious incident of the bird in the night-time.
	return result
}

// twitterKind maps a twitter:card value onto the semantic Kind — a render
// hint pressed into service as a weak type signal.
func twitterKind(cardType string, embed *Embed) null.Object[Kind] {

	if cardType == "" && embed == nil {
		return null.Object[Kind]{}
	}

	kind := KindWebsite

	switch cardType {
	case "player":
		kind = KindVideo
	case "summary", "summary_large_image":
		kind = KindArticle
	}

	// A player embed outweighs the card label.
	if embed != nil {
		kind = KindVideo
	}

	return null.NewObject(kind)
}
