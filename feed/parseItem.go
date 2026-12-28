package feed

import (
	"strconv"
	"strings"
	"time"

	"github.com/mmcdole/gofeed"
	ext "github.com/mmcdole/gofeed/extensions"
)

// newItem copies one parsed item into an Item, resolving its links against baseURL.
func newItem(parsed *gofeed.Item, baseURL string) Item {

	result := Item{
		GUID:       strings.TrimSpace(parsed.GUID),
		URL:        resolveURL(parsed.Link, baseURL),
		Title:      plainText(parsed.Title),
		Summary:    plainText(parsed.Description),
		Published:  timeValue(parsed.PublishedParsed),
		Updated:    timeValue(parsed.UpdatedParsed),
		Authors:    authors(parsed.Authors, baseURL),
		Categories: categories(parsed.Categories),
		Enclosures: enclosures(parsed, baseURL),
	}

	// Summary: the parser's choice, else a Media RSS description, which is how YouTube describes a video
	if result.Summary == "" {
		result.Summary = plainText(mediaDescription(parsed.Extensions))
	}

	// Content is the full text when the feed has one, and the description when it is markup
	switch {
	case strings.TrimSpace(parsed.Content) != "":
		result.ContentHTML = safeHTML(parsed.Content, baseURL)

	case strings.Contains(parsed.Description, "<"):
		result.ContentHTML = safeHTML(parsed.Description, baseURL)
	}

	// Artwork: the parser's choice, else a Media RSS thumbnail
	if parsed.Image != nil {
		result.ImageURL = resolveURL(parsed.Image.URL, baseURL)
	}

	if result.ImageURL == "" {
		result.ImageURL = resolveURL(mediaThumbnail(parsed.Extensions), baseURL)
	}

	// The artwork's size, from whichever element of the feed names the same image
	result.ImageWidth, result.ImageHeight = imageSize(parsed.Extensions, result.ContentHTML, result.ImageURL, baseURL)

	// Playing time: iTunes, else Media RSS
	if parsed.ITunesExt != nil {
		result.Duration = playingTime(parsed.ITunesExt.Duration)
	}

	if result.Duration == 0 {
		result.Duration = mediaDuration(parsed.Extensions)
	}

	return result
}

// categories returns a trimmed copy of a category list, without blanks or repeats.
func categories(values []string) []string {

	result := make([]string, 0, len(values))
	seen := make(map[string]struct{}, len(values))

	for _, value := range values {

		value = plainText(value)

		if value == "" {
			continue
		}

		key := strings.ToLower(value)

		if _, exists := seen[key]; exists {
			continue
		}

		seen[key] = struct{}{}
		result = append(result, value)
	}

	return result
}

// enclosures returns every media file attached to an item, from enclosures and from Media RSS.
func enclosures(parsed *gofeed.Item, baseURL string) []Enclosure {

	result := make([]Enclosure, 0, len(parsed.Enclosures))
	seen := make(map[string]struct{}, len(parsed.Enclosures))

	// add appends one enclosure, skipping unusable and repeated URLs
	add := func(rawURL string, mediaType string, length string, width string, height string) {

		absoluteURL := resolveURL(rawURL, baseURL)

		if absoluteURL == "" {
			return
		}

		if _, exists := seen[absoluteURL]; exists {
			return
		}

		// RULE: No browser plays a Flash file, so it is not offered as media
		if isFlash(mediaType) {
			return
		}

		seen[absoluteURL] = struct{}{}

		// A length that does not parse is reported as unknown
		size, err := strconv.ParseInt(strings.TrimSpace(length), 10, 64)

		if (err != nil) || (size < 0) {
			size = 0
		}

		enclosure := Enclosure{
			URL:       absoluteURL,
			MediaType: strings.ToLower(strings.TrimSpace(mediaType)),
			Length:    size,
		}

		enclosure.Width, enclosure.Height = dimensions(width, height)
		result = append(result, enclosure)
	}

	for _, enclosure := range parsed.Enclosures {
		if enclosure != nil {
			add(enclosure.URL, enclosure.Type, enclosure.Length, "", "")
		}
	}

	for _, content := range mediaElements(parsed.Extensions, "content") {
		add(content.Attrs["url"], mediaContentType(content), content.Attrs["fileSize"], content.Attrs["width"], content.Attrs["height"])
	}

	return result
}

// mediaContentType returns the media type of a media:content element, falling back to its medium.
func mediaContentType(content ext.Extension) string {

	if mediaType := content.Attrs["type"]; mediaType != "" {
		return mediaType
	}

	// "medium" names only the broad kind, which is still enough to pick a player
	switch strings.ToLower(content.Attrs["medium"]) {
	case "audio":
		return "audio/*"
	case "video":
		return "video/*"
	case "image":
		return "image/*"
	}

	return ""
}

// mediaElements returns the Media RSS elements of one name, whether direct or inside a media:group.
func mediaElements(extensions ext.Extensions, name string) []ext.Extension {

	media := extensions["media"]
	result := make([]ext.Extension, 0, len(media[name]))
	result = append(result, media[name]...)

	for _, group := range media["group"] {
		result = append(result, group.Children[name]...)
	}

	return result
}

// mediaThumbnail returns the URL of the first Media RSS thumbnail, or an empty string.
func mediaThumbnail(extensions ext.Extensions) string {

	for _, thumbnail := range mediaElements(extensions, "thumbnail") {
		if thumbnailURL := thumbnail.Attrs["url"]; thumbnailURL != "" {
			return thumbnailURL
		}
	}

	return ""
}

// mediaDescription returns the text of the first Media RSS description, or an empty string.
func mediaDescription(extensions ext.Extensions) string {

	for _, description := range mediaElements(extensions, "description") {
		if value := strings.TrimSpace(description.Value); value != "" {
			return value
		}
	}

	return ""
}

// isFlash returns TRUE if a media type names a Flash file.
func isFlash(mediaType string) bool {

	switch strings.ToLower(strings.TrimSpace(mediaType)) {
	case "application/x-shockwave-flash", "application/vnd.adobe.flash-movie", "application/futuresplash":
		return true
	}

	return false
}

// mediaDuration returns the playing time of the first Media RSS content that declares one.
func mediaDuration(extensions ext.Extensions) time.Duration {

	for _, content := range mediaElements(extensions, "content") {
		if duration := playingTime(content.Attrs["duration"]); duration > 0 {
			return duration
		}
	}

	return 0
}

// playingTime parses a duration written as seconds, MM:SS, or HH:MM:SS. Anything else, or anything
// longer than maxPlayingTime, is zero.
func playingTime(value string) time.Duration {

	parts := strings.Split(strings.TrimSpace(value), ":")

	// RULE: At most hours, minutes, and seconds
	if len(parts) > 3 {
		return 0
	}

	total := int64(0)

	for _, part := range parts {

		number, err := strconv.ParseInt(strings.TrimSpace(part), 10, 32)

		if (err != nil) || (number < 0) {
			return 0
		}

		total = (total * 60) + number
	}

	// RULE: The seconds are checked before they are multiplied, so they cannot overflow
	if total > int64(maxPlayingTime/time.Second) {
		return 0
	}

	return time.Duration(total) * time.Second
}
