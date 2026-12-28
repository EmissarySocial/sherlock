package tombstone_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"

	"github.com/EmissarySocial/sherlock/activitypub"
	"github.com/EmissarySocial/sherlock/tombstone"
)

// ExampleNew loads a document that its server has deleted.
func ExampleNew() {

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusGone)
	}))
	defer server.Close()

	client := tombstone.New(
		activitypub.New(activitypub.WithAllowPrivateIPs(true)), // httptest is loopback
	)

	document, err := client.Load(server.URL + "/note")

	fmt.Println(document.Type(), err)

	// Output:
	// Tombstone <nil>
}
