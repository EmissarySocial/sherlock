package feed

import "net/http"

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

// acceptFeeds is the Accept header that Fetch sends.
const acceptFeeds = "application/feed+json, application/atom+xml, application/rss+xml, application/xml;q=0.9, text/xml;q=0.9, */*;q=0.5"

// defaultUserAgent identifies Fetch when the caller names no User-Agent.
const defaultUserAgent = "Sherlock (https://github.com/benpate/sherlock)"

// codeNotAFeed is the error code of a body that is not a feed.
const codeNotAFeed = http.StatusUnsupportedMediaType

// contextActivityStreams is the JSON-LD context of every document that Actor writes.
const contextActivityStreams = "https://www.w3.org/ns/activitystreams"

// itemIDLength is the number of hex characters in an item id's fragment.
const itemIDLength = 32

// sniffLength is the number of leading bytes examined to describe a body that is not a feed.
const sniffLength = 1024
