package features

// The owner's passphrase key, made with
// `go run ./scripts/edition -new-passphrase`: its public key and the salt
// the passphrase is stretched with (both base64; neither is secret). Empty:
// no passphrase is set, and only the key file can sign an owner build.
const (
	ownerPassphraseKey  = ""
	ownerPassphraseSalt = ""
)
