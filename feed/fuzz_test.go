package feed

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// FuzzParse checks that no body can make Parse panic, and that every feed it accepts maps
// onto an actor whose item ids are fragments of that actor.
func FuzzParse(f *testing.F) {

	for _, name := range []string{
		"rss2.xml", "rss091.xml", "rss10.xml", "atom.xml", "atom03.xml", "jsonfeed11.json",
		"jsonfeed10.json", "podcast.xml", "latin1.xml", "utf8bom.xml", "utf16.xml", "page.html",
	} {
		f.Add(fixture(f, name))
	}

	f.Add([]byte(""))
	f.Add([]byte("{"))
	f.Add([]byte(`{"version":"https://jsonfeed.org/version/1.1","items":[null]}`))
	f.Add([]byte("<rss><channel><item><link>http://[::1</link></item></channel></rss>"))
	f.Add([]byte{0xFF, 0xFE, 0x3C})
	f.Add([]byte(`<?xml version="1.0" encoding="iso-2022-jp"?><feed xmlns:x="u" xml:base="https://example.com/"><entry xml:base="a/"><link href="b"/></entry></feed>`))

	const actorID = "https://fuzz.example/feed"

	f.Fuzz(func(t *testing.T, body []byte) {

		parsed, err := Parse(body, actorID)

		// Property: an error XOR a usable result
		if err != nil {
			if len(parsed.Items) != 0 {
				t.Fatalf("an error came back with %d items", len(parsed.Items))
			}
			return
		}

		requireUsableItems(t, parsed.Items)

		actor := Actor(parsed, actorID)

		// Property: the actor is storable as JSON
		if _, err := json.Marshal(actor); err != nil {
			t.Fatalf("actor does not marshal: %v", err)
		}

		requireOwnItemIDs(t, actor, actorID)
	})
}

// requireUsableItems fails unless every item has a usable link and usable image sizes
func requireUsableItems(t *testing.T, items []Item) {
	t.Helper()

	// Property: every link that survives is an absolute web link
	for _, item := range items {
		if (item.URL != "") && !strings.HasPrefix(item.URL, "http://") && !strings.HasPrefix(item.URL, "https://") {
			t.Fatalf("item link %q is not a web link", item.URL)
		}

		// Property: an image's size is both sides or neither, and only for an image
		requireUsableSize(t, item.ImageWidth, item.ImageHeight)

		if (item.ImageURL == "") && (item.ImageWidth != 0) {
			t.Fatal("an item without an image has an image size")
		}

		for _, enclosure := range item.Enclosures {
			requireUsableSize(t, enclosure.Width, enclosure.Height)
		}
	}
}

// requireOwnItemIDs fails unless the id of every item in an actor's outbox is a fragment of the actor's id
func requireOwnItemIDs(t *testing.T, actor map[string]any, actorID string) {
	t.Helper()

	outbox, ok := actor["outbox"].(map[string]any)

	if !ok {
		t.Fatal("actor has no outbox")
	}

	items, ok := outbox["orderedItems"].([]any)

	if !ok {
		t.Fatal("outbox has no items")
	}

	// Property: a feed controls only the fragment of its items' ids
	for _, item := range items {

		object, ok := item.(map[string]any)

		if !ok {
			t.Fatal("item is not an object")
		}

		if id, ok := object["id"].(string); !ok || !strings.HasPrefix(id, actorID+"#") {
			t.Fatalf("item id %q is not a fragment of its actor", id)
		}
	}
}

// requireUsableSize fails unless a width and height are both zero, or both within the size limit
func requireUsableSize(t *testing.T, width int, height int) {
	t.Helper()

	if (width == 0) && (height == 0) {
		return
	}

	if (width < 1) || (height < 1) || (width > maxImageDimension) || (height > maxImageDimension) {
		t.Fatalf("size %d x %d is not usable", width, height)
	}
}

// FuzzLinkHeader checks that no Link header can make linkHeader panic or return a link that
// is not an absolute web link.
func FuzzLinkHeader(f *testing.F) {

	f.Add(`<https://hub.example/>; rel="hub"`)
	f.Add(`</hub>; rel=hub, <x>; rel="self hub"`)
	f.Add(`<>;rel=`)
	f.Add(`;;;,,,===<<>>`)

	f.Fuzz(func(t *testing.T, value string) {

		header := http.Header{}
		header.Add("Link", value)

		for _, link := range linkHeader(header, "hub", "https://fuzz.example/") {
			if !strings.HasPrefix(link, "http://") && !strings.HasPrefix(link, "https://") {
				t.Fatalf("link %q is not a web link", link)
			}
		}
	})
}
