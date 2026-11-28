package security

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
)

// DeriveKey derives a purpose-specific key from the master key, so that
// separate uses (token signing, encryption at rest) never share key bytes.
func DeriveKey(master, purpose string) string {
	mac := hmac.New(sha256.New, []byte(master))
	mac.Write([]byte(purpose))
	return hex.EncodeToString(mac.Sum(nil))
}
