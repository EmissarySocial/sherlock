package sherlock_test

import (
	"crypto/rand"
	"crypto/rsa"
	"fmt"
	"net/http"
	"net/http/httptest"

	"github.com/EmissarySocial/sherlock"
	"github.com/EmissarySocial/sherlock/activitypub"
	"github.com/EmissarySocial/sherlock/bridgyfed"
	"github.com/EmissarySocial/sherlock/feed"
	"github.com/EmissarySocial/sherlock/tagspub"
	"github.com/EmissarySocial/sherlock/tombstone"
	"github.com/EmissarySocial/sherlock/webfinger"
	"github.com/EmissarySocial/sherlock/webpage"
	"github.com/benpate/remote"
)

// Example builds the whole client stack, innermost layer first, and loads an actor. The local server
// needs WithAllowPrivateIPs in every layer that reaches the network; a public one does not.
func Example() {

	var server *httptest.Server

	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/activity+json")
		_, _ = fmt.Fprintf(w, `{"id":"%s/@watson","type":"Person","name":"Dr. Watson"}`, server.URL)
	}))
	defer server.Close()

	// Load ActivityPub documents, and read a feed as an actor
	documents := activitypub.New(
		activitypub.WithUserAgent("my-app/1.0"),
		activitypub.WithAllowPrivateIPs(true),
		activitypub.WithFallback(feed.Fallback),
	)

	// Load a web page as the actor of its feed, and a deleted document as a Tombstone
	pages := webpage.New(documents, webpage.WithAllowPrivateIPs(true))
	tombstones := tombstone.New(pages)

	// Resolve @user@host handles, then the names that are rewritten into handles
	handles := webfinger.New(tombstones, webfinger.WithAllowPrivateIPs(true))
	client := tagspub.New(bridgyfed.New(handles))

	document, err := client.Load(server.URL + "/@watson")

	if err != nil {
		fmt.Println("error:", err)
		return
	}

	fmt.Println(document.Type(), document.Name())

	// Output:
	// Person Dr. Watson
}

// ExampleAuthorizedFetch signs a request that is sent without the client stack.
func ExampleAuthorizedFetch() {

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Println("signed:", r.Header.Get("Signature") != "")
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)

	if err != nil {
		fmt.Println("error:", err)
		return
	}

	signature, err := sherlock.AuthorizedFetch("https://example.com/@me#main-key", privateKey)

	if err != nil {
		fmt.Println("error:", err)
		return
	}

	transaction := remote.Get(server.URL).
		AllowPrivateIPs(true). // httptest is loopback
		With(signature)

	if err := transaction.Send(); err != nil {
		fmt.Println("error:", err)
	}

	// Output:
	// signed: true
}

// ExampleIsValidAddress tells the values that Sherlock could resolve from the ones it could not.
func ExampleIsValidAddress() {

	fmt.Println(sherlock.IsValidAddress("@watson@example.com"))
	fmt.Println(sherlock.IsValidAddress("https://example.com/@watson"))
	fmt.Println(sherlock.IsValidAddress("elementary"))

	// Output:
	// true
	// true
	// false
}
