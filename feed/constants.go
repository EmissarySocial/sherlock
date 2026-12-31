package feed

import (
	"net/http"
	"time"
)

// Formats that Parse recognizes.
const (
	FormatRSS  Format = "RSS"
	FormatAtom Format = "ATOM"
	FormatJSON Format = "JSON"
)

// Outcomes that Fetch reports.
const (
	OutcomeUpdated     Outcome = "UPDATED"
	OutcomeNotModified Outcome = "NOT-MODIFIED"
	OutcomeGone        Outcome = "GONE"
)

// Kinds of body that Parse reports when the body is not a feed.
const (
	bodyKindHTML    = "HTML"
	bodyKindJSON    = "JSON"
	bodyKindUnknown = "UNKNOWN"
)

// DefaultMaxResponseSize is the largest feed, in bytes, that Fetch reads unless told otherwise.
const DefaultMaxResponseSize int64 = 1 << 20

// MaxItems is the largest number of items that Actor writes into an outbox.
const MaxItems = 100

// maxParsedItems is the largest number of items that Parse keeps, which leaves room for the
// items that Actor skips
const maxParsedItems = 4 * MaxItems

// maxAuthors is the largest number of authors that Parse keeps for a feed, and for each item
const maxAuthors = 100

// maxHubs is the largest number of WebSub hubs that Parse keeps. Actor writes only the first.
const maxHubs = 10

// maxNamespaces is the largest number of XML namespace prefixes that may be in effect at once.
const maxNamespaces = 200

// maxBaseURLLength is the longest URL, in bytes, that relative links are resolved against.
const maxBaseURLLength = 512

// maxAttributionLength is the longest feed title, home page URL, or icon URL, in bytes, that Actor
// repeats in each item.
const maxAttributionLength = 2048

// maxTTL is the longest refresh interval that Parse reports
const maxTTL = 365 * 24 * time.Hour

// maxImageDimension is the largest width or height, in pixels, that Parse reports. A larger one
// reads as unknown.
const maxImageDimension = 100_000

// maxPlayingTime is the longest playing time that Parse reports. A longer one reads as unknown.
const maxPlayingTime = 1000 * time.Hour

// acceptFeeds is the Accept header that Fetch sends.
const acceptFeeds = "application/feed+json, application/atom+xml, application/rss+xml, application/xml;q=0.9, text/xml;q=0.9, */*;q=0.5"

// defaultUserAgent identifies Fetch when the caller names no User-Agent.
const defaultUserAgent = "Sherlock (https://github.com/EmissarySocial/sherlock)"

// codeNotAFeed is the error code of a body that is not a feed.
const codeNotAFeed = http.StatusUnsupportedMediaType

// contextActivityStreams is the JSON-LD context of every document that Actor writes.
const contextActivityStreams = "https://www.w3.org/ns/activitystreams"

// itemIDLength is the number of hex characters in an item id's fragment.
const itemIDLength = 32

// sniffLength is the number of leading bytes examined to describe a body that is not a feed.
const sniffLength = 1024
