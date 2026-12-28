package feed_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"

	"github.com/EmissarySocial/sherlock/feed"
)

// ExampleFetch polls a feed twice, and reads it only when it has changed.
func ExampleFetch() {

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {

		if r.Header.Get("If-None-Match") == `"v1"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}

		w.Header().Set("ETag", `"v1"`)
		_, _ = fmt.Fprint(w, `<rss version="2.0"><channel>
			<title>The Strand</title>
			<item><title>Silver Blaze</title><link>https://example.com/silver-blaze</link></item>
		</channel></rss>`)
	}))
	defer server.Close()

	request := feed.Request{URL: server.URL}

	for range 2 {

		response, err := feed.Fetch(context.Background(), request,
			feed.WithUserAgent("my-app/1.0"),
			feed.WithAllowPrivateIPs(true), // httptest is loopback
		)

		if err != nil {
			fmt.Println("error:", err)
			return
		}

		fmt.Println(response.Outcome)

		if response.Outcome != feed.OutcomeUpdated {
			continue
		}

		// Send the ETag back next time, so an unchanged feed costs no body
		request.ETag = response.ETag()

		parsed, err := feed.Parse(response.Body, response.FinalURL)

		if err != nil {
			fmt.Println("error:", err)
			return
		}

		for _, item := range parsed.Items {
			fmt.Println(item.Title)
		}
	}

	// Output:
	// UPDATED
	// Silver Blaze
	// NOT-MODIFIED
}
