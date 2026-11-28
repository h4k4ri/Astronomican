// Package agentpki holds the small PKI helpers shared by the Astronomican server
// (agents module) and the node agent: CA fingerprints, the agent identity in
// a certificate, and key/CSR generation. It has no dependency on the rest of
// the backend so the agent binary stays small.
package agentpki

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// AgentURIScheme prefixes the URI SAN that binds a client certificate to an
// agent ID: urn:astronomican:agent:<uuid>.
const AgentURIPrefix = "urn:astronomican:agent:"

var uuidRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// Fingerprint returns "sha256:<hex>" of a DER certificate.
func Fingerprint(der []byte) string {
	sum := sha256.Sum256(der)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// ParseFingerprint accepts "sha256:<hex>" (hex may be upper case and may use
// ':' separators, as printed by openssl) and returns the raw digest.
func ParseFingerprint(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	lower := strings.ToLower(s)
	if !strings.HasPrefix(lower, "sha256:") {
		return nil, errors.New("fingerprint must start with sha256:")
	}
	h := strings.ReplaceAll(lower[len("sha256:"):], ":", "")
	raw, err := hex.DecodeString(h)
	if err != nil || len(raw) != sha256.Size {
		return nil, errors.New("fingerprint must be sha256: followed by 64 hex digits")
	}
	return raw, nil
}

// MatchFingerprint reports whether der hashes to the pinned fingerprint.
func MatchFingerprint(der []byte, pinned []byte) bool {
	sum := sha256.Sum256(der)
	return len(pinned) == sha256.Size && subtle.ConstantTimeCompare(sum[:], pinned) == 1
}

// AgentURI is the URI SAN placed in an agent's client certificate.
func AgentURI(agentID string) *url.URL {
	u, _ := url.Parse(AgentURIPrefix + agentID)
	return u
}

// ValidAgentID reports whether id is a lower-case UUID.
func ValidAgentID(id string) bool { return uuidRe.MatchString(id) }

// AgentIDFromCert extracts the agent ID from the certificate's URI SAN.
func AgentIDFromCert(cert *x509.Certificate) (string, error) {
	if cert == nil {
		return "", errors.New("no certificate")
	}
	var found string
	for _, u := range cert.URIs {
		s := u.String()
		if strings.HasPrefix(s, AgentURIPrefix) {
			if found != "" {
				return "", errors.New("certificate carries more than one agent identity")
			}
			found = strings.TrimPrefix(s, AgentURIPrefix)
		}
	}
	if !ValidAgentID(found) {
		return "", errors.New("certificate carries no agent identity")
	}
	return found, nil
}

// NewKey generates the agent's private key (ECDSA P-256).
func NewKey() (*ecdsa.PrivateKey, error) {
	return ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
}

// NewCSR builds a DER CSR for key. The server ignores the requested subject
// and SANs and issues its own; the CSR only proves possession of the key.
func NewCSR(key *ecdsa.PrivateKey, commonName string) ([]byte, error) {
	tpl := &x509.CertificateRequest{Subject: pkix.Name{CommonName: commonName}}
	der, err := x509.CreateCertificateRequest(rand.Reader, tpl, key)
	if err != nil {
		return nil, fmt.Errorf("create csr: %w", err)
	}
	return der, nil
}
