package security

import (
	"context"
	"crypto/sha256"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTLSServer(t *testing.T) (*httptest.Server, string) {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)
	sum := sha256.Sum256(srv.Certificate().Raw)
	return srv, formatFingerprint(sum[:])
}

func get(t *testing.T, srv *httptest.Server, fingerprint string) error {
	t.Helper()
	u, _ := url.Parse(srv.URL)
	client := &http.Client{Transport: &http.Transport{TLSClientConfig: PVETLSConfig(u.Hostname(), fingerprint)}}
	resp, err := client.Get(srv.URL)
	if err == nil {
		resp.Body.Close()
	}
	return err
}

func TestNormalizeFingerprint(t *testing.T) {
	hexFP := strings.Repeat("ab", 32)
	got, ok := NormalizeFingerprint(strings.TrimSuffix(strings.Repeat("AB:", 32), ":"))
	assert.True(t, ok)
	assert.Equal(t, hexFP, got)

	_, ok = NormalizeFingerprint("AB:CD")
	assert.False(t, ok)
	_, ok = NormalizeFingerprint(strings.Repeat("zz", 32))
	assert.False(t, ok)
}

func TestPVETLSPinnedSelfSignedIsAccepted(t *testing.T) {
	srv, fp := newTLSServer(t)
	require.NoError(t, get(t, srv, fp))
}

func TestPVETLSWrongPinIsRejected(t *testing.T) {
	srv, _ := newTLSServer(t)
	err := get(t, srv, strings.Repeat("00:", 31)+"00")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "does not match pinned fingerprint")
}

func TestPVETLSWithoutPinRejectsSelfSigned(t *testing.T) {
	srv, _ := newTLSServer(t)
	require.Error(t, get(t, srv, ""))
}

func TestPVETLSInvalidPinFallsBackToCAVerification(t *testing.T) {
	srv, _ := newTLSServer(t)
	require.Error(t, get(t, srv, "not-a-fingerprint"))
}

func TestFetchPeerCertificateReturnsPinnableFingerprint(t *testing.T) {
	srv, fp := newTLSServer(t)
	u, _ := url.Parse(srv.URL)
	pc, err := FetchPeerCertificate(context.Background(), u.Host, u.Hostname())
	require.NoError(t, err)
	assert.Equal(t, fp, pc.Fingerprint)
	assert.False(t, pc.CATrusted)

	// The fingerprint it returns is accepted as a pin.
	require.NoError(t, get(t, srv, pc.Fingerprint))
}

func TestExplainPVETLSError(t *testing.T) {
	srv, _ := newTLSServer(t)
	err := ExplainPVETLSError(get(t, srv, ""))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "pvenode cert info")

	plain := errors.New("connection refused")
	assert.Equal(t, plain, ExplainPVETLSError(plain))
	assert.NoError(t, ExplainPVETLSError(nil))
}
