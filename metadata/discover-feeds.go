package metadata

import (
	"mime"
	"slices"
	"strings"

	"golang.org/x/net/html"
)

// discoverFeeds returns every syndication feed that an HTML page advertises with
// <link rel="alternate">, in document order. It follows none of them.
func discoverFeeds(doc *document) []FeedLink {

	if !doc.IsHTML() {
		return nil
	}

	links := findAlternateLinks(doc.Root, doc.FinalURL, isFeed)

	if len(links) == 0 {
		return nil
	}

	return links
}

// discoverHubs returns the WebSub hubs that a page names, with <link rel="hub"> or in its
// HTTP Link header.
func discoverHubs(doc *document) []string {

	result := make([]string, 0)

	// add appends a hub unless it is unusable or already listed
	add := func(href string) {
		if hubURL := normalizeURL(href, doc.FinalURL); (hubURL != "") && !slices.Contains(result, hubURL) {
			result = append(result, hubURL)
		}
	}

	if doc.IsHTML() {
		walkHTML(doc.Root, func(node *html.Node) {
			if (node.Data == "link") && hasRelation(attributeValue(node, "rel"), "hub") {
				add(attributeValue(node, "href"))
			}
		})
	}

	for _, href := range linkHeaderTargets(doc.Header.Values("Link"), "hub") {
		add(href)
	}

	if len(result) == 0 {
		return nil
	}

	return result
}

// isFeed returns TRUE if a MIME type names RSS, Atom, or JSON Feed.
func isFeed(value string) bool {

	mediaType, _, err := mime.ParseMediaType(value)

	if err != nil {
		return false
	}

	switch mediaType {
	case contentTypeRSS, contentTypeAtom, contentTypeJSONFeed:
		return true
	}

	return false
}

// linkHeaderTargets returns the targets that HTTP Link header values name for one relation.
func linkHeaderTargets(values []string, relation string) []string {

	result := make([]string, 0)

	for _, value := range values {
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

			if linkHeaderHasRelation(parameters, relation) {
				result = append(result, target[1:len(target)-1])
			}
		}
	}

	return result
}

// linkHeaderHasRelation returns TRUE if the parameters of one Link header entry include the relation.
func linkHeaderHasRelation(parameters string, relation string) bool {

	for _, parameter := range strings.Split(parameters, ";") {

		name, value, found := strings.Cut(parameter, "=")

		if !found || !strings.EqualFold(strings.TrimSpace(name), "rel") {
			continue
		}

		if hasRelation(strings.Trim(strings.TrimSpace(value), `"`), relation) {
			return true
		}
	}

	return false
}
