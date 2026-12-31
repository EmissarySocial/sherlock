package feed

import (
	"net/http"
	"strings"

	"github.com/benpate/derp"
	"github.com/benpate/redact"
)

// Fallback maps a response body that is a feed onto an actor document with the given id, and
// reports the id that the feed claims for itself, which is empty when it claims none.
func Fallback(body []byte, header http.Header, id string) (map[string]any, string, error) {

	const location = "feed.Fallback"

	parsed, err := Parse(body, id)

	if err != nil {
		return nil, "", derp.Wrap(err, location, "Reading response as a feed", redact.URLString(id))
	}

	// The HTTP Link header may name hubs, and the feed's own URL, that the body does not
	baseURL := linkBase(id)

	for _, hub := range linkHeader(header, "hub", baseURL) {
		parsed.Hubs = appendURL(parsed.Hubs, hub)
	}

	if parsed.SelfURL == "" {
		if links := linkHeader(header, "self", baseURL); len(links) > 0 {
			parsed.SelfURL = links[0]
		}
	}

	return Actor(parsed, id), parsed.SelfURL, nil
}

// linkHeader returns the absolute URLs that an HTTP Link header names for one relation.
func linkHeader(header http.Header, relation string, baseURL string) []string {

	result := make([]string, 0)

	for _, value := range header.Values("Link") {
		for _, link := range strings.Split(value, ",") {

			target, parameters, found := strings.Cut(link, ";")

			if !found {
				continue
			}

			// RULE: The target of a link is written between angle brackets
			target = strings.TrimSpace(target)

			if !strings.HasPrefix(target, "<") || !strings.HasSuffix(target, ">") {
				continue
			}

			if !linkHasRelation(parameters, relation) {
				continue
			}

			result = appendURL(result, resolveURL(target[1:len(target)-1], baseURL))
		}
	}

	return result
}

// linkHasRelation returns TRUE if the parameters of one Link header entry include the relation.
func linkHasRelation(parameters string, relation string) bool {

	for _, parameter := range strings.Split(parameters, ";") {

		name, value, found := strings.Cut(parameter, "=")

		if !found || !strings.EqualFold(strings.TrimSpace(name), "rel") {
			continue
		}

		// One rel parameter may list several relations, separated by spaces
		for _, candidate := range strings.Fields(strings.Trim(strings.TrimSpace(value), `"`)) {
			if strings.EqualFold(candidate, relation) {
				return true
			}
		}
	}

	return false
}
