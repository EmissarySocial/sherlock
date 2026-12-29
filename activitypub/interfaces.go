package activitypub

import "crypto"

// KeyPairFunc returns the public key ID and private key used to sign "Authorized Fetch" requests. It is
// called once per request, which is refused when either value is missing, or when it returns an error.
type KeyPairFunc func() (publicKeyID string, privateKey crypto.PrivateKey, err error)
