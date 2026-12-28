package feed

import "time"

// Item is one entry of a Feed.
type Item struct {
	GUID        string        // The identifier the feed gives this item
	URL         string        // Absolute URL of the item's page
	Title       string        // Plain-text title
	Summary     string        // Plain-text summary
	ContentHTML string        // Sanitized HTML content, with relative URLs resolved
	Published   time.Time     // When the item was published. Zero when absent.
	Updated     time.Time     // When the item last changed. Zero when absent.
	Authors     []Author      // Item-level authors
	Categories  []string      // Categories and tags
	Enclosures  []Enclosure   // Every attached media file
	ImageURL    string        // Artwork for the item
	ImageWidth  int           // Width of the artwork in pixels, when the feed gives both sides. Zero when absent.
	ImageHeight int           // Height of the artwork in pixels, when the feed gives both sides. Zero when absent.
	Duration    time.Duration // Playing time of an audio or video item. Zero when absent.
}
