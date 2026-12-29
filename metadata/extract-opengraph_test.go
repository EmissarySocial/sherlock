package metadata

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// openGraph runs the Open Graph extractor over a page with the given markup in its body
func openGraph(t *testing.T, markup string) partial {
	t.Helper()
	return extractOpenGraph(htmlDocument(t, `<html><body>`+markup+`</body></html>`, "https://example.com/page"))
}

// TestExtractOpenGraph_ImageGroup confirms an image's details bind to the image before them, and
// the first value of each is kept
func TestExtractOpenGraph_ImageGroup(t *testing.T) {

	const (
		image      = `<meta property="og:image" content="/a.jpg">`
		details    = `<meta property="og:image:width" content="1200"><meta property="og:image:height" content="630"><meta property="og:image:alt" content="A hound">`
		laterOnes  = `<meta property="og:image:width" content="5"><meta property="og:image:height" content="6"><meta property="og:image:alt" content="A cat">`
		otherImage = `<meta property="og:image" content="/b.jpg">`
	)

	do := func(name string, markup string, expected Thumbnail) {
		t.Run(name, func(t *testing.T) {
			require.Equal(t, expected, openGraph(t, markup).Thumbnail.Object())
		})
	}

	full := Thumbnail{URL: "https://example.com/a.jpg", Width: 1200, Height: 630, Alt: "A hound"}

	do("details after the image", image+details, full)
	do("details before the image", details+image, Thumbnail{URL: "https://example.com/a.jpg"})
	do("a second image", image+details+otherImage+laterOnes, full)
	require.True(t, openGraph(t, details).Thumbnail.IsNull(), "details alone are not an image")
}

// TestExtractOpenGraph_VideoGroup confirms a video's details bind to the video before them, and
// the first value of each is kept
func TestExtractOpenGraph_VideoGroup(t *testing.T) {

	const (
		video     = `<meta property="og:video" content="/player">`
		size      = `<meta property="og:video:width" content="640"><meta property="og:video:height" content="360">`
		laterSize = `<meta property="og:video:width" content="5"><meta property="og:video:height" content="6">`
		fileType  = `<meta property="og:video:type" content="video/mp4">`
		pageType  = `<meta property="og:video:type" content="text/html">`
	)

	do := func(name string, markup string, expected Embed) {
		t.Run(name, func(t *testing.T) {
			require.Equal(t, expected, openGraph(t, markup).Embed.Object())
		})
	}

	const videoURL = "https://example.com/player"

	do("size after the video", video+size, Embed{Mode: EmbedIframe, IframeURL: videoURL, Width: 640, Height: 360})
	do("size before the video", size+video, Embed{Mode: EmbedIframe, IframeURL: videoURL})
	do("a second size", video+size+laterSize, Embed{Mode: EmbedIframe, IframeURL: videoURL, Width: 640, Height: 360})
	do("a file type", video+fileType, Embed{Mode: EmbedStream, StreamURL: videoURL})
	do("a page type", video+pageType, Embed{Mode: EmbedIframe, IframeURL: videoURL})
	do("a file type before the video", fileType+video, Embed{Mode: EmbedIframe, IframeURL: videoURL})
	require.True(t, openGraph(t, size+fileType).Embed.IsNull(), "details alone are not a video")
}

// TestForEachMetaTag confirms only a <meta> element is read, whatever attributes another one has
func TestForEachMetaTag(t *testing.T) {
	require.True(t, openGraph(t, `<div property="og:title" content="Not a title"></div>`).Title.IsNull())
	require.Equal(t, "A Title", openGraph(t, `<meta property="og:title" content="A Title">`).Title.String())
	require.Equal(t, "A Title", openGraph(t, `<meta name="og:title" content="A Title">`).Title.String())
}

// TestParseInt confirms every digit is read, and that the largest dimension is the last one accepted
func TestParseInt(t *testing.T) {
	require.Equal(t, 67890, parseInt("67890"))
	require.Equal(t, 1920, parseInt(" 1920 "))
	require.Equal(t, maxDimension, parseInt("1048576"))
	require.Zero(t, parseInt("1048577"))
	require.Zero(t, parseInt("99999999999999999999"))
	require.Zero(t, parseInt("-1"))
	require.Zero(t, parseInt("12:3"))
	require.Zero(t, parseInt("640px"))
	require.Zero(t, parseInt(""))
}
