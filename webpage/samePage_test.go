package webpage

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSamePage(t *testing.T) {

	require.True(t, samePage("https://example.com/channel", "http://example.com/channel/"), "scheme and trailing slash are ignored")
	require.True(t, samePage("https://EXAMPLE.com", "https://example.com/"), "host case is ignored, and an empty path is the root")
	require.True(t, samePage("https://example.com/a#top", "https://example.com/a"), "a fragment is ignored")
	require.True(t, samePage("https://example.com/a?b=1", "https://example.com/a?b=1"))

	require.False(t, samePage("https://example.com/a?b=1", "https://example.com/a?b=2"), "the query matters")
	require.False(t, samePage("https://www.example.com/", "https://example.com/"), "www is another host")
	require.False(t, samePage("https://example.com:8443/", "https://example.com/"), "the port matters")
	require.False(t, samePage("https://example.com/a", "https://example.com/A"), "the path is case-sensitive")
	require.False(t, samePage("", "https://example.com/"))
	require.False(t, samePage("ftp://example.com/", "ftp://example.com/"))
	require.False(t, samePage("/relative", "/relative"))
}

func FuzzSamePage(f *testing.F) {

	f.Add("https://example.com/a", "http://example.com/a/")
	f.Add("https://example.com/a?b=1#c", "https://EXAMPLE.com/a?b=1")
	f.Add("", "%")

	f.Fuzz(func(t *testing.T, first string, second string) {

		// RULE: The comparison is symmetric
		require.Equal(t, samePage(first, second), samePage(second, first))

		// RULE: A usable page address names itself
		if _, ok := pageURL(first); ok {
			require.True(t, samePage(first, first))
		}
	})
}
