package tagspub_test

import (
	"fmt"

	"github.com/EmissarySocial/sherlock/tagspub"
)

// ExampleIsHashtag reads the text of a hashtag.
func ExampleIsHashtag() {

	if tag, ok := tagspub.IsHashtag("#caturday"); ok {
		fmt.Println(tag)
	}

	_, ok := tagspub.IsHashtag("caturday")
	fmt.Println(ok)

	// Output:
	// caturday
	// false
}
