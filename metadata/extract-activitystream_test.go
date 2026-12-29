package metadata

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestActivityStreamImage confirms each shape that ActivityStreams allows for an image
func TestActivityStreamImage(t *testing.T) {

	const base = "https://example.com/notes/1"

	do := func(name string, value any, expected Thumbnail) {
		t.Run(name, func(t *testing.T) {
			result := activityStreamImage(value, base)
			require.True(t, result.IsPresent())
			require.Equal(t, expected, result.Object())
		})
	}

	object := map[string]any{"url": "/a.jpg", "width": float64(640), "height": float64(480), "name": "A &amp; B"}
	full := Thumbnail{URL: "https://example.com/a.jpg", Width: 640, Height: 480, Alt: "A & B"}

	do("string", "/a.jpg", Thumbnail{URL: "https://example.com/a.jpg"})
	do("object", object, full)
	do("link", map[string]any{"href": "/a.jpg"}, Thumbnail{URL: "https://example.com/a.jpg"})
	do("first usable item of an array", []any{"javascript:alert(1)", object, "/b.jpg"}, full)

	// Values that name no image
	for _, value := range []any{nil, "", "javascript:alert(1)", map[string]any{}, []any{}, 42} {
		require.True(t, activityStreamImage(value, base).IsNull(), "%v", value)
	}
}

// TestActivityStreamAuthors confirms an author needs a name, alone or in an array
func TestActivityStreamAuthors(t *testing.T) {

	const base = "https://example.com/notes/1"

	holmes := map[string]any{"name": "Sherlock", "url": "/holmes"}
	watson := map[string]any{"preferredUsername": "watson", "id": "https://example.com/watson"}

	require.Equal(t, []Author{
		{Name: "Sherlock", URL: "https://example.com/holmes"},
		{Name: "watson", URL: "https://example.com/watson"},
	}, activityStreamAuthors([]any{holmes, "https://example.com/mycroft", watson}, base))

	require.Nil(t, activityStreamAuthors("https://example.com/mycroft", base))
	require.Nil(t, activityStreamAuthors([]any{"https://example.com/mycroft"}, base))
	require.Nil(t, activityStreamAuthors(map[string]any{"url": "/holmes"}, base))
}
