# feed

Reads syndication feeds (RSS 0.9x, 1.0, and 2.0, Atom, and JSON Feed) and maps each one onto an ActivityStreams actor. It is how a feed URL loads through the [Sherlock](../README.md) middleware stack as an actor, with no option from the caller.

```go
// In the stack: a response that is not ActivityPub is offered to feed.Fallback.
client := activitypub.New(
    activitypub.WithFallback(feed.Fallback),
)

actor, err := client.Load("https://blog.example/feed.xml")

// For a poller: one conditional GET, then the same parser.
response, err := feed.Fetch(ctx, feed.Request{URL: url, ETag: etag})

if response.Outcome == feed.OutcomeUpdated {
    parsed, err := feed.Parse(response.Body, response.FinalURL)
    document := feed.Actor(parsed, actorID)
}
```

## What matters here

- **The body decides the format.** `Parse` does not look at a Content-Type. A body that is not a feed returns an error that `IsNotAFeed` recognizes, with `HTML`, `JSON`, or `UNKNOWN` in its details.
- **`Feed.SelfURL` is a claim, not an identity.** Nothing in this package uses it as an id. `Fallback` reports it, and the `activitypub` client decides whether to believe it.
- **An item's id is minted, not read.** `Actor` writes each id as the actor's id, a `#`, and a hash of the item's GUID, link, or title and date. A feed controls only the input to the hash, so it cannot name a document on another host.
- **`Parse` keeps a feed's first 400 items,** four times the `MaxItems` that `Actor` writes, which leaves room for the items `Actor` skips. A `<ttl>` is clamped to a year, and a playing time over 1000 hours reads as unknown, so neither overflows.
- **`Parse` keeps the first 100 authors** of a feed and of each item. An Atom or JSON item that names no authors gets the feed's, with relative links resolved as the item's own are. It also keeps the first 10 hubs. gofeed's own translators copy every feed author into every item, so a 24 KB feed could allocate 860 MB; [translator.go](translator.go) translates the authors once instead.
- **Relative links resolve only against a base of 512 bytes or less,** because the base is copied into every one of them. A longer one is used without its query, because a private feed often has a long token there. When a home page URL is still too long, item links resolve against the feed's own URL. A feed with a longer `xml:base`, after nested ones are resolved, is refused as not a feed, and so is one with more than 200 XML namespace prefixes in effect at once. A feed of nothing but relative links can still grow about 70 times.
- **Each item repeats the feed's title, home page, and icon** as its author, so `Actor` cuts a title over 2 KB short there, and leaves out a longer URL. The actor itself has the whole value.
- **An error names a feed by its redacted URL.** A private feed often has a credential in its query, so errors hide the password and every query value. The path is kept, so a credential written there still appears.
- **A missing date stays missing.** Inventing one would re-date the item on every read.
- **An image carries its size only when the feed states both sides.** The size comes from the Media RSS thumbnail or image content that names the same URL, or else from an `<img>` in the item's content, and `Actor` writes it as `width` and `height` on the image and on each attachment. Each side must be a whole number of pixels from 1 to 100,000. An iTunes image, an enclosure, and a JSON Feed image carry no size.
- **Media RSS fills what the feed leaves out.** A `media:description` is the summary when there is no other, which is how YouTube describes a video, and a `media:thumbnail` is the artwork. A Flash file is never an attachment, since no browser plays one.
- **Everything read is untrusted.** Content is sanitized, links are resolved and must be `http` or `https`, an author's email address is dropped, and a panic in the third-party parser comes back as an error.
- **The package does not import hannibal.** `Actor` returns a plain map.
- **`Fetch` is unsigned and refuses private addresses** unless `WithAllowPrivateIPs(true)` is passed. A 304 and a 410 are outcomes, not errors.
