package feed

// Author is a person or organization named by a feed. An email address is not kept.
type Author struct {
	Name string // Display name
	URL  string // Absolute URL of the author's page, when the feed gives one
}
