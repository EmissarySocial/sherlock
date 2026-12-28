package activitypub

import (
	"crypto"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/EmissarySocial/hannibal/streams"
	"github.com/benpate/derp"
	"github.com/stretchr/testify/require"
)

// TestNew_NilOption confirms a nil option is skipped instead of panicking, and the others still apply
func TestNew_NilOption(t *testing.T) {

	require.NotPanics(t, func() {
		client := New(nil, WithUserAgent("test"), nil)
		require.Equal(t, "test", client.userAgent)
	})
}

// TestNilClient confirms a nil Client reports an error from each method instead of panicking
func TestNilClient(t *testing.T) {

	var client *Client

	require.NotPanics(t, func() {
		client.SetRootClient(nil)

		document, err := client.Load("https://example.com/")
		require.True(t, derp.IsInternal(err), "%v", err)
		require.True(t, document.IsNil())

		require.True(t, derp.IsInternal(client.Save(streams.NilDocument())))
		require.True(t, derp.IsInternal(client.Delete("https://example.com/")))
	})
}

// TestWithInnerClient_NilPointer confirms a nil pointer counts as having no inner client
func TestWithInnerClient_NilPointer(t *testing.T) {

	client := New(WithInnerClient((*fakeClient)(nil)))
	require.Nil(t, client.innerClient)

	_, err := client.Load("not a url")
	require.True(t, derp.IsNotFound(err), "%v", err)
}

// TestLoad_MissingKeyIsNeverSentUnsigned confirms a Client that was asked to sign refuses a request
// when it has no key, with a code that a cache does not hold against the remote server
func TestLoad_MissingKeyIsNeverSentUnsigned(t *testing.T) {

	var received atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		received.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)

	do := func(name string, keyID string, privateKey crypto.PrivateKey) {
		t.Run(name, func(t *testing.T) {

			client := New(
				WithAllowPrivateIPs(true),
				WithKeyPairFunc(func() (string, crypto.PrivateKey) { return keyID, privateKey }),
			)

			document, err := client.Load(server.URL)
			require.Equal(t, http.StatusBadRequest, derp.ErrorCode(err), "%v", err)
			require.True(t, document.IsNil())
			require.Zero(t, received.Load())
		})
	}

	do("no key", "", nil)
	do("no key ID", "", "a key")
	do("no private key", "https://example.com/actor#key", nil)
}
