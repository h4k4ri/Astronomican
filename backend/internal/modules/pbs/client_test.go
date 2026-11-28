package pbs

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/h4k4ri/astronomican/backend/internal/shared/pveread"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testTokenID = "backup@pbs!astronomican"
	testSecret  = "11111111-2222-3333-4444-555555555555"
)

type recorded struct {
	Method, Path, RawPath, Query, Auth, ContentType string
	Body                                            map[string]any
}

// fakePBS is a TLS server speaking the PBS API envelope ({"data": ...}).
func fakePBS(t *testing.T, handler func(r *http.Request) (int, any)) (*httptest.Server, string, *[]recorded) {
	t.Helper()
	var calls []recorded
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := recorded{Method: r.Method, Path: r.URL.Path, RawPath: r.URL.EscapedPath(), Query: r.URL.RawQuery,
			Auth: r.Header.Get("Authorization"), ContentType: r.Header.Get("Content-Type")}
		if b, _ := io.ReadAll(r.Body); len(b) > 0 {
			_ = json.Unmarshal(b, &rec.Body)
		}
		calls = append(calls, rec)
		status, data := handler(r)
		w.WriteHeader(status)
		if s, ok := data.(string); ok && status >= 400 {
			_, _ = io.WriteString(w, s)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
	}))
	t.Cleanup(srv.Close)
	sum := sha256.Sum256(srv.Certificate().Raw)
	parts := make([]string, len(sum))
	for i, b := range sum {
		parts[i] = fmt.Sprintf("%02X", b)
	}
	return srv, strings.Join(parts, ":"), &calls
}

func creds(srv *httptest.Server, fp string) Credentials {
	return Credentials{APIURL: srv.URL, TokenID: testTokenID, TokenSecret: testSecret, Fingerprint: fp}
}

func TestReadClientSendsPBSTokenHeaderWithPinnedFingerprint(t *testing.T) {
	srv, fp, calls := fakePBS(t, func(r *http.Request) (int, any) {
		return 200, map[string]any{"version": "4.0", "release": "14", "repoid": "abc"}
	})
	c, err := NewReadClient(creds(srv, fp), 5*time.Second)
	require.NoError(t, err)
	v, err := c.Version(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "4.0", v["version"])
	require.Len(t, *calls, 1)
	got := (*calls)[0]
	assert.Equal(t, "PBSAPIToken="+testTokenID+":"+testSecret, got.Auth)
	assert.Equal(t, "/api2/json/version", got.Path)
}

func TestWrongFingerprintIsRejectedBeforeAnyRequest(t *testing.T) {
	srv, _, calls := fakePBS(t, func(r *http.Request) (int, any) { return 200, nil })
	c, err := NewReadClient(creds(srv, strings.TrimSuffix(strings.Repeat("00:", 32), ":")), 5*time.Second)
	require.NoError(t, err)
	_, err = c.Version(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "certificado TLS do PBS não confiável")
	assert.Empty(t, *calls, "the token must never reach an unpinned server")

	// Without a pin, the self-signed test certificate is not CA-trusted.
	c, err = NewReadClient(creds(srv, ""), 5*time.Second)
	require.NoError(t, err)
	_, err = c.Version(context.Background())
	require.Error(t, err)
	assert.Empty(t, *calls)
}

func TestReadClientCannotWrite(t *testing.T) {
	srv, fp, calls := fakePBS(t, func(r *http.Request) (int, any) { return 200, nil })
	c, err := NewReadClient(creds(srv, fp), 5*time.Second)
	require.NoError(t, err)
	err = c.c.do(context.Background(), http.MethodPost, "/admin/datastore/store1/gc", nil, map[string]any{}, nil)
	assert.ErrorIs(t, err, pveread.ErrWriteBlocked)
	assert.Empty(t, *calls)
}

func TestWriteClientBodiesAndQueries(t *testing.T) {
	srv, fp, calls := fakePBS(t, func(r *http.Request) (int, any) {
		if r.Method == http.MethodPost {
			return 200, "UPID:pbs1:00000001:00000002:00000000:6745A1B2:garbage_collection:store1:root@pam:"
		}
		return 200, nil
	})
	w, err := NewWriteClient(creds(srv, fp), 5*time.Second)
	require.NoError(t, err)

	var out any
	require.NoError(t, w.Do(context.Background(), http.MethodPost, "/admin/datastore/store1/gc", nil, &out))
	assert.Equal(t, "UPID:pbs1:00000001:00000002:00000000:6745A1B2:garbage_collection:store1:root@pam:", out)

	require.NoError(t, w.Do(context.Background(), http.MethodPut, "/config/datastore/store1",
		map[string]any{"comment": "x", "gc-schedule": "daily", "verify-new": true, "keep-last": int64(3), "delete": []string{"notify"}}, nil))
	require.NoError(t, w.Do(context.Background(), http.MethodDelete, "/admin/datastore/store1/snapshots",
		map[string]any{"backup-type": "vm", "backup-id": "100", "backup-time": int64(1700000000)}, nil))

	require.Len(t, *calls, 3)
	post, put, del := (*calls)[0], (*calls)[1], (*calls)[2]
	assert.Equal(t, "application/json", post.ContentType)
	assert.Equal(t, "application/json", put.ContentType)
	assert.Equal(t, true, put.Body["verify-new"], "booleans are JSON booleans")
	assert.Equal(t, float64(3), put.Body["keep-last"])
	assert.Equal(t, []any{"notify"}, put.Body["delete"])
	assert.Equal(t, http.MethodDelete, del.Method)
	assert.Contains(t, del.Query, "backup-id=100")
	assert.Contains(t, del.Query, "backup-type=vm")
	assert.Nil(t, del.Body)
	for _, c := range *calls {
		assert.Equal(t, "PBSAPIToken="+testTokenID+":"+testSecret, c.Auth)
	}
}

