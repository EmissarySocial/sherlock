package feed

import "time"

// Feed is one parsed syndication feed, in the same shape whatever its format.
type Feed struct {
	Format      Format        // The format this feed was parsed from
	Title       string        // Plain-text title
	Description string        // Plain-text description
	HomeURL     string        // The page this feed describes
	SelfURL     string        // The URL this feed claims for itself. A claim, not an identity.
	IconURL     string        // Artwork for the feed
	Language    string        // Language tag, as the feed wrote it
	Authors     []Author      // Feed-level authors
	Hubs        []string      // WebSub hubs named in the body
	TTL         time.Duration // How long the feed asks readers to wait between fetches. Zero when absent.
	Updated     time.Time     // When the feed last changed. Zero when absent.
	Items       []Item        // Items, in document order
}
