package metadata

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// twitterCard runs the Twitter extractor over a page with the given markup in its head
func twitterCard(t *testing.T, markup string) partial {
	t.Helper()
	return extractTwitter(htmlDocument(t, `<html><head>`+markup+`</head></html>`, "https://example.com/page"))
}

// TestExtractTwitter_Card confirms the first card type decides the kind
func TestExtractTwitter_Card(t *testing.T) {

	const (
		summary = `<meta name="twitter:card" content="summary">`
		app     = `<meta name="twitter:card" content="app">`
	)

	require.Equal(t, KindArticle, twitterCard(t, summary).Kind.Object())
	require.Equal(t, KindArticle, twitterCard(t, summary+app).Kind.Object())
	require.Equal(t, KindWebsite, twitterCard(t, app+summary).Kind.Object())
	require.True(t, twitterCard(t, ``).Kind.IsNull())
}

// TestExtractTwitter_Player confirms a player's size binds to the player before it, and that a
// stream is used only when there is no player
func TestExtractTwitter_Player(t *testing.T) {

	const (
		player      = `<meta name="twitter:player" content="/player">`
		size        = `<meta name="twitter:player:width" content="640"><meta name="twitter:player:height" content="360">`
		laterSize   = `<meta name="twitter:player:width" content="5"><meta name="twitter:player:height" content="6">`
		stream      = `<meta name="twitter:player:stream" content="/movie.mp4">`
		laterStream = `<meta name="twitter:player:stream" content="/other.mp4">`
	)

	do := func(name string, markup string, expected Embed) {
		t.Run(name, func(t *testing.T) {
			require.Equal(t, expected, twitterCard(t, markup).Embed.Object())
		})
	}

	iframe := Embed{Mode: EmbedIframe, IframeURL: "https://example.com/player"}
	sized := Embed{Mode: EmbedIframe, IframeURL: "https://example.com/player", Width: 640, Height: 360}
	file := Embed{Mode: EmbedStream, StreamURL: "https://example.com/movie.mp4"}

	do("size after the player", player+size, sized)
	do("size before the player", size+player, iframe)
	do("a second size", player+size+laterSize, sized)
	do("a stream alone", stream, file)
	do("a second stream", stream+laterStream, file)
	do("a stream and a player", stream+player, iframe)
	require.True(t, twitterCard(t, size).Embed.IsNull(), "a size alone is not a player")
}

// TestTwitterKind confirms how a card type and an embed combine into a kind
func TestTwitterKind(t *testing.T) {

	embed := &Embed{Mode: EmbedIframe}

	require.True(t, twitterKind("", nil).IsNull())
	require.Equal(t, KindVideo, twitterKind("", embed).Object())
	require.Equal(t, KindVideo, twitterKind("summary", embed).Object())
	require.Equal(t, KindVideo, twitterKind("player", nil).Object())
	require.Equal(t, KindArticle, twitterKind("summary", nil).Object())
	require.Equal(t, KindArticle, twitterKind("summary_large_image", nil).Object())
	require.Equal(t, KindWebsite, twitterKind("app", nil).Object())
}
