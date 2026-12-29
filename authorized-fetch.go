package sherlock

import (
	"crypto"
	"net/http"

	"github.com/EmissarySocial/hannibal/sigs"
	"github.com/benpate/derp"
	"github.com/benpate/remote"
	"github.com/benpate/rosetta/compare"
)

// AuthorizedFetch returns a remote.Option that signs each request according to the ActivityPub
// "Authorized Fetch" convention, or an error when the key ID or the private key is missing.
func AuthorizedFetch(publicKeyID string, privateKey crypto.PrivateKey) (remote.Option, error) {

	const location = "sherlock.AuthorizedFetch"

	// The convention is described at https://funfedi.dev/testing_tools/http_signatures/

	// Every refusal is BadRequest, never a 5xx.  A cache may remember a 5xx against the URL, and an
	// unusable key says nothing about the server that was never asked.

	// RULE: A signature must name its key
	if publicKeyID == "" {
		return remote.Option{}, derp.BadRequest(location, "Public key ID is required")
	}

	// RULE: A nil pointer inside the interface is not a key either
	if compare.IsNil(privateKey) {
		return remote.Option{}, derp.BadRequest(location, "Private key is required", "keyID: "+publicKeyID)
	}

	option := remote.Option{

		// ModifyRequest is called after an http.Request has been generated, but before it is sent to the
		// remote server. It can be used to modify the request, or to replace it entirely.
		// If it returns a non-nil http.Response, then that is used INSTEAD OF calling the remote server.
		// If it returns a nil http.Response, then the request is sent to the remote server as normal.
		// If it returns an error, then the request is never sent.
		ModifyRequest: func(t *remote.Transaction, request *http.Request) (*http.Response, error) {

			signer := sigs.NewSigner(
				publicKeyID,
				privateKey,
				sigs.SignerFields("(request-target)", "host", "date"),
			)

			// RULE: A request that cannot be signed is never sent
			if err := signer.Sign(request); err != nil {
				return nil, derp.Wrap(err, location, "Request refused, because it cannot be signed", "keyID: "+publicKeyID, derp.WithBadRequest())
			}

			return nil, nil
		},
	}

	// Signed, sealed, delivered
	return option, nil
}
