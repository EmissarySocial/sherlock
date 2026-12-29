package feed

import (
	"testing"

	ext "github.com/mmcdole/gofeed/extensions"
	"github.com/stretchr/testify/require"
)

// TestParse_ImageSizeFromMediaThumbnail confirms a YouTube-shaped feed gives its artwork's size
func TestParse_ImageSizeFromMediaThumbnail(t *testing.T) {

	body := []byte(`<?xml version="1.0" encoding="UTF-8"?>
<feed xmlns="http://www.w3.org/2005/Atom" xmlns:media="http://search.yahoo.com/mrss/">
	<title>Channel</title>
	<entry>
		<id>yt:video:abc</id>
		<title>A Video</title>
		<link rel="alternate" href="https://example.com/watch?v=abc"/>
		<media:group>
			<media:thumbnail url="https://example.com/abc.jpg" width="480" height="360"/>
		</media:group>
	</entry>
</feed>`)

	parsed, err := Parse(body, "https://example.com/feeds/videos.xml")
	require.NoError(t, err)
	require.Len(t, parsed.Items, 1)

	item := parsed.Items[0]
	require.Equal(t, "https://example.com/abc.jpg", item.ImageURL)
	require.Equal(t, 480, item.ImageWidth)
	require.Equal(t, 360, item.ImageHeight)

	// The actor's object carries the size, where hannibal reads it
	actor := Actor(parsed, "https://example.com/feeds/videos.xml")
	object := actor["outbox"].(map[string]any)["orderedItems"].([]any)[0].(map[string]any)
	image := object["image"].(map[string]any)

	require.Equal(t, 480, image["width"])
	require.Equal(t, 360, image["height"])
}

// TestParse_ImageSizeFromMediaContent confirms a news feed's image content gives the artwork and
// the attachment their size, with a relative URL resolved before it is compared
func TestParse_ImageSizeFromMediaContent(t *testing.T) {

	body := []byte(`<rss version="2.0" xmlns:media="http://search.yahoo.com/mrss/"><channel>
		<title>News</title><link>https://example.com/</link>
		<item>
			<title>Story</title><link>https://example.com/story</link>
			<media:content url="/images/story.jpg" medium="image" width="1050" height="550"/>
		</item>
	</channel></rss>`)

	parsed, err := Parse(body, "https://example.com/rss")
	require.NoError(t, err)

	item := parsed.Items[0]
	require.Equal(t, "https://example.com/images/story.jpg", item.ImageURL)
	require.Equal(t, 1050, item.ImageWidth)
	require.Equal(t, 550, item.ImageHeight)

	require.Len(t, item.Enclosures, 1)
	require.Equal(t, 1050, item.Enclosures[0].Width)
	require.Equal(t, 550, item.Enclosures[0].Height)

	actor := Actor(parsed, "https://example.com/rss")
	object := actor["outbox"].(map[string]any)["orderedItems"].([]any)[0].(map[string]any)
	attachment := object["attachment"].([]any)[0].(map[string]any)

	require.Equal(t, 1050, attachment["width"])
	require.Equal(t, 550, attachment["height"])
}

// TestParse_ImageSizeFromContent confirms an <img> in the content gives the artwork its size
func TestParse_ImageSizeFromContent(t *testing.T) {

	body := []byte(`<rss version="2.0"><channel><title>Blog</title><link>https://example.com/</link>
		<item><title>Post</title><link>https://example.com/post</link>
		<description><![CDATA[<p>Hello</p><img src="/uploads/photo.jpg" width="800" height="600" alt="">]]></description>
		</item>
	</channel></rss>`)

	parsed, err := Parse(body, "https://example.com/feed")
	require.NoError(t, err)

	item := parsed.Items[0]
	require.Equal(t, "https://example.com/uploads/photo.jpg", item.ImageURL)
	require.Equal(t, 800, item.ImageWidth)
	require.Equal(t, 600, item.ImageHeight)
}

