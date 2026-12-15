package feed

import (
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Response is what one Fetch learned about a feed.
type Response struct {
	Outcome  Outcome     // What the server answered
	FinalURL string      // The URL that answered, after any redirects
	Header   http.Header // The response headers
	Body     []byte      // The feed's bytes. Empty unless the Outcome is OutcomeUpdated.
}

// ETag returns the validator to send as If-None-Match on the next Fetch.
func (response Response) ETag() string {
	return response.Header.Get("ETag")
}

// LastModified returns the validator to send as If-Modified-Since on the next Fetch.
func (response Response) LastModified() string {
	return response.Header.Get("Last-Modified")
}

// MaxAge returns how long the server says this response stays fresh, or zero when it does not say.
func (response Response) MaxAge() time.Duration {

	for _, value := range response.Header.Values("Cache-Control") {
		for _, directive := range strings.Split(value, ",") {

			name, seconds, found := strings.Cut(strings.TrimSpace(directive), "=")

			if !found || !strings.EqualFold(name, "max-age") {
				continue
			}

			number, err := strconv.ParseInt(strings.Trim(seconds, `" `), 10, 32)

			if (err != nil) || (number < 0) {
				return 0
			}

			return time.Duration(number) * time.Second
		}
	}

	return 0
}
