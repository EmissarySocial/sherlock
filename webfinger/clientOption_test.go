package webfinger

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/EmissarySocial/hannibal/streams"
	"github.com/benpate/remote"
	"github.com/stretchr/testify/require"
)

// aliceLink is the WebFinger link that names an account's ActivityPub URL
const aliceLink = `{"rel":"self","type":"application/activity+json","href":"https://example.com/alice"}`

// newWebfingerServer answers each WebFinger lookup with the given links, and counts the lookups
// that carry the X-Test header
func newWebfingerServer(t *testing.T, links string) (account string, stamped *atomic.Int32) {

	t.Helper()
	stamped = &atomic.Int32{}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Test") != "" {
			stamped.Add(1)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"subject":"acct:alice","links":[` + links + `]}`))
	}))

	t.Cleanup(server.Close)
	return "@alice@" + strings.TrimPrefix(server.URL, "http://"), stamped
}

// TestWithAllowPrivateIPs confirms a loopback lookup is refused by default, and allowed by the option
func TestWithAllowPrivateIPs(t *testing.T) {

	account, _ := newWebfingerServer(t, aliceLink)

	inner := &fakeClient{}
	_, err := New(inner).Load(account)
	require.Error(t, err)
	require.Empty(t, inner.loadedIDs)

	_, err = New(inner, WithAllowPrivateIPs(true)).Load(account)
	require.NoError(t, err)
	require.Equal(t, []string{"https://example.com/alice"}, inner.loadedIDs)
}

// TestWithRemoteOptions confirms every remote.Option reaches the lookup, across repeated options
func TestWithRemoteOptions(t *testing.T) {

	account, stamped := newWebfingerServer(t, aliceLink)

	allowPrivateIPs := remote.Option{
		BeforeRequest: func(transaction *remote.Transaction) error {
			transaction.AllowPrivateIPs(true)
			return nil
		},
	}

	stamp := remote.Option{
		BeforeRequest: func(transaction *remote.Transaction) error {
			transaction.Header("X-Test", "reached")
			return nil
		},
	}

	client := New(&fakeClient{}, WithRemoteOptions(allowPrivateIPs), WithRemoteOptions(stamp))
	_, err := client.Load(account)

	require.NoError(t, err)
	require.Positive(t, stamped.Load())
}

// TestLoad_LookupSizeIsCapped confirms a lookup reads 1 MB at most, unless the caller raises the cap
func TestLoad_LookupSizeIsCapped(t *testing.T) {

	const wrapperLength = len(`{"subject":"acct:alice","links":[` + `]}`)
	filler := streams.MaxResponseSize - wrapperLength - len(aliceLink)

	// An answer of exactly the cap is read
	largest, _ := newWebfingerServer(t, aliceLink+strings.Repeat(" ", filler))
	inner := &fakeClient{}
	_, err := New(inner, WithAllowPrivateIPs(true)).Load(largest)
	require.NoError(t, err)
	require.Equal(t, []string{"https://example.com/alice"}, inner.loadedIDs)

	// One more byte is refused, and nothing is loaded
	tooLarge, _ := newWebfingerServer(t, aliceLink+strings.Repeat(" ", filler+1))
	inner = &fakeClient{}
	_, err = New(inner, WithAllowPrivateIPs(true)).Load(tooLarge)
	require.Error(t, err)
	require.Empty(t, inner.loadedIDs)

	// The caller's own option still wins
	raiseCap := remote.Option{
		BeforeRequest: func(transaction *remote.Transaction) error {
			transaction.MaxResponseSize(2 * streams.MaxResponseSize)
			return nil
		},
	}

	inner = &fakeClient{}
	_, err = New(inner, WithAllowPrivateIPs(true), WithRemoteOptions(raiseCap)).Load(tooLarge)
	require.NoError(t, err)
	require.Equal(t, []string{"https://example.com/alice"}, inner.loadedIDs)
}
