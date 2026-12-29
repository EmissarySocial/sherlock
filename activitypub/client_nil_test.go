package activitypub

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"errors"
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
				WithKeyPairFunc(func() (string, crypto.PrivateKey, error) { return keyID, privateKey, nil }),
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

// TestLoad_UnsignedRequestStopsBeforeTheInnerClient confirms a request that could not be signed is
// neither sent nor handed to an inner client, which might send it unsigned
func TestLoad_UnsignedRequestStopsBeforeTheInnerClient(t *testing.T) {

	var received atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		received.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)

	do := func(name string, keyID string, privateKey crypto.PrivateKey) {
		t.Run(name, func(t *testing.T) {

			inner := &fakeClient{}
			client := New(
				WithInnerClient(inner),
				WithAllowPrivateIPs(true),
				WithKeyPairFunc(func() (string, crypto.PrivateKey, error) { return keyID, privateKey, nil }),
			)

			document, err := client.Load(server.URL)
			require.Equal(t, http.StatusBadRequest, derp.ErrorCode(err), "%v", err)
			require.True(t, document.IsNil())
			require.Empty(t, inner.loadedID)
			require.Zero(t, received.Load())
		})
	}

	do("no key", "", nil)
	do("no key ID", "", "a key")
	do("no private key", "https://example.com/actor#key", nil)
	do("a key that cannot sign", "https://example.com/actor#key", "a key")
}

// TestLoad_KeyPairFuncError confirms an error from the KeyPairFunc refuses the request, says why, and
// never passes for an answer from the remote server
func TestLoad_KeyPairFuncError(t *testing.T) {

	var received atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		received.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)

	usableKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	do := func(name string, privateKey crypto.PrivateKey, cause error) {
		t.Run(name, func(t *testing.T) {

			inner := &fakeClient{}
			client := New(
				WithInnerClient(inner),
				WithAllowPrivateIPs(true),
				WithKeyPairFunc(func() (string, crypto.PrivateKey, error) {
					return "https://example.com/actor#key", privateKey, cause
				}),
			)

			document, err := client.Load(server.URL)
			require.Equal(t, http.StatusBadRequest, derp.ErrorCode(err), "%v", err)
			require.Equal(t, "Moriarty has the key", derp.RootMessage(err))
			require.True(t, document.IsNil())
			require.Empty(t, inner.loadedID)
			require.Zero(t, received.Load())
		})
	}

	const message = "Moriarty has the key"

	// Each of these means something else when it comes from the remote server
	do("not found", nil, derp.NotFound("", message))
	do("gone", nil, derp.Gone("", message))
	do("too many requests", nil, derp.TooManyRequests("", message))
	do("internal", nil, derp.Internal("", message))
	do("no code", nil, errors.New(message))

	// An error counts even when a usable key comes with it
	do("a key and an error", usableKey, derp.Internal("", message))
}

// TestLoad_SignedRequestStillReachesTheInnerClient confirms that a signed request that the server
// refuses falls through as before
func TestLoad_SignedRequestStillReachesTheInnerClient(t *testing.T) {

	var signature atomic.Value

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		signature.Store(r.Header.Get("Signature"))
		w.WriteHeader(http.StatusForbidden)
	}))
	t.Cleanup(server.Close)

	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	inner := &fakeClient{}
	client := New(
		WithInnerClient(inner),
		WithAllowPrivateIPs(true),
		WithKeyPairFunc(func() (string, crypto.PrivateKey, error) { return "https://example.com/actor#key", privateKey, nil }),
	)

	_, err = client.Load(server.URL)
	require.NoError(t, err)
	require.Equal(t, server.URL, inner.loadedID)
	require.NotEmpty(t, signature.Load())
}
