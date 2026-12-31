package feed

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const testActorID = "https://blog.example/feed.xml"

// outboxItems returns the items of an actor's outbox as maps.
func outboxItems(t *testing.T, actor map[string]any) []map[string]any {
	t.Helper()

	outbox, ok := actor["outbox"].(map[string]any)
	require.True(t, ok, "the outbox is embedded")

	items, ok := outbox["orderedItems"].([]any)
	require.True(t, ok)
	require.Equal(t, len(items), outbox["totalItems"])

	result := make([]map[string]any, 0, len(items))

	for _, item := range items {
		typed, ok := item.(map[string]any)
		require.True(t, ok)
		result = append(result, typed)
	}

	return result
}

func TestActor_RSS2(t *testing.T) {

	feed := mustParse(t, "rss2.xml", testActorID)
	actor := Actor(feed, testActorID)

	require.Equal(t, contextActivityStreams, actor["@context"])
	require.Equal(t, testActorID, actor["id"])
	require.Equal(t, "Service", actor["type"])
	require.Equal(t, "Example & Co. Blog", actor["name"])
	require.Equal(t, "Notes from Example", actor["summary"])
	require.Equal(t, "https://blog.example/", actor["url"])
	require.Equal(t, map[string]any{"type": "Image", "url": "https://blog.example/images/logo.png"}, actor["icon"])
	require.Equal(t, map[string]any{"websub": "https://hub.example/"}, actor["endpoints"])
	require.NotContains(t, actor, "inbox", "a feed cannot receive")
	require.NotContains(t, actor, "publicKey", "a feed has no keys")

	items := outboxItems(t, actor)
	require.Len(t, items, 3, "the item with nothing to identify it is skipped")

	first := items[0]
	require.Equal(t, "Article", first["type"])
	require.Equal(t, "https://blog.example/posts/first", first["url"])
	require.Equal(t, "First post", first["name"])
	require.Equal(t, "A short summary.", first["summary"])
	require.Equal(t, "2026-11-01T08:30:00Z", first["published"], "dates are RFC 3339 strings")
	require.NotContains(t, first, "updated")
	require.NotContains(t, first, "inReplyTo")
	require.NotContains(t, first, "context")
	require.Equal(t, []any{
		map[string]any{"type": "Hashtag", "name": "#WorldNews"},
		map[string]any{"type": "Hashtag", "name": "#go"},
	}, first["tag"])

	attributedTo, ok := first["attributedTo"].(map[string]any)
	require.True(t, ok, "attributedTo is an embedded object")
	require.Equal(t, testActorID, attributedTo["id"])
	require.Equal(t, "Example & Co. Blog", attributedTo["name"])
	require.Equal(t, "https://blog.example/", attributedTo["url"])

	undated := items[1]
	require.NotContains(t, undated, "published", "a missing date stays missing")
}

func TestActor_ItemIDsAreMintedFromTheActorID(t *testing.T) {

	feed := Feed{Items: []Item{
		{GUID: "https://victim.example/posts/1", URL: "https://victim.example/posts/1", Title: "Spoof"},
		{URL: "https://blog.example/2", Title: "By link"},
		{Title: "By title", Published: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)},
	}}

	items := outboxItems(t, Actor(feed, testActorID))
	require.Len(t, items, 3)

	seen := map[string]bool{}

	for _, item := range items {
		id, ok := item["id"].(string)
		require.True(t, ok)

		prefix, fragment, found := strings.Cut(id, "#")
		require.True(t, found)
		require.Equal(t, testActorID, prefix, "every item id is a fragment of its own feed")
		require.Len(t, fragment, itemIDLength)
		require.False(t, seen[id], "ids are distinct")
		seen[id] = true
	}

	// The same item mints the same id on every read
	again := outboxItems(t, Actor(feed, testActorID))
	require.Equal(t, items[0]["id"], again[0]["id"])

	// And a different id under a different actor
	other := outboxItems(t, Actor(feed, "https://other.example/feed"))
	require.NotEqual(t, items[0]["id"], other[0]["id"])
}

func TestActor_SkipsRepeatsAndUnidentifiedItems(t *testing.T) {

	feed := Feed{Items: []Item{
		{GUID: "same", Title: "one"},
		{GUID: "same", Title: "two"},
		{Summary: "nothing identifies this"},
	}}

	items := outboxItems(t, Actor(feed, testActorID))
	require.Len(t, items, 1)
	require.Equal(t, "one", items[0]["name"])
}

func TestActor_CapsItems(t *testing.T) {

	feed := Feed{}

	for index := range MaxItems + 25 {
		feed.Items = append(feed.Items, Item{GUID: "guid-" + string(rune('a'+index%26)) + "-" + time.Duration(index).String()})
	}

	items := outboxItems(t, Actor(feed, testActorID))
	require.Len(t, items, MaxItems)
}

func TestActor_EmptyFeed(t *testing.T) {

	actor := Actor(Feed{}, testActorID)

	require.Equal(t, testActorID, actor["id"])
	require.NotContains(t, actor, "name")
	require.NotContains(t, actor, "icon")
	require.NotContains(t, actor, "endpoints")
	require.Empty(t, outboxItems(t, actor))
}

func TestActor_PodcastEpisode(t *testing.T) {

	feed := mustParse(t, "podcast.xml", "https://pod.example/feed")
	items := outboxItems(t, Actor(feed, "https://pod.example/feed"))
	require.Len(t, items, 1)

	episode := items[0]
	require.Equal(t, "PT3723S", episode["duration"])
	require.Equal(t, map[string]any{"type": "Image", "url": "https://pod.example/ep1.jpg"}, episode["image"])
	require.Equal(t, []any{
		map[string]any{"type": "Document", "url": "https://cdn.pod.example/ep1.mp3", "mediaType": "audio/mpeg"},
	}, episode["attachment"])
	require.NotContains(t, episode, "url", "an episode with no link has no url")
}

