package metadata

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestExtractHTML_Language confirms the page's own language is read
func TestExtractHTML_Language(t *testing.T) {
	result := extractHTML(htmlDocument(t, `<html lang="en_GB"><head></head></html>`, "https://example.com/"))
	require.Equal(t, "en-GB", result.Language.String())

	result = extractHTML(htmlDocument(t, `<html><head></head></html>`, "https://example.com/"))
	require.True(t, result.Language.IsNull())
}

// TestExtractHTML_IconRank confirms which of several icons is chosen
func TestExtractHTML_IconRank(t *testing.T) {

	do := func(name string, links string, expected string) {
		t.Run(name, func(t *testing.T) {
			result := extractHTML(htmlDocument(t, `<html><head>`+links+`</head></html>`, "https://example.com/"))
			require.Equal(t, expected, result.Provider.Object().IconURL)
		})
	}

	const (
		small      = `<link rel="icon" sizes="16x16" href="/small.png">`
		large      = `<link rel="icon" sizes="512x512" href="/large.png">`
		plain      = `<link rel="icon" href="/plain.png">`
		otherPlain = `<link rel="shortcut icon" href="/other.png">`
		touch      = `<link rel="apple-touch-icon" sizes="57x57" href="/touch.png">`
		largeTouch = `<link rel="apple-touch-icon" sizes="180x180" href="/large-touch.png">`
	)

	do("none", ``, "")
	do("no size", plain, "https://example.com/plain.png")
	do("the last of two equals", plain+otherPlain, "https://example.com/other.png")
	do("larger first", large+small, "https://example.com/large.png")
	do("larger last", small+large, "https://example.com/large.png")
	do("a touch icon outranks a larger icon", large+touch+small, "https://example.com/touch.png")
	do("the larger touch icon", largeTouch+touch, "https://example.com/large-touch.png")
	do("the larger touch icon, last", touch+largeTouch, "https://example.com/large-touch.png")
}

// TestStripTitleSuffix confirms only the last segment of a title is removed, and never all of it
func TestStripTitleSuffix(t *testing.T) {
	require.Equal(t, "A | B", stripTitleSuffix("A | B | Site"))
	require.Equal(t, "Story", stripTitleSuffix("Story – Site"))
	require.Equal(t, "Story", stripTitleSuffix("Story"))
	require.Equal(t, " | Site", stripTitleSuffix(" | Site"), "a title is never reduced to nothing")
}

// TestSiteRootURL confirms a site root needs both a scheme and a host
func TestSiteRootURL(t *testing.T) {
	require.Equal(t, "https://example.com", siteRootURL("https://example.com/a?b=c#d"))
	require.Empty(t, siteRootURL("//example.com/a"))
	require.Empty(t, siteRootURL("mailto:holmes@example.com"))
	require.Empty(t, siteRootURL("/a"))
	require.Empty(t, siteRootURL("://"))
}
