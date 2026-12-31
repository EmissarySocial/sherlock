package feed

import (
	"bytes"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/benpate/derp"
	"github.com/mmcdole/gofeed"
	"github.com/mmcdole/gofeed/atom"
	ext "github.com/mmcdole/gofeed/extensions"
	jsonfeed "github.com/mmcdole/gofeed/json"
	"github.com/mmcdole/gofeed/rss"
)

// Parse reads a feed from a response body, resolving relative links against baseURL, and keeps
// its first 400 items.  A body that is not a feed returns an error that IsNotAFeed recognizes.
func Parse(body []byte, baseURL string) (Feed, error) {

	const location = "feed.Parse"

	baseURL = linkBase(baseURL)

	// RULE: An empty body is not a feed
	if len(bytes.TrimSpace(body)) == 0 {
		return Feed{}, derp.BadRequest(location, "Body is not a feed", bodyKind(body), derp.WithCode(codeNotAFeed))
	}

	// Read the body in whichever format it is written
	parsed, err := parseUniversal(wideToUTF8(body))

	if err != nil {
		return Feed{}, derp.Wrap(err, location, "Body is not a feed", bodyKind(body), derp.WithCode(codeNotAFeed))
	}

	// RULE: Any JSON object reads as a JSON Feed, so a JSON Feed must say that it is one
	if original, isJSON := parsed.OriginalFeed().(*jsonfeed.Feed); isJSON {
		if (original == nil) || !strings.Contains(original.Version, "jsonfeed.org") {
			return Feed{}, derp.BadRequest(location, "Body is not a feed", bodyKindJSON, derp.WithCode(codeNotAFeed))
		}
	}

	// Copy the values that every format shares
	result := Feed{
		Format:      feedFormat(parsed.FeedType),
		Title:       plainText(parsed.Title),
		Description: plainText(parsed.Description),
		HomeURL:     resolveURL(parsed.Link, baseURL),
		SelfURL:     resolveURL(parsed.FeedLink, baseURL),
		Language:    strings.TrimSpace(parsed.Language),
		Authors:     authors(parsed.Authors, baseURL),
		Updated:     timeValue(parsed.UpdatedParsed),
	}

	if parsed.Image != nil {
		result.IconURL = resolveURL(parsed.Image.URL, baseURL)
	}

	// Read the values that each format writes its own way
	result.Hubs, result.TTL = formatValues(parsed.OriginalFeed(), body, baseURL)

	// Relative links in an item resolve against the feed's own page when it names a usable one
	itemBase := baseURL

	if homeBase := linkBase(result.HomeURL); (homeBase != "") && (len(homeBase) <= maxBaseURLLength) {
		itemBase = homeBase
	}

	result.Items = newItems(parsed, result.Format, itemBase)

	// Elementary.
	return result, nil
}

// IsNotAFeed returns TRUE if an error reports that a body was not a feed.
func IsNotAFeed(err error) bool {
	return derp.ErrorCode(err) == codeNotAFeed
}

// newItems copies the first 400 parsed items of a feed, resolving their links against baseURL.
func newItems(parsed *gofeed.Feed, format Format, baseURL string) []Item {

	result := make([]Item, 0, min(len(parsed.Items), maxParsedItems))

	// An item that names no authors has the feed's, except in RSS, which does not say so
	inherited := make([]Author, 0)

	if format != FormatRSS {
		inherited = authors(parsed.Authors, baseURL)
	}

	for _, parsedItem := range parsed.Items {

		// RULE: A feed's newest items come first, and the rest are never shown
		if len(result) >= maxParsedItems {
			break
		}

		// RULE: A nil item says nothing
		if parsedItem == nil {
			continue
		}

		item := newItem(parsedItem, baseURL)

		if parsedItem.Authors == nil {
			item.Authors = slices.Clone(inherited)
		}

		result = append(result, item)
	}

	return result
}

// parseUniversal runs the third-party parser, and returns any panic inside it as an error.
func parseUniversal(body []byte) (result *gofeed.Feed, err error) {

	const location = "feed.parseUniversal"

	// RULE: This parser reads untrusted bytes, so a panic inside it becomes an error
	defer func() {
		if recovered := recover(); recovered != nil {
			result = nil
			err = derp.Internal(location, "Feed parser panicked", recovered)
		}
	}()

	// RULE: A feed that would use far more memory than its size never reaches the parser
	input, err := parserInput(body)

	if err != nil {
		return nil, derp.Wrap(err, location, "Reading feed")
	}

	// The parser's own Atom and JSON translators copy every feed author into every item
	parser := gofeed.Parser{
		AtomTranslator:   atomTranslator{},
		JSONTranslator:   jsonTranslator{},
		KeepOriginalFeed: true,
	}

	result, err = parser.Parse(bytes.NewReader(input))

	if err != nil {
		return nil, derp.Wrap(err, location, "Parsing feed")
	}

	// RULE: A parser that reports success must also return a feed
	if result == nil {
		return nil, derp.Internal(location, "Feed parser returned nothing")
	}

	return result, nil
}