func TestActor_ResultIsJSONAndSharesNothing(t *testing.T) {

	feed := mustParse(t, "rss2.xml", testActorID)

	first := Actor(feed, testActorID)
	second := Actor(feed, testActorID)

	// The map must survive a JSON round trip, which is how it is stored
	encoded, err := json.Marshal(first)
	require.NoError(t, err)
	require.Contains(t, string(encoded), `"orderedItems"`)

	// Writing into one result must not reach the other, or the Feed
	first["name"] = "changed"
	outboxItems(t, first)[0]["name"] = "changed"
	attributedTo, ok := outboxItems(t, first)[0]["attributedTo"].(map[string]any)
	require.True(t, ok)
	attributedTo["name"] = "changed"

	require.Equal(t, "Example & Co. Blog", second["name"])
	require.Equal(t, "First post", outboxItems(t, second)[0]["name"])
	require.Equal(t, "Example & Co. Blog", feed.Title)

	secondAttribution, ok := outboxItems(t, second)[0]["attributedTo"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "Example & Co. Blog", secondAttribution["name"])
}

func TestHashtagName(t *testing.T) {
	require.Equal(t, "WorldNews", hashtagName("World News"))
	require.Equal(t, "go_lang", hashtagName("go_lang"))
	require.Equal(t, "Café", hashtagName("Café!"))
	require.Equal(t, "", hashtagName("#!?"))
	require.Equal(t, "", hashtagName(""))
}

func TestHashtags_SkipsEmptyNames(t *testing.T) {
	require.Equal(t, []any{map[string]any{"type": "Hashtag", "name": "#a"}}, hashtags([]string{"!!!", "a"}))
	require.Empty(t, hashtags(nil))
}

func TestItemKey(t *testing.T) {
	require.Equal(t, "guid", itemKey(Item{GUID: "guid", URL: "https://example.com/"}))
	require.Equal(t, "https://example.com/", itemKey(Item{URL: "https://example.com/"}))
	require.Equal(t, "title\n", itemKey(Item{Title: "title"}))
	require.Equal(t, "", itemKey(Item{Summary: "only a summary"}))
}

func TestFormatTime(t *testing.T) {
	require.Equal(t, "", formatTime(time.Time{}))
	zone := time.FixedZone("east", 3600)
	require.Equal(t, "2026-01-02T02:04:05Z", formatTime(time.Date(2026, 1, 2, 3, 4, 5, 0, zone)))
}

// TestActor_ItemsCarryTheFeedsIcon confirms each item's embedded author has the feed's icon, when it has one
func TestActor_ItemsCarryTheFeedsIcon(t *testing.T) {

	const iconURL = "https://blog.example/icon.png"

	attributedTo := attribution(Feed{IconURL: iconURL}, testActorID)
	require.Equal(t, map[string]any{"type": "Image", "url": iconURL}, attributedTo["icon"])
	require.NotContains(t, attribution(Feed{}, testActorID), "icon")
}

// TestItemObject_LeavesOutWhatIsMissing confirms an item writes no empty value for what it lacks
func TestItemObject_LeavesOutWhatIsMissing(t *testing.T) {

	object := itemObject(Item{Title: "Bare"}, "id", nil)

	for _, key := range []string{"url", "summary", "content", "published", "updated", "image", "duration", "attachment", "tag"} {
		require.NotContains(t, object, key)
	}
}

// TestSetDimensions confirms a size is written only when both sides are at least one pixel
func TestSetDimensions(t *testing.T) {

	object := map[string]any{}
	setDimensions(object, 1, 1)
	require.Equal(t, map[string]any{"width": 1, "height": 1}, object)

	for _, size := range [][2]int{{0, 1}, {1, 0}, {0, 0}, {-1, 1}, {1, -1}} {
		object = map[string]any{}
		setDimensions(object, size[0], size[1])
		require.Empty(t, object, "%v", size)
	}
}

func TestActor_ItemsDoNotRepeatLongValues(t *testing.T) {

	long := strings.Repeat("x", 100_000)
	feed := Feed{Title: long, HomeURL: "https://example.com/" + long, IconURL: "https://example.com/i/" + long}

	for index := range MaxItems {
		feed.Items = append(feed.Items, Item{GUID: strconv.Itoa(index)})
	}

	actor := Actor(feed, testActorID)

	// The actor has each value whole, once
	require.Equal(t, feed.Title, actor["name"])
	require.Equal(t, feed.HomeURL, actor["url"])
	require.Equal(t, imageObject(feed.IconURL), actor["icon"])

	// Each item has a short title, and no long URL
	expected := map[string]any{"id": testActorID, "type": "Service", "name": long[:maxAttributionLength]}

	for _, item := range outboxItems(t, actor) {
		require.Equal(t, expected, item["attributedTo"])
	}

	document, err := json.Marshal(actor)
	require.NoError(t, err)
	require.Less(t, len(document), 1<<20)
}

func TestTruncate(t *testing.T) {
	require.Equal(t, "", truncate("", 3))
	require.Equal(t, "abc", truncate("abc", 3))
	require.Equal(t, "abc", truncate("abcd", 3))
	require.Equal(t, "é", truncate("éé", 3), "a character is not split")
	require.Equal(t, "", truncate("日本", 2))
	require.Equal(t, "", truncate("\x80\x80\x80", 1), "broken UTF-8")
	require.Equal(t, "", truncate("abc", 0))
}
