package feed

import (
	"strconv"
	"strings"

	ext "github.com/mmcdole/gofeed/extensions"
	xhtml "golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// imageSize returns the width and height that an item gives for its image, from the Media RSS
// element or the <img> in its content that names the same URL, or zeros when neither does.
func imageSize(extensions ext.Extensions, contentHTML string, imageURL string, baseURL string) (int, int) {

	if imageURL == "" {
		return 0, 0
	}

	// Media RSS writes a size on thumbnails and on image content
	for _, name := range []string{"thumbnail", "content"} {
		for _, element := range mediaElements(extensions, name) {

			if resolveURL(element.Attrs["url"], baseURL) != imageURL {
				continue
			}

			if width, height := dimensions(element.Attrs["width"], element.Attrs["height"]); width > 0 {
				return width, height
			}
		}
	}

	// An <img> in the content often carries its size, and its src is already absolute
	return htmlImageSize(contentHTML, imageURL)
}

// htmlImageSize returns the width and height of the first <img> in an HTML fragment whose src is
// imageURL and whose size is usable, or zeros when there is none.
func htmlImageSize(fragment string, imageURL string) (int, int) {

	if !strings.Contains(fragment, "<img") {
		return 0, 0
	}

	container := &xhtml.Node{Type: xhtml.ElementNode, DataAtom: atom.Div, Data: "div"}
	nodes, err := xhtml.ParseFragment(strings.NewReader(fragment), container)

	if err != nil {
		return 0, 0
	}

	// The tree is walked with an explicit stack, so deep nesting cannot exhaust the call stack
	for stack := nodes; len(stack) > 0; {

		node := stack[len(stack)-1]
		stack = stack[:len(stack)-1]

		if node == nil {
			continue
		}

		if (node.Type == xhtml.ElementNode) && (node.DataAtom == atom.Img) && (attributeValue(node, "src") == imageURL) {
			if width, height := dimensions(attributeValue(node, "width"), attributeValue(node, "height")); width > 0 {
				return width, height
			}
		}

		for child := node.FirstChild; child != nil; child = child.NextSibling {
			stack = append(stack, child)
		}
	}

	return 0, 0
}

// attributeValue returns the value of a node's attribute, or an empty string.
func attributeValue(node *xhtml.Node, key string) string {

	for _, attribute := range node.Attr {
		if strings.EqualFold(attribute.Key, key) {
			return attribute.Val
		}
	}

	return ""
}

// dimensions parses a width and a height in pixels, returning both, or zeros unless both are usable.
func dimensions(width string, height string) (int, int) {

	parsedWidth, widthOK := dimension(width)
	parsedHeight, heightOK := dimension(height)

	// RULE: A box needs both sides, so one alone says nothing
	if !widthOK || !heightOK {
		return 0, 0
	}

	return parsedWidth, parsedHeight
}

// dimension parses one side of an image as a whole number of pixels between 1 and maxImageDimension.
func dimension(value string) (int, bool) {

	result, err := strconv.Atoi(strings.TrimSpace(value))

	if (err != nil) || (result < 1) || (result > maxImageDimension) {
		return 0, false
	}

	return result, true
}
