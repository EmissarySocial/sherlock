package activitypub

import "crypto"

// KeyPairFunc returns the public key ID and private key used to sign "Authorized Fetch" requests. It is
// called once per request, and a request is refused when either value is missing.
type KeyPairFunc func() (publicKeyID string, privateKey crypto.PrivateKey)
