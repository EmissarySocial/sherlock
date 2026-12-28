package webpage_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"

	"github.com/EmissarySocial/sherlock/activitypub"
	"github.com/EmissarySocial/sherlock/feed"
	"github.com/EmissarySocial/sherlock/webpage"
)

// ExampleNew loads a blog's home page as the actor of the feed that it advertises.
func ExampleNew() {

	var server *httptest.Server

	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {

		if r.URL.Path == "/feed.xml" {
			w.Header().Set("Content-Type", "application/rss+xml")
			_, _ = fmt.Fprintf(w, `<rss version="2.0"><channel><title>The Strand</title><link>%s/blog</link></channel></rss>`, server.URL)
			return
		}

		w.Header().Set("Content-Type", "text/html")
		_, _ = fmt.Fprint(w, `<html><head><link rel="alternate" type="application/rss+xml" href="/feed.xml"></head></html>`)
	}))
	defer server.Close()

	// httptest is loopback, which each layer allows separately
	client := webpage.New(
		activitypub.New(
			activitypub.WithAllowPrivateIPs(true),
			activitypub.WithFallback(feed.Fallback),
		),
		webpage.WithAllowPrivateIPs(true),
	)

	actor, err := client.Load(server.URL + "/blog")

	if err != nil {
		fmt.Println("error:", err)
		return
	}

	fmt.Println(actor.Name())
	fmt.Println(actor.ID() == server.URL+"/feed.xml")

	// Output:
	// The Strand
	// true
}
