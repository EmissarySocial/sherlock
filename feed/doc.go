// Package feed reads syndication feeds: RSS 0.9x, 1.0, and 2.0, Atom, and JSON Feed.
//
// Parse turns a response body into a typed Feed, deciding the format from the
// body and never from a Content-Type. Actor maps a Feed onto an ActivityStreams
// actor whose outbox contains the feed's items, as a plain map, so this package
// does not import hannibal. Fallback joins the two for the activitypub client,
// which is how a feed URL loads as an actor with no option from the caller.
//
// Fetch performs one conditional GET for a poller, and returns bytes that go
// to the same Parse. Everything here treats its input as untrusted: content is
// sanitized, links are resolved and checked, and a parser failure is an error,
// not a panic.
package feed
