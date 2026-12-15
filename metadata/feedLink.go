package metadata

// FeedLink is a syndication feed that a page advertises with <link rel="alternate">.
type FeedLink struct {
	URL       string // Absolute URL of the feed
	MediaType string // The media type the page declares for it
	Title     string // The title the page gives it, when there is one
}
