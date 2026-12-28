package feed

// Enclosure is a media file attached to an Item.
type Enclosure struct {
	URL       string // Absolute URL of the file
	MediaType string // Media type the feed declares, such as "audio/mpeg"
	Length    int64  // Size in bytes, or zero when the feed does not say
	Width     int    // Width in pixels, when the feed gives both sides. Zero when absent.
	Height    int    // Height in pixels, when the feed gives both sides. Zero when absent.
}
