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
