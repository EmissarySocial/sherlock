package feed

import (
	"testing"
	"time"

	"github.com/mmcdole/gofeed"
	ext "github.com/mmcdole/gofeed/extensions"
	"github.com/stretchr/testify/require"
)

func TestPlayingTime(t *testing.T) {
	require.Equal(t, 90*time.Second, playingTime("90"))
	require.Equal(t, 90*time.Second, playingTime("1:30"))
	require.Equal(t, time.Hour+time.Minute+time.Second, playingTime("01:01:01"))
	require.Equal(t, 5*time.Second, playingTime(" 5 "))

	// Values that say nothing
	require.Zero(t, playingTime(""))
	require.Zero(t, playingTime("soon"))
	require.Zero(t, playingTime("-5"))
	require.Zero(t, playingTime("1:2:3:4"))
	require.Zero(t, playingTime("1::3"))
	require.Zero(t, playingTime("99999999999999999999"))
	require.Zero(t, playingTime("1.5"))

	// A playing time that would overflow when multiplied, or is longer than any recording
	require.Zero(t, playingTime("2147483647:59:59"))
	require.Zero(t, playingTime("1000:00:01"))
	require.Equal(t, maxPlayingTime, playingTime("1000:00:00"))
}

func TestCategories(t *testing.T) {
	require.Equal(t, []string{"Go", "News"}, categories([]string{" Go ", "go", "", "<b>News</b>", "GO"}))
	require.Empty(t, categories(nil))
}

func TestEnclosures(t *testing.T) {

	parsed := &gofeed.Item{
		Enclosures: []*gofeed.Enclosure{
			nil,
			{URL: "https://example.com/a.mp3", Type: " Audio/MPEG ", Length: "100"},
			{URL: "https://example.com/a.mp3", Type: "audio/mpeg", Length: "100"},
			{URL: "/relative.mp4", Type: "video/mp4", Length: "not a number"},
			{URL: "javascript:alert(1)", Type: "audio/mpeg"},
			{URL: "https://example.com/neg.mp3", Length: "-1"},
		},
		Extensions: ext.Extensions{"media": {
			"content": {{Attrs: map[string]string{"url": "https://example.com/direct.mp4", "medium": "video"}}},
			"group":   {{Children: map[string][]ext.Extension{"content": {{Attrs: map[string]string{"url": "https://example.com/grouped.ogg", "medium": "audio", "fileSize": "7"}}}}}},
		}},
	}

	require.Equal(t, []Enclosure{
		{URL: "https://example.com/a.mp3", MediaType: "audio/mpeg", Length: 100},
		{URL: "https://example.com/relative.mp4", MediaType: "video/mp4"},
		{URL: "https://example.com/neg.mp3"},
		{URL: "https://example.com/direct.mp4", MediaType: "video/*"},
		{URL: "https://example.com/grouped.ogg", MediaType: "audio/*", Length: 7},
	}, enclosures(parsed, "https://example.com/"))
}

func TestMediaContentType(t *testing.T) {
	require.Equal(t, "video/mp4", mediaContentType(ext.Extension{Attrs: map[string]string{"type": "video/mp4", "medium": "audio"}}))
	require.Equal(t, "image/*", mediaContentType(ext.Extension{Attrs: map[string]string{"medium": "Image"}}))
	require.Equal(t, "", mediaContentType(ext.Extension{Attrs: map[string]string{"medium": "document"}}))
	require.Equal(t, "", mediaContentType(ext.Extension{}), "nil attributes read as empty")
}

// TestMediaDuration confirms content with no playing time does not hide a later one that has it
func TestMediaDuration(t *testing.T) {

	extensions := ext.Extensions{"media": {"content": {
		{Attrs: map[string]string{"url": "https://example.com/poster.jpg"}},
		{Attrs: map[string]string{"url": "https://example.com/a.mp4", "duration": "90"}},
		{Attrs: map[string]string{"url": "https://example.com/b.mp4", "duration": "30"}},
	}}}

	require.Equal(t, 90*time.Second, mediaDuration(extensions))
}

func TestMediaHelpers_NilExtensions(t *testing.T) {
	require.Empty(t, mediaElements(nil, "content"))
	require.Empty(t, mediaThumbnail(nil))
	require.Zero(t, mediaDuration(nil))
}

func TestNewItem_Empty(t *testing.T) {

	item := newItem(&gofeed.Item{}, "https://example.com/")

	require.Empty(t, item.GUID)
	require.Empty(t, item.URL)
	require.Empty(t, item.ContentHTML)
	require.True(t, item.Published.IsZero())
	require.Empty(t, item.Enclosures)
}

func TestNewItem_MediaDescription(t *testing.T) {

	parsed := &gofeed.Item{
		Title: "A Video",
		Extensions: ext.Extensions{"media": {
			"group": {{Children: map[string][]ext.Extension{
				"description": {{Value: "Watch live:\nhttps://example.com\n\n#tag"}},
				"content":     {{Attrs: map[string]string{"url": "https://example.com/v/abc?version=3", "type": "application/x-shockwave-flash"}}},
				"thumbnail":   {{Attrs: map[string]string{"url": "https://example.com/abc.jpg"}}},
			}}},
		}},
	}

	item := newItem(parsed, "https://example.com/feed.xml")

	require.Equal(t, "Watch live: https://example.com #tag", item.Summary, "a Media RSS description is the summary when there is no other")
	require.Empty(t, item.Enclosures, "a Flash player is not media anyone can play")
	require.Equal(t, "https://example.com/abc.jpg", item.ImageURL)
}

func TestNewItem_DescriptionOutranksMedia(t *testing.T) {

	parsed := &gofeed.Item{
		Description: "The feed's own summary",
		Extensions: ext.Extensions{"media": {
			"description": {{Value: "The media description"}},
		}},
	}

	require.Equal(t, "The feed's own summary", newItem(parsed, "https://example.com/").Summary)
}

func TestIsFlash(t *testing.T) {
	require.True(t, isFlash("application/x-shockwave-flash"))
	require.True(t, isFlash(" Application/X-Shockwave-Flash "))
	require.False(t, isFlash("video/mp4"))
	require.False(t, isFlash(""))
}
