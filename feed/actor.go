package feed

import (
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Actor maps a Feed onto an ActivityStreams actor with the given id, whose outbox contains
// the feed's items. The result is a new map that shares nothing with the Feed.
func Actor(feed Feed, id string) map[string]any {

	result := map[string]any{
		"@context": contextActivityStreams,
		"id":       id,
		"type":     "Service",
	}

	setString(result, "name", feed.Title)
	setString(result, "summary", feed.Description)
	setString(result, "url", feed.HomeURL)

	if feed.IconURL != "" {
		result["icon"] = imageObject(feed.IconURL)
	}

	// One key for the hub, so that the reader and the writer cannot disagree
	if len(feed.Hubs) > 0 {
		result["endpoints"] = map[string]any{"websub": feed.Hubs[0]}
	}

	// The outbox is embedded, so the feed is one document and one request
	items := actorItems(feed, id)

	result["outbox"] = map[string]any{
		"type":         "OrderedCollection",
		"totalItems":   len(items),
		"orderedItems": items,
	}

	return result
}

// actorItems maps the first MaxItems usable items of a feed onto ActivityStreams objects.
func actorItems(feed Feed, actorID string) []any {

	result := make([]any, 0, min(len(feed.Items), MaxItems))
	seen := make(map[string]struct{}, len(feed.Items))
	attributedTo := attribution(feed, actorID)

	for _, item := range feed.Items {

		if len(result) >= MaxItems {
			break
		}

		id := itemID(actorID, item)

		// RULE: An item with nothing to identify it is skipped, and so is a repeat
		if id == "" {
			continue
		}

		if _, exists := seen[id]; exists {
			continue
		}

		seen[id] = struct{}{}
		result = append(result, itemObject(item, id, attributedTo))
	}

	return result
}

// attribution returns the embedded actor that each item names as its author, with a long title cut
// short and a long URL left out.
func attribution(feed Feed, actorID string) map[string]any {

	// Embedded, not a bare URL: reading a property of a bare URL loads it from the network
	result := map[string]any{
		"id":   actorID,
		"type": "Service",
	}

	// RULE: Every item repeats these values, so a long one would multiply the feed's size
	setString(result, "name", truncate(feed.Title, maxAttributionLength))

	if len(feed.HomeURL) <= maxAttributionLength {
		setString(result, "url", feed.HomeURL)
	}

	if (feed.IconURL != "") && (len(feed.IconURL) <= maxAttributionLength) {
		result["icon"] = imageObject(feed.IconURL)
	}

	return result
}

// truncate returns at most the first `length` bytes of a value, without splitting a character.
func truncate(value string, length int) string {

	if len(value) <= length {
		return value
	}

	// Step back to the first byte of the character that crosses the limit
	for (length > 0) && !utf8.RuneStart(value[length]) {
		length--
	}

	return value[:max(length, 0)]
}

// itemID mints the id of an item from the actor's id and a hash of the item's own key.
// It returns an empty string when the item has nothing that identifies it.
func itemID(actorID string, item Item) string {

	key := itemKey(item)

	if key == "" {
		return ""
	}

	// RULE: The feed controls only the input to the hash, so an item id is always
	// a fragment of its own feed and cannot name a document on another host
	sum := sha256.Sum256([]byte(key))

	return actorID + "#" + hex.EncodeToString(sum[:])[:itemIDLength]
}

// itemKey returns what identifies an item within its feed: its GUID, else its link, else its
// title and date.
func itemKey(item Item) string {

	if item.GUID != "" {
		return item.GUID
	}

	if item.URL != "" {
		return item.URL
	}

	if (item.Title == "") && item.Published.IsZero() {
		return ""
	}

	return item.Title + "\n" + formatTime(item.Published)
}

// itemObject maps one item onto an ActivityStreams Article.
func itemObject(item Item, id string, attributedTo map[string]any) map[string]any {

	result := map[string]any{
		"id":           id,
		"type":         "Article",
		"attributedTo": attributedTo,
	}

	setString(result, "url", item.URL)
	setString(result, "name", item.Title)
	setString(result, "summary", item.Summary)
	setString(result, "content", item.ContentHTML)

	// RULE: A missing date stays missing. Inventing one would re-date the item on every read.
	setString(result, "published", formatTime(item.Published))
	setString(result, "updated", formatTime(item.Updated))

	if item.ImageURL != "" {
		image := imageObject(item.ImageURL)
		setDimensions(image, item.ImageWidth, item.ImageHeight)
		result["image"] = image
	}

	if item.Duration > 0 {
		result["duration"] = "PT" + strconv.FormatInt(int64(item.Duration/time.Second), 10) + "S"
	}

	if attachments := attachments(item.Enclosures); len(attachments) > 0 {
		result["attachment"] = attachments
	}

	if tags := hashtags(item.Categories); len(tags) > 0 {
		result["tag"] = tags
	}

	return result
}

// attachments maps an item's enclosures onto ActivityStreams Document attachments.
func attachments(enclosures []Enclosure) []any {

	result := make([]any, 0, len(enclosures))

	for _, enclosure := range enclosures {

		attachment := map[string]any{
			"type": "Document",
			"url":  enclosure.URL,
		}

		setString(attachment, "mediaType", enclosure.MediaType)
		setDimensions(attachment, enclosure.Width, enclosure.Height)
		result = append(result, attachment)
	}

	return result
}

// hashtags maps an item's categories onto ActivityStreams Hashtag tags.
func hashtags(categories []string) []any {

	result := make([]any, 0, len(categories))

	for _, category := range categories {

		name := hashtagName(category)

		if name == "" {
			continue
		}

		result = append(result, map[string]any{
			"type": "Hashtag",
			"name": "#" + name,
		})
	}

	return result
}

// hashtagName removes everything from a category except letters, digits, and underscores.
func hashtagName(category string) string {

	var builder strings.Builder

	for _, character := range category {
		if unicode.IsLetter(character) || unicode.IsDigit(character) || (character == '_') {
			builder.WriteRune(character)
		}
	}

	return builder.String()
}

// imageObject wraps an image URL as an ActivityStreams Image.
func imageObject(imageURL string) map[string]any {
	return map[string]any{
		"type": "Image",
		"url":  imageURL,
	}
}

// setDimensions writes an object's width and height in pixels, but only when it knows both.
func setDimensions(object map[string]any, width int, height int) {

	if (width < 1) || (height < 1) {
		return
	}

	object["width"] = width
	object["height"] = height
}

// formatTime writes a time as an RFC 3339 string in UTC, or an empty string for the zero time.
func formatTime(value time.Time) string {

	if value.IsZero() {
		return ""
	}

	return value.UTC().Format(time.RFC3339)
}

// setString writes a value into a map unless the value is empty.
func setString(target map[string]any, key string, value string) {
	if value != "" {
		target[key] = value
	}
}
