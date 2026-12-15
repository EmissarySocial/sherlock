package activitypub

import "net/http"

// FallbackFunc maps a successful response that is not ActivityPub onto a document with the
// given id, and reports the id the body claims for itself, or declines with an error.
type FallbackFunc func(body []byte, header http.Header, id string) (document map[string]any, claimedID string, err error)
