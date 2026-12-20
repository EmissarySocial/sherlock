# activitypub

A [Sherlock](../README.md) client middleware that loads ActivityPub/ActivityStream documents directly from their canonical URLs, falling back to an inner client when it can't.

## What matters here

- **It only handles valid URLs; everything else falls through.** `Load` checks `uri.NotValidURL` first and forwards anything that isn't a URL to the inner client (or returns NotFound when there is none). This is the gate that keeps non-URL identifiers — `@handle@host`, hashtags — flowing down to the WebFinger/bridgyfed/tagspub middlewares stacked below.

- **A host may speak only for its own ids.** A document whose `id` is on another host than the URL that finally served it is replaced by the copy that id's own host serves, fetched once, or rejected with `Forbidden`. A rejection never falls through to the inner client. See the repository's AGENTS.md.

- **A non-ActivityPub response is treated as a miss, not an error.** After a successful fetch, it checks the `Content-Type` via `hannibal.IsActivityPubContentType`; if it isn't ActivityPub, it offers the bytes to the fallback, and then falls through to the inner client.

- **`WithFallback` reads a successful response in another format.** The `FallbackFunc` gets the bytes, headers, and final URL already read, so a [feed](../feed/README.md) loads with one request. Only a 2xx answer is offered. A 406 is retried once with `Accept: */*`.

- **A fallback document's claim of another id is confirmed by that URL.** When the body claims an id other than the URL that answered, that URL is fetched once and its own copy is kept, if it claims the same id. An unconfirmed claim is ignored and the document keeps the URL that answered. Unlike the ActivityPub rule, a claim on the same host is confirmed too, because one host often serves many people's feeds.

- **`Delete`/`Save`/`SetRootClient` are inner-client pass-throughs, and `Delete`/`Save` are nil-safe.** With no inner client they are silent no-ops; `SetRootClient` only records the root when an inner client exists. Don't "simplify" these into unconditional dereferences — the nil guard is important for a top-of-stack client.

- **A response is read up to `streams.MaxResponseSize`, 1 MB, and refused past it.** `WithMaxResponseSize` changes the cap for one Client, and a value below one keeps 1 MB. A per-call `remote.Option` can raise it for one load. `WithFallbackResponseSize` sets a larger cap for a response the fallback reads, such as a 20 MB podcast feed. It applies only when a fallback is configured and the response is a 2xx, and never to ActivityPub or HTML, which keep the client's own cap; it is set once the headers arrive and before the body is read.

- **Authorized Fetch is opt-in via `WithKeyPairFunc`.** When set, requests are HTTP-signed (the key pair is resolved lazily, per request). The SSRF protections from [remote](https://github.com/benpate/remote) still apply regardless — signing modifies the request, it does not bypass the transport-level IP guard.