// TestParse_ImageWithoutSize confirms artwork that no element sizes is written with no size
func TestParse_ImageWithoutSize(t *testing.T) {

	body := []byte(`<rss version="2.0" xmlns:itunes="http://www.itunes.com/dtds/podcast-1.0.dtd"><channel>
		<title>Podcast</title>
		<item><title>Episode</title><guid>ep1</guid><itunes:image href="https://example.com/cover.jpg"/></item>
	</channel></rss>`)

	parsed, err := Parse(body, "https://example.com/podcast")
	require.NoError(t, err)

	item := parsed.Items[0]
	require.Equal(t, "https://example.com/cover.jpg", item.ImageURL)
	require.Zero(t, item.ImageWidth)
	require.Zero(t, item.ImageHeight)

	actor := Actor(parsed, "https://example.com/podcast")
	object := actor["outbox"].(map[string]any)["orderedItems"].([]any)[0].(map[string]any)
	require.NotContains(t, object["image"], "width")
	require.NotContains(t, object["image"], "height")
}

func TestHTMLImageSize(t *testing.T) {

	const imageURL = "https://example.com/a.jpg"

	width, height := htmlImageSize(`<div><p><img src="https://example.com/a.jpg" WIDTH="40" height="30"></p></div>`, imageURL)
	require.Equal(t, 40, width)
	require.Equal(t, 30, height)

	// A later <img> of the same image may carry the size that an earlier one leaves out
	width, height = htmlImageSize(`<img src="https://example.com/a.jpg"><img src="https://example.com/a.jpg" width="4" height="3">`, imageURL)
	require.Equal(t, 4, width)
	require.Equal(t, 3, height)

	// Either order works, whichever of the two is read first
	width, height = htmlImageSize(`<img src="https://example.com/a.jpg" width="4" height="3"><img src="https://example.com/a.jpg">`, imageURL)
	require.Equal(t, 4, width)
	require.Equal(t, 3, height)

	// Another element that names the same URL is not an image
	width, height = htmlImageSize(`<img src="https://example.com/b.jpg"><video src="https://example.com/a.jpg" width="40" height="30"></video>`, imageURL)
	require.Zero(t, width)
	require.Zero(t, height)

	// Another image's size is not this image's
	width, height = htmlImageSize(`<img src="https://example.com/b.jpg" width="40" height="30">`, imageURL)
	require.Zero(t, width)
	require.Zero(t, height)

	width, height = htmlImageSize("no images here", imageURL)
	require.Zero(t, width)
	require.Zero(t, height)
}

func TestDimensions(t *testing.T) {

	width, height := dimensions(" 480 ", "360")
	require.Equal(t, 480, width)
	require.Equal(t, 360, height)

	width, height = dimensions("100000", "1")
	require.Equal(t, 100_000, width)
	require.Equal(t, 1, height)

	// Values that say nothing, or say only one side
	for _, pair := range [][2]string{
		{"480", ""}, {"", "360"}, {"0", "360"}, {"-480", "360"}, {"480px", "360"},
		{"48.5", "36"}, {"100001", "360"}, {"99999999999999999999", "360"}, {"auto", "auto"},
	} {
		width, height = dimensions(pair[0], pair[1])
		require.Zero(t, width, "%q", pair)
		require.Zero(t, height, "%q", pair)
	}
}

// TestImageSize_LaterElementHasTheSize confirms an element with no size does not hide a later one that has it
func TestImageSize_LaterElementHasTheSize(t *testing.T) {

	const imageURL = "https://example.com/a.jpg"

	extensions := ext.Extensions{"media": {"thumbnail": {
		{Attrs: map[string]string{"url": imageURL}},
		{Attrs: map[string]string{"url": imageURL, "width": "480", "height": "360"}},
	}}}

	width, height := imageSize(extensions, "", imageURL, "https://example.com/")
	require.Equal(t, 480, width)
	require.Equal(t, 360, height)
}

func TestImageSize_NoImage(t *testing.T) {
	width, height := imageSize(nil, `<img src="" width="4" height="3">`, "", "https://example.com/")
	require.Zero(t, width)
	require.Zero(t, height)
}