func TestErrorsCarryPBSMessage(t *testing.T) {
	srv, fp, _ := fakePBS(t, func(r *http.Request) (int, any) {
		return 400, "parameter verification failed - 'store': datastore 'nope' does not exist"
	})
	w, err := NewWriteClient(creds(srv, fp), 5*time.Second)
	require.NoError(t, err)
	err = w.Do(context.Background(), http.MethodPost, "/admin/datastore/nope/gc", nil, nil)
	var apiErr *APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, 400, apiErr.Status)
	assert.Contains(t, err.Error(), "does not exist")
}

func TestWaitTaskPollsUntilStopped(t *testing.T) {
	var polls atomic.Int32
	upid := `UPID:pbs1:00000001:00000002:00000000:6745A1B2:verify:store1\x2dvm:root@pam:`
	srv, fp, calls := fakePBS(t, func(r *http.Request) (int, any) {
		if polls.Add(1) < 3 {
			return 200, map[string]any{"status": "running", "upid": upid}
		}
		return 200, map[string]any{"status": "stopped", "exitstatus": "OK"}
	})
	w, err := NewWriteClient(creds(srv, fp), 5*time.Second)
	require.NoError(t, err)
	st, err := w.WaitTask(context.Background(), "", upid, 10*time.Millisecond, 5*time.Second)
	require.NoError(t, err)
	assert.Equal(t, "OK", st["exitstatus"])
	assert.Equal(t, int32(3), polls.Load())
	assert.Equal(t, "/api2/json/nodes/pbs1/tasks/"+upid+"/status", (*calls)[0].Path)
	assert.Contains(t, (*calls)[0].RawPath, `store1%5Cx2dvm`, "the UPID is escaped as one path segment")
}

func TestWaitTaskReportsFailure(t *testing.T) {
	srv, fp, _ := fakePBS(t, func(r *http.Request) (int, any) {
		return 200, map[string]any{"status": "stopped", "exitstatus": "verification failed"}
	})
	w, err := NewWriteClient(creds(srv, fp), 5*time.Second)
	require.NoError(t, err)
	_, err = w.WaitTask(context.Background(), "pbs1", "UPID:pbs1:1:2:3:4:verify:store1:root@pam:", 10*time.Millisecond, time.Second)
	assert.True(t, errors.Is(err, ErrTaskFailed))
	assert.Contains(t, err.Error(), "verification failed")
}

func TestNormalizeURLAndCredentialValidation(t *testing.T) {
	u, err := NormalizeURL("https://pbs.example.com")
	require.NoError(t, err)
	assert.Equal(t, "https://pbs.example.com:8007/api2/json", u.String())
	u, err = NormalizeURL("https://pbs.example.com:443/api2/json/")
	require.NoError(t, err)
	assert.Equal(t, "https://pbs.example.com:443/api2/json", u.String())
	for _, bad := range []string{"http://pbs:8007", "pbs:8007", "https://user:pw@pbs", "https://pbs?x=1", ""} {
		_, err := NormalizeURL(bad)
		assert.Error(t, err, bad)
	}

	base := Credentials{APIURL: "https://pbs", TokenID: testTokenID, TokenSecret: testSecret}
	for _, bad := range []string{"root@pam", "root!tok", "root@pam!", "a b@pam!t"} {
		c := base
		c.TokenID = bad
		_, err := NewReadClient(c, time.Second)
		assert.Error(t, err, bad)
	}
	c := base
	c.TokenSecret = "abc\r\nX-Injected: 1"
	_, err = NewWriteClient(c, time.Second)
	assert.Error(t, err)
}

func TestNodeFromUPID(t *testing.T) {
	assert.Equal(t, "pbs1", NodeFromUPID("UPID:pbs1:00000001:00000002:00000000:6745A1B2:gc:store1:root@pam:"))
	assert.Equal(t, "", NodeFromUPID("nope"))
}
