# metadata

Sherlock's extraction engine: fetch a web page once and return everything it says about itself as a `Preview` — title, description, canonical URL, thumbnail, embed, provider, authors, dates, and a semantic `Kind`.

The shape is oEmbed's field names on an ActivityStreams-shaped object — the same hybrid as Mastodon's `PreviewCard`. It is a rebuildable value, never persisted or federated, and it is not ActivityStreams: callers who need the AS2 document at a URL load it through the [client middleware](../README.md#loading-an-activitystreams-document) instead.

## Usage

```go
preview, err := metadata.Get(ctx, "https://example.com/article",
    metadata.WithUserAgent("my-app/1.0"),
)
if err != nil {
    return err
}

fmt.Println(preview.Title, preview.Kind)

// Groups are nil when no source filled them
if preview.Thumbnail != nil {
    fmt.Println(preview.Thumbnail.URL)
}
```

`Links` takes the same options and returns only the page's address and the feeds it advertises. It makes one request and runs no extraction.

## How it works

One request negotiates ActivityStreams and HTML together (`Accept: application/activity+json, text/html;q=0.9`). The response is byte-capped (truncated, not rejected, so the `<head>` of a huge page survives), charset-decoded to UTF-8, and parsed exactly once. Every in-page extractor reads that one tree and returns a sparse partial; the engine merges them in a fixed precedence order:

**ActivityStreams → Open Graph → Twitter Cards → oEmbed → HTML natives**

One field breaks the global order on purpose: the canonical URL prefers the ActivityStreams `id`, then `rel=canonical`, then `og:url`. Each counts only when it names the host that served the page, even when the ActivityStreams object came from an alternate on another host. Everything else — the embed included — is decided by the merge order above and nothing else. Correlated fields (thumbnail, embed, provider, authors) fill as whole groups from one source, past a validity floor — one source's image URL is never paired with another's dimensions.

The oEmbed endpoint is the only extra network hop, and it is gated: called only when a registry match or player tags suggest an embed, or when a field oEmbed can carry (title, thumbnail, provider, author) is still empty. In practice the second half of that gate is generous — the author field is empty on most pages, since `og:author` is non-standard and a bare `article:author` URL fails the author floor — so a page that advertises an endpoint usually gets called.

`Preview.Feeds` and `Preview.Hubs` report what the page advertises and follow nothing: every `<link rel="alternate">` with a feed type, in document order, and every WebSub hub from `<link rel="hub">` or the HTTP `Link` header. The caller chooses which feed to load. Both use `findAlternateLinks`, the same walk that finds the ActivityStreams alternate, so the two cannot drift apart.

## Options

| Option | Default | Purpose |
|---|---|---|
| `WithUserAgent` | empty | User-Agent sent on every request |
| `WithRemoteOptions` | none | extra `remote.Option`s (signatures, instrumentation) for every request: the page, its ActivityStreams alternate, and its oEmbed endpoint. These go to every server that a page leads to, so never pass a credential meant for one host |
| `WithAllowPrivateIPs` | `false` | SSRF guard — set TRUE only for httptest servers or intentional LAN targets |
| `WithAllowSandboxEmbeds` | `false` | let non-extractable oEmbed HTML become an `EmbedProviderHTML` embed for a sandboxed iframe |
| `WithMaxResponseSize` | 1 MB | largest response read. Past it, a page is truncated, and an ActivityStreams alternate or an oEmbed answer is refused |

## Rendering embeds

`Preview.Embed` is never raw provider markup. Its `Mode` tells you how to render it: `EmbedIframe` (build your own iframe from `IframeURL`), `EmbedStream` (a direct media file at `StreamURL`), or `EmbedProviderHTML` (only when `WithAllowSandboxEmbeds(true)`; place `HTML` inside an iframe with `sandbox="allow-scripts allow-popups"` — never `allow-same-origin`). `AllowSandboxEmbeds` is a product decision applied to every provider uniformly, not a per-provider trust ranking.

## Design notes

The full design, decisions, and precedence rationale live in the Emissary spec `LINK-METADATA-CONSUMER.md`. The rules an editor of this package needs — the ones that are easy to break and hard to notice — are collected in [AGENTS.md](AGENTS.md).

Tolerances toward sloppy peers are audited in [POSTEL.md](POSTEL.md): spec-mandated variants are cited in place, bounds and security decisions are fenced off from Postel's law entirely, and the tolerances that still lack a real-peer fixture are listed as open work. oEmbed response tolerance lives upstream in `benpate/oembed`, which already carries named-provider fixtures.
