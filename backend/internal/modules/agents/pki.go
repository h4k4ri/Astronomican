package agents

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/h4k4ri/astronomican/backend/internal/agentpki"
)

// Secrets encrypts the CA key at rest (security.Encryption satisfies it).
type Secrets interface {
	Encrypt(plaintext string) (string, error)
	Decrypt(ciphertext string) (string, error)
}

// CA is the internal agent certificate authority. It signs the agents' client
// certificates and the gRPC listener's server certificate; agents pin its
// fingerprint.
type CA struct {
	cert *x509.Certificate
	key  crypto.Signer
	der  []byte

	serverHosts []string
	serverMu    sync.Mutex
	serverCert  *tls.Certificate
}

const (
	caValidity         = 10 * 365 * 24 * time.Hour
	serverCertValidity = 90 * 24 * time.Hour
)

// LoadOrCreateCA loads the CA from the store, creating it on first use.
func LoadOrCreateCA(ctx context.Context, store Store, secrets Secrets, serverHosts []string) (*CA, error) {
	for attempt := 0; attempt < 2; attempt++ {
		certPEM, keyEnc, found, err := store.LoadCA(ctx)
		if err != nil {
			return nil, fmt.Errorf("load agent ca: %w", err)
		}
		if found {
			return parseStoredCA(certPEM, keyEnc, secrets, serverHosts)
		}
		certPEM, keyPEM, fp, err := generateCA()
		if err != nil {
			return nil, err
		}
		keyEnc, err = secrets.Encrypt(keyPEM)
		if err != nil {
			return nil, fmt.Errorf("encrypt agent ca key: %w", err)
		}
		// ON CONFLICT DO NOTHING: if another process created one meanwhile,
		// the next iteration loads theirs.
		if err := store.SaveCA(ctx, certPEM, keyEnc, fp); err != nil {
			return nil, fmt.Errorf("save agent ca: %w", err)
		}
	}
	return nil, errors.New("agent ca could not be created")
}

func generateCA() (certPEM, keyPEM, fingerprint string, err error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return "", "", "", err
	}
	serial, err := randomSerial()
	if err != nil {
		return "", "", "", err
	}
	now := time.Now()
	tpl := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: "Astronomican Agent CA", Organization: []string{"Astronomican"}},
		NotBefore:             now.Add(-5 * time.Minute),
		NotAfter:              now.Add(caValidity),
		IsCA:                  true,
		BasicConstraintsValid: true,
		MaxPathLenZero:        true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		return "", "", "", err
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return "", "", "", err
	}
	certPEM = string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	keyPEM = string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}))
	return certPEM, keyPEM, agentpki.Fingerprint(der), nil
}

func parseStoredCA(certPEM, keyEnc string, secrets Secrets, serverHosts []string) (*CA, error) {
	block, _ := pem.Decode([]byte(certPEM))
	if block == nil {
		return nil, errors.New("agent ca certificate is not PEM")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("parse agent ca: %w", err)
	}
	keyPEM, err := secrets.Decrypt(keyEnc)
	if err != nil {
		return nil, fmt.Errorf("decrypt agent ca key (wrong ENCRYPTION_KEY?): %w", err)
	}
	kb, _ := pem.Decode([]byte(keyPEM))
	if kb == nil {
		return nil, errors.New("agent ca key is not PEM")
	}
	k, err := x509.ParsePKCS8PrivateKey(kb.Bytes)
	if err != nil {
		return nil, fmt.Errorf("parse agent ca key: %w", err)
	}
	signer, ok := k.(crypto.Signer)
	if !ok {
		return nil, errors.New("agent ca key cannot sign")
	}
	return &CA{cert: cert, key: signer, der: block.Bytes, serverHosts: serverHosts}, nil
}

// Fingerprint is the value agents pin ("sha256:<hex>").
func (c *CA) Fingerprint() string { return agentpki.Fingerprint(c.der) }

func (c *CA) Certificate() *x509.Certificate { return c.cert }

func (c *CA) DER() []byte { return c.der }

func (c *CA) Pool() *x509.CertPool {
	p := x509.NewCertPool()
	p.AddCert(c.cert)
	return p
}

func randomSerial() (*big.Int, error) {
	return rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127))
}

// SerialHex is how serials are stored and compared.
func SerialHex(n *big.Int) string { return strings.ToLower(hex.EncodeToString(n.Bytes())) }

