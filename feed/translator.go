package feed

import (
	"github.com/benpate/derp"
	"github.com/mmcdole/gofeed"
	"github.com/mmcdole/gofeed/atom"
	jsonfeed "github.com/mmcdole/gofeed/json"
)

// atomTranslator translates an Atom feed without copying the feed's authors into every entry.
type atomTranslator struct{}

// Translate converts the first 400 entries of an *atom.Feed, and implements gofeed.Translator.
func (atomTranslator) Translate(feed any) (*gofeed.Feed, error) {

	const location = "feed.atomTranslator.Translate"

	original, isAtom := feed.(*atom.Feed)

	// RULE: Only an Atom feed can be translated
	if !isAtom || (original == nil) {
		return nil, derp.Internal(location, "Feed must be an Atom feed")
	}

	// Translate a copy that has no authors, because formatValues reads the original
	anonymous := *original
	anonymous.Authors = nil
	anonymous.Entries = original.Entries[:min(len(original.Entries), maxParsedItems)]

	return translateApart(&gofeed.DefaultAtomTranslator{}, &anonymous, &atom.Feed{Authors: original.Authors})
}

// jsonTranslator translates a JSON Feed without copying the feed's authors into every item.
type jsonTranslator struct{}

// Translate converts the first 400 items of a *json.Feed, and implements gofeed.Translator.
func (jsonTranslator) Translate(feed any) (*gofeed.Feed, error) {

	const location = "feed.jsonTranslator.Translate"

	original, isJSON := feed.(*jsonfeed.Feed)

	// RULE: Only a JSON Feed can be translated
	if !isJSON || (original == nil) {
		return nil, derp.Internal(location, "Feed must be a JSON Feed")
	}

	// Translate a copy that has no authors, because Parse reads the original
	anonymous := *original
	anonymous.Author = nil
	anonymous.Authors = nil
	anonymous.Items = original.Items[:min(len(original.Items), maxParsedItems)]

	return translateApart(&gofeed.DefaultJSONTranslator{}, &anonymous, &jsonfeed.Feed{Author: original.Author, Authors: original.Authors})
}

// translateApart translates a feed that has no authors, and then adds the authors of a second feed
// that has nothing else.
func translateApart(translator gofeed.Translator, anonymous any, authorsOnly any) (*gofeed.Feed, error) {

	const location = "feed.translateApart"

	result, err := translator.Translate(anonymous)

	if err != nil {
		return nil, derp.Wrap(err, location, "Translating feed")
	}

	people, err := translator.Translate(authorsOnly)

	if err != nil {
		return nil, derp.Wrap(err, location, "Translating authors")
	}

	// RULE: A translator that reports success must also return a feed
	if (result == nil) || (people == nil) {
		return nil, derp.Internal(location, "Feed translator returned nothing")
	}

	result.Authors = people.Authors

	// Everyone gets a byline.
	return result, nil
}
