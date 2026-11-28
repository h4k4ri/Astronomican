package pveread

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReadOnlyTransportBlocksWritesBeforeNetwork(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
	}))
	defer srv.Close()

	client := &http.Client{Transport: ReadOnlyTransport{}}
	for _, m := range []string{http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodPatch, "PROPFIND"} {
		req, _ := http.NewRequest(m, srv.URL+"/api2/json/nodes/pve/qemu/100", nil)
		_, err := client.Do(req)
		require.Error(t, err, m)
		assert.ErrorIs(t, err, ErrWriteBlocked, m)
	}
	assert.Equal(t, int32(0), hits.Load(), "no write may reach the server")

	resp, err := client.Get(srv.URL)
	require.NoError(t, err)
	resp.Body.Close()
	assert.Equal(t, int32(1), hits.Load())
}

func TestNewRejectsPlainHTTPAndMissingToken(t *testing.T) {
	_, err := New("http://pve:8006", "a@pam!t", "s", "", time.Second)
	assert.Error(t, err)
	_, err = New("https://pve:8006", "", "", "", time.Second)
	assert.Error(t, err)
}

func TestClientReadsThroughPinnedTLS(t *testing.T) {
	var gotAuth string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"version":"9.0","release":"9.0"}}`))
	}))
	defer srv.Close()
	sum := sha256.Sum256(srv.Certificate().Raw)

	c, err := New(srv.URL, "audit@pve!mcp", "secret", hex.EncodeToString(sum[:]), 5*time.Second)
	require.NoError(t, err)

	var out map[string]any
	require.NoError(t, c.Get(context.Background(), "/version", &out))
	assert.Equal(t, "9.0", out["version"])
	assert.Equal(t, "PVEAPIToken=audit@pve!mcp=secret", gotAuth)
}

func TestClientRejectsUnpinnedSelfSigned(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()

	c, err := New(srv.URL, "audit@pve!mcp", "secret", "", 5*time.Second)
	require.NoError(t, err)
	var out any
	assert.Error(t, c.Get(context.Background(), "/version", &out))
}
