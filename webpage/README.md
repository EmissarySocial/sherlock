# webpage

A [Sherlock](../README.md) client middleware that loads a web page as the actor of the feed it advertises. Typing a channel, blog, or podcast page then finds the same actor as typing its feed.

```go
client := webpage.New(
    activitypub.New(
        activitypub.WithFallback(feed.Fallback),
    ),
    webpage.WithUserAgent("my-app/1.0"),
)

// Answers with the actor of https://www.youtube.com/feeds/videos.xml?channel_id=...
actor, err := client.Load("https://www.youtube.com/channel/...")
```

## What matters here

- **It sits directly above `activitypub`, below every cache.** It loads each feed through the client it wraps, so a feed never reads a page in turn, and the cache above stores whatever it returns.
- **A page stands for a feed only when the feed names the page as its home.** The feed's `url` must be the page as it was asked for, where it answered after redirects, or its canonical address. An article that links its site's feed is not the site, so it still fails to load. The scheme, a trailing slash, and a fragment are ignored; the host, port, path, and query are not.
- **The page is read only when the inner client could not read the answer**, which is a 502 for a body that is not ActivityPub, or a 500 for a 2xx body larger than the inner client reads. A 404, a 410, a refusal, a server's own 500, and a server that never answered are returned unchanged, and so is any failure on a URL with a fragment, because a fragment names part of a document.
- **The page is fetched a second time, by `metadata.Links`.** The inner client refuses a body over its cap rather than truncating it, and many pages are larger: a YouTube channel page is about 2.4 MB. The metadata engine truncates instead, so the links in the page's head survive.
- **At most three feeds are tried,** in the page's order, and a page that names itself is skipped.
- **One deadline covers the page and its feeds.** `WithTimeout`, 20 seconds by default, bounds reading the page and every feed load together, and a feed is not asked for once it has passed.
- **A Client with no inner client returns an error** from `Load`, `Save`, and `Delete`, rather than panicking.
- **The returned actor keeps the feed's own id.** A cache keyed by the page's URL may then hold a document whose id is on another host, which Emissary's cache declines to store.
- **`WithAllowPrivateIPs` is separate from the inner client's.** Set both, or a local page loads and its local feed is refused.
