package feed

// Request names the feed that Fetch reads, and the validators from the last time it was read.
type Request struct {
	URL          string // The feed's URL
	ETag         string // ETag from the previous response, or empty
	LastModified string // Last-Modified from the previous response, or empty
}