// checkCSR parses a DER CSR, verifies its self-signature and that the key is
// strong enough.
func checkCSR(der []byte) (*x509.CertificateRequest, error) {
	if len(der) == 0 || len(der) > 16*1024 {
		return nil, errors.New("invalid certificate request")
	}
	csr, err := x509.ParseCertificateRequest(der)
	if err != nil {
		return nil, fmt.Errorf("invalid certificate request: %w", err)
	}
	if err := csr.CheckSignature(); err != nil {
		return nil, fmt.Errorf("certificate request signature: %w", err)
	}
	switch k := csr.PublicKey.(type) {
	case *ecdsa.PublicKey:
		if k.Curve != elliptic.P256() && k.Curve != elliptic.P384() {
			return nil, errors.New("certificate request: unsupported curve")
		}
	case ed25519.PublicKey:
	case *rsa.PublicKey:
		if k.N.BitLen() < 2048 {
			return nil, errors.New("certificate request: RSA key too small")
		}
	default:
		return nil, errors.New("certificate request: unsupported key type")
	}
	return csr, nil
}

// SignAgentCSR issues a client certificate for agentID. Subject and SANs come
// from the server, never from the CSR.
func (c *CA) SignAgentCSR(csrDER []byte, agentID string, ttl time.Duration) (der []byte, serial string, notAfter time.Time, err error) {
	csr, err := checkCSR(csrDER)
	if err != nil {
		return nil, "", time.Time{}, err
	}
	if !agentpki.ValidAgentID(agentID) {
		return nil, "", time.Time{}, errors.New("invalid agent id")
	}
	sn, err := randomSerial()
	if err != nil {
		return nil, "", time.Time{}, err
	}
	now := time.Now()
	notAfter = now.Add(ttl)
	if notAfter.After(c.cert.NotAfter) {
		notAfter = c.cert.NotAfter
	}
	tpl := &x509.Certificate{
		SerialNumber: sn,
		Subject:      pkix.Name{CommonName: "astronomican-agent " + agentID, Organization: []string{"Astronomican"}},
		NotBefore:    now.Add(-5 * time.Minute),
		NotAfter:     notAfter,
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
		URIs:         []*url.URL{agentpki.AgentURI(agentID)},
	}
	der, err = x509.CreateCertificate(rand.Reader, tpl, c.cert, csr.PublicKey, c.key)
	if err != nil {
		return nil, "", time.Time{}, err
	}
	return der, SerialHex(sn), notAfter, nil
}

// ServerCertificate is a tls.Config.GetCertificate callback. The listener's
// certificate is issued by the agent CA (so the pinned fingerprint covers
// it) and reissued in memory when it nears expiry.
func (c *CA) ServerCertificate(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	c.serverMu.Lock()
	defer c.serverMu.Unlock()
	if c.serverCert != nil && time.Until(c.serverCert.Leaf.NotAfter) > serverCertValidity/3 {
		return c.serverCert, nil
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	sn, err := randomSerial()
	if err != nil {
		return nil, err
	}
	now := time.Now()
	tpl := &x509.Certificate{
		SerialNumber: sn,
		Subject:      pkix.Name{CommonName: "astronomican-agent-gateway", Organization: []string{"Astronomican"}},
		NotBefore:    now.Add(-5 * time.Minute),
		NotAfter:     now.Add(serverCertValidity),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	for _, h := range c.serverHosts {
		h = strings.TrimSpace(h)
		if h == "" {
			continue
		}
		if ip := net.ParseIP(h); ip != nil {
			tpl.IPAddresses = append(tpl.IPAddresses, ip)
		} else {
			tpl.DNSNames = append(tpl.DNSNames, h)
		}
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, c.cert, &key.PublicKey, c.key)
	if err != nil {
		return nil, err
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, err
	}
	c.serverCert = &tls.Certificate{Certificate: [][]byte{der, c.der}, PrivateKey: key, Leaf: leaf}
	return c.serverCert, nil
}

// ServerTLSConfig is the TLS 1.3 config of the agent gateway. A client
// certificate is optional at the TLS layer (enrollment has none) but, when
// presented, must chain to the agent CA; AgentService methods then require it.
func (c *CA) ServerTLSConfig() *tls.Config {
	return &tls.Config{
		MinVersion:     tls.VersionTLS13,
		GetCertificate: c.ServerCertificate,
		ClientAuth:     tls.VerifyClientCertIfGiven,
		ClientCAs:      c.Pool(),
		NextProtos:     []string{"h2"},
	}
}
