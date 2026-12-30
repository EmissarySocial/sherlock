package feed

import (
	"errors"
	"testing"

	"github.com/mmcdole/gofeed"
	"github.com/mmcdole/gofeed/atom"
	jsonfeed "github.com/mmcdole/gofeed/json"
	"github.com/stretchr/testify/require"
)

func TestTranslators_RefuseOtherFormats(t *testing.T) {

	do := func(translator gofeed.Translator, feed any) {
		t.Helper()
		result, err := translator.Translate(feed)
		require.Error(t, err)
		require.Nil(t, result)
	}

	do(atomTranslator{}, nil)
	do(atomTranslator{}, (*atom.Feed)(nil))
	do(atomTranslator{}, &jsonfeed.Feed{})

	do(jsonTranslator{}, nil)
	do(jsonTranslator{}, (*jsonfeed.Feed)(nil))
	do(jsonTranslator{}, &atom.Feed{})
}

func TestTranslators_LeaveTheOriginalUnchanged(t *testing.T) {

	atomFeed := atom.Feed{Authors: []*atom.Person{{Name: "Ann"}}, Entries: make([]*atom.Entry, maxParsedItems+1)}

	for index := range atomFeed.Entries {
		atomFeed.Entries[index] = &atom.Entry{}
	}

	result, err := atomTranslator{}.Translate(&atomFeed)
	require.NoError(t, err)
	require.Len(t, result.Items, maxParsedItems)
	require.Len(t, result.Authors, 1)
	require.Len(t, atomFeed.Entries, maxParsedItems+1)
	require.Len(t, atomFeed.Authors, 1)

	jsonFeed := jsonfeed.Feed{Author: &jsonfeed.Author{Name: "Ann"}, Items: make([]*jsonfeed.Item, maxParsedItems+1)}

	for index := range jsonFeed.Items {
		jsonFeed.Items[index] = &jsonfeed.Item{}
	}

	result, err = jsonTranslator{}.Translate(&jsonFeed)
	require.NoError(t, err)
	require.Len(t, result.Items, maxParsedItems)
	require.Len(t, result.Authors, 1)
	require.Len(t, jsonFeed.Items, maxParsedItems+1)
	require.NotNil(t, jsonFeed.Author)
}

// scriptedTranslator returns its results in order, one for each call to Translate
type scriptedTranslator struct {
	feeds  []*gofeed.Feed
	errors []error
	calls  int
}

func (translator *scriptedTranslator) Translate(any) (*gofeed.Feed, error) {
	index := translator.calls
	translator.calls++
	return translator.feeds[index], translator.errors[index]
}

func TestTranslateApart_Failures(t *testing.T) {

	do := func(name string, first *gofeed.Feed, firstError error, second *gofeed.Feed, secondError error) {
		t.Helper()
		translator := scriptedTranslator{feeds: []*gofeed.Feed{first, second}, errors: []error{firstError, secondError}}
		result, err := translateApart(&translator, nil, nil)
		require.Error(t, err, name)
		require.Nil(t, result, name)
	}

	failure := errors.New("failed")
	do("feed fails", nil, failure, nil, nil)
	do("authors fail", &gofeed.Feed{}, nil, nil, failure)
	do("feed is missing", nil, nil, &gofeed.Feed{}, nil)
	do("authors are missing", &gofeed.Feed{}, nil, nil, nil)
}