// bodyKind describes a body that is not a feed as HTML, JSON, or unknown.
func bodyKind(body []byte) string {

	head := bytes.TrimSpace(body)

	if len(head) > sniffLength {
		head = head[:sniffLength]
	}

	if len(head) == 0 {
		return bodyKindUnknown
	}

	// JSON documents open with an object or an array
	if (head[0] == '{') || (head[0] == '[') {
		return bodyKindJSON
	}

	// HTML documents declare themselves near the top
	if lower := bytes.ToLower(head); bytes.Contains(lower, []byte("<!doctype html")) || bytes.Contains(lower, []byte("<html")) {
		return bodyKindHTML
	}

	return bodyKindUnknown
}

// feedFormat maps the parser's name for a format onto a Format.
func feedFormat(feedType string) Format {

	switch strings.ToLower(feedType) {
	case "atom":
		return FormatAtom
	case "json":
		return FormatJSON
	default:
		return FormatRSS
	}
}

// formatValues returns the WebSub hubs and the refresh interval that a feed's own format declares.
func formatValues(original any, body []byte, baseURL string) ([]string, time.Duration) {

	switch typed := original.(type) {

	case *rss.Feed:
		if typed == nil {
			return nil, 0
		}
		return rssHubs(typed.Extensions, baseURL), rssTTL(typed)

	case *atom.Feed:
		if typed == nil {
			return nil, 0
		}
		return atomHubs(typed.Links, baseURL), 0

	case *jsonfeed.Feed:
		return jsonHubs(body, baseURL), 0
	}

	return nil, 0
}

// rssHubs returns the hubs that an RSS feed names with atom:link rel="hub".
func rssHubs(extensions ext.Extensions, baseURL string) []string {

	result := make([]string, 0)

	for _, prefix := range []string{"atom", "atom10", "atom03"} {
		for _, link := range extensions[prefix]["link"] {

			if !strings.EqualFold(link.Attrs["rel"], "hub") {
				continue
			}

			result = appendURL(result, resolveURL(link.Attrs["href"], baseURL))
		}
	}

	return result
}

// rssTTL returns the refresh interval an RSS feed declares, from <ttl> or the syndication module.
func rssTTL(feed *rss.Feed) time.Duration {

	// <ttl> is a count of minutes, and is clamped before it is multiplied, so it cannot overflow
	if minutes, err := strconv.ParseInt(strings.TrimSpace(feed.TTL), 10, 32); (err == nil) && (minutes > 0) {
		return time.Duration(min(minutes, int64(maxTTL/time.Minute))) * time.Minute
	}

	// The syndication module names a period, and how many updates happen within it
	syndication := feed.Extensions["sy"]
	period := syndicationPeriod(extensionValue(syndication["updatePeriod"]))

	if period == 0 {
		return 0
	}

	frequency, err := strconv.ParseInt(extensionValue(syndication["updateFrequency"]), 10, 32)

	// RULE: The divisor is at least one
	if (err != nil) || (frequency < 1) {
		frequency = 1
	}

	return period / time.Duration(frequency)
}

// syndicationPeriod maps a syndication module period name onto a duration, or zero when unknown.
func syndicationPeriod(name string) time.Duration {

	switch strings.ToLower(name) {
	case "hourly":
		return time.Hour
	case "daily":
		return 24 * time.Hour
	case "weekly":
		return 7 * 24 * time.Hour
	case "monthly":
		return 30 * 24 * time.Hour
	case "yearly":
		return 365 * 24 * time.Hour
	}

	return 0
}

// extensionValue returns the trimmed text of the first extension element in a list.
func extensionValue(extensions []ext.Extension) string {

	if len(extensions) == 0 {
		return ""
	}

	return strings.TrimSpace(extensions[0].Value)
}

// atomHubs returns the hubs that an Atom feed names with link rel="hub".
func atomHubs(links []*atom.Link, baseURL string) []string {

	result := make([]string, 0)

	for _, link := range links {

		if (link == nil) || !strings.EqualFold(link.Rel, "hub") {
			continue
		}

		result = appendURL(result, resolveURL(link.Href, baseURL))
	}

	return result
}

// jsonHubs returns the WebSub hubs that a JSON Feed names in its "hubs" array.
func jsonHubs(body []byte, baseURL string) []string {

	// The third-party parser does not read "hubs", so they are read here
	envelope := struct {
		Hubs []struct {
			Type string `json:"type"`
			URL  string `json:"url"`
		} `json:"hubs"`
	}{}

	result := make([]string, 0)

	if err := json.Unmarshal(body, &envelope); err != nil {
		return result
	}

	for _, hub := range envelope.Hubs {

		// RULE: Only WebSub hubs are subscribed to. rssCloud hubs speak another protocol.
		if !strings.EqualFold(hub.Type, "WebSub") {
			continue
		}

		result = appendURL(result, resolveURL(hub.URL, baseURL))
	}

	return result
}
