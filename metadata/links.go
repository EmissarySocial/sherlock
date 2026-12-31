package metadata

import (
	"context"

	"github.com/benpate/derp"
	"github.com/benpate/redact"
)

// PageLinks is what a page says about its own address and its feeds, without the rest of a Preview.
type PageLinks struct {
	RequestURL   string     // the URL the caller asked for
	FinalURL     string     // the URL that answered, after redirects
	CanonicalURL string     // rel=canonical, else og:url, on the same origin as FinalURL. Empty when the page names none.
	Feeds        []FeedLink // every syndication feed the page advertises, in document order
}

// Links fetches a URL once and returns its address and the feeds it advertises. Unlike Get, it
// runs no extractors and makes no second request.
func Links(ctx context.Context, url string, options ...GetOption) (PageLinks, error) {

	const location = "sherlock.metadata.Links"

	// RULE: url must not be empty
	if url == "" {
		return PageLinks{}, derp.BadRequest(location, "URL cannot be empty")
	}

	doc, err := newDocument(ctx, newConfig(options...), url)

	if err != nil {
		return PageLinks{RequestURL: url}, derp.Wrap(err, location, "Unable to fetch document", redact.URLString(url))
	}

	return pageLinks(doc), nil
}

// pageLinks reads a fetched document's address and feeds, with the same canonical pick as extract.
func pageLinks(doc *document) PageLinks {

	result := PageLinks{
		RequestURL: doc.RequestURL,
		FinalURL:   doc.FinalURL,
		Feeds:      discoverFeeds(doc),
	}

	// The canonical pick is extract's, without the AS2 id: an ActivityStreams answer is not a page
	result.CanonicalURL = firstString(extractHTML(doc).CanonicalURL, extractOpenGraph(doc).CanonicalURL)

	return result
}
