package sherlock

import (
	"crypto"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/benpate/derp"
	"github.com/benpate/remote"
	"github.com/stretchr/testify/require"
)

func TestAuthorizedFetch_MissingPublicKey(t *testing.T) {
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.Nil(t, err)

	// RULE: A 4xx, because a cache may remember a 5xx against the URL that was never asked
	_, err = AuthorizedFetch("", privateKey)
	require.True(t, derp.IsBadRequest(err), "%v", err)
}

func TestAuthorizedFetch_MissingPrivateKey(t *testing.T) {

	do := func(name string, privateKey crypto.PrivateKey) {
		t.Run(name, func(t *testing.T) {
			_, err := AuthorizedFetch("https://example.com/actor#key", privateKey)
			require.True(t, derp.IsBadRequest(err), "%v", err)
		})
	}

	do("nil", nil)
	do("nil *rsa.PrivateKey", (*rsa.PrivateKey)(nil))
	do("nil ed25519.PrivateKey", ed25519.PrivateKey(nil))
}

func TestAuthorizedFetch_Valid(t *testing.T) {
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.Nil(t, err)

	option, err := AuthorizedFetch("https://example.com/actor#key", privateKey)
	require.NoError(t, err)
	require.NotNil(t, option.ModifyRequest)

	// The hook should sign the request and return nil (meaning "send it normally").
	request, err := http.NewRequest(http.MethodGet, "https://example.com/inbox", nil)
	require.Nil(t, err)

	txn := remote.Get("https://example.com/inbox")
	response, err := option.ModifyRequest(txn, request)
	require.Nil(t, err)
	require.Nil(t, response)

	// A Signature header should have been added to the outbound request.
	require.NotEmpty(t, request.Header.Get("Signature"))
}

// TestAuthorizedFetch_CannotSign verifies that a request is refused, and never sent, when its key cannot sign it
func TestAuthorizedFetch_CannotSign(t *testing.T) {

	received := 0

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		received++
		writer.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	do := func(name string, privateKey crypto.PrivateKey) {
		t.Run(name, func(t *testing.T) {

			option, err := AuthorizedFetch("https://example.com/actor#key", privateKey)
			require.NoError(t, err)

			require.NotPanics(t, func() {
				err = remote.Get(server.URL).AllowPrivateIPs(true).With(option).Send()
			})

			// RULE: A 4xx, because the server that a cache would blame was never asked
			require.True(t, derp.IsBadRequest(err), "%v", err)
			require.Zero(t, received)
		})
	}

	do("a string is not a key", "not a key")
	do("an empty RSA key", &rsa.PrivateKey{})
	do("an empty Ed25519 key", ed25519.PrivateKey{})
}
