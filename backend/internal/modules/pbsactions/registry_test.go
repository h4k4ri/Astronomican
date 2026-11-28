package pbsactions

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type schemaEndpoint struct {
	Method string `json:"method"`
	Path   string `json:"path"`
	Params []struct {
		Name string `json:"name"`
	} `json:"params"`
}

func loadSchema(t *testing.T) []schemaEndpoint {
	t.Helper()
	raw, err := os.ReadFile("schema/pbs-api.json")
	require.NoError(t, err)
	var s struct {
		Endpoints []schemaEndpoint `json:"endpoints"`
	}
	require.NoError(t, json.Unmarshal(raw, &s))
	require.Len(t, s.Endpoints, 367, "PBS api-viewer snapshot")
	return s.Endpoints
}

func isExcluded(method, path string) bool {
	for _, x := range Excluded {
		if x.Method == method && x.Path == path {
			return true
		}
	}
	return false
}

// Every schema endpoint is exactly one of: an action, a generic read, or an
// excluded endpoint listed with a reason.
func TestEveryEndpointIsCoveredExactlyOnce(t *testing.T) {
	actions := map[string][]string{}
	for _, a := range All() {
		actions[a.Method+" "+a.Path] = append(actions[a.Method+" "+a.Path], a.Key)
	}
	reads := map[string]int{}
	for _, r := range ReadEndpoints {
		reads[r.Path]++
	}
	covered, excluded := 0, 0
	for _, e := range loadSchema(t) {
		id := e.Method + " " + e.Path
		if isExcluded(e.Method, e.Path) {
			excluded++
			assert.Empty(t, actions[id], "%s is excluded but has an action", id)
			if e.Method == http.MethodGet {
				assert.Zero(t, reads[e.Path], "%s is excluded but readable", id)
			}
			continue
		}
		covered++
		if e.Method == http.MethodGet && len(actions[id]) == 0 {
			assert.Equal(t, 1, reads[e.Path], "%s must be readable exactly once", id)
			continue
		}
		assert.Len(t, actions[id], 1, "%s must have exactly one action, got %v", id, actions[id])
	}
	assert.Equal(t, len(All())+len(ReadEndpoints), covered)
	assert.Equal(t, len(Excluded), excluded)
	t.Logf("PBS coverage: %d actions + %d reads = %d covered, %d excluded", len(All()), len(ReadEndpoints), covered, excluded)
}

func TestExclusionsHaveReasons(t *testing.T) {
	require.NotEmpty(t, Excluded)
	for _, x := range Excluded {
		assert.NotEmpty(t, x.Reason, x.Path)
	}
	for _, must := range []string{"/backup/_upgrade_/blob", "/reader/_upgrade_/chunk", "/access/ticket", "/nodes/{node}/termproxy", "/nodes/{node}/vncwebsocket"} {
		found := false
		for _, x := range Excluded {
			found = found || x.Path == must
		}
		assert.True(t, found, must)
	}
}

func TestSecretsAreFlagged(t *testing.T) {
	re := regexp.MustCompile(`(^|[-_])(password|secret|passphrase|token)([-_]|$)`)
	n := 0
	for _, a := range All() {
		for _, p := range a.Params {
			if re.MatchString(p.Name) {
				assert.True(t, p.Secret, "%s: %s must be Secret", a.Key, p.Name)
			}
			if p.Secret {
				n++
			}
		}
	}
	assert.Greater(t, n, 20)
	cases := map[string]string{
		"config.remote.create":                       "password",
		"config.s3.create":                           "secret-key",
		"config.notifications.endpoints.smtp.create": "password",
		"config.metrics.influxdb-http.create":        "token",
		"config.acme.plugins.create":                 "data",
		"config.tape-encryption-keys.update":         "new-password",
		"nodes.certificates.custom.upload":           "key",
	}
	for key, param := range cases {
		a := mustGet(t, key)
		found := false
		for _, p := range a.Params {
			if p.Name == param {
				found = true
				assert.True(t, p.Secret, "%s.%s", key, param)
			}
		}
		assert.True(t, found, "%s has no param %s", key, param)
	}
}

func TestDestructiveFlags(t *testing.T) {
	for _, a := range All() {
		if a.Method == http.MethodDelete || a.Method == http.MethodGet {
			assert.True(t, a.Destructive, "%s should require confirm", a.Key)
		}
	}
	for _, key := range []string{
		"admin.datastore.prune", "admin.datastore.prune-datastore", "nodes.disks.wipedisk.update",
		"tape.drive.format-media", "tape.media.destroy", "nodes.power", "nodes.services.stop", "admin.prune.run",
	} {
		assert.True(t, mustGet(t, key).Destructive, key)
	}
	for _, key := range []string{"admin.datastore.gc", "admin.datastore.verify", "config.prune.create", "config.datastore.update"} {
		assert.False(t, mustGet(t, key).Destructive, key)
	}
}

func TestPermissionsMatchAreasAndMigrations(t *testing.T) {
	files, err := filepath.Glob("../../../migrations/*.up.sql")
	require.NoError(t, err)
	defined := map[string]bool{}
	re := regexp.MustCompile(`'([a-z]+\.[a-z.]+)'\s*,\s*'[a-z]+'\s*,\s*'[a-z.]+'`)
	for _, f := range files {
		b, err := os.ReadFile(f)
		require.NoError(t, err)
		for _, m := range re.FindAllStringSubmatch(string(b), -1) {
			defined[m[1]] = true
		}
	}
	for _, a := range All() {
		assert.True(t, defined[a.Permission], "action %s uses undefined permission %s", a.Key, a.Permission)
		assert.True(t, strings.HasPrefix(a.Permission, "pbs."+Area(a.Path)+"."), "%s: %s vs area %s", a.Key, a.Permission, Area(a.Path))
	}
	for _, r := range ReadEndpoints {
		assert.True(t, defined[r.Permission], r.Permission)
		assert.Equal(t, ReadPermission(r.Path), r.Permission, r.Path)
	}
	for _, p := range []string{"pbs.connections.read", "pbs.connections.write", "pbs.connections.delete", "pbs.connections.execute"} {
		assert.True(t, defined[p], p)
	}
}

// Every readable GET passes the generic read validator once its path
// parameters are filled in, and maps to its area permission.
func TestEveryReadEndpointIsReachable(t *testing.T) {
	samples := map[string]string{
		"node": "localhost", "store": "store1", "name": "remote1", "id": "job-1", "realm": "pbs",
		"drive": "lto1", "s3-endpoint-id": "s3one", "userid": "root@pam", "token-name": "ci",
		"iface": "eth0", "service": "proxmox-backup", "uuid": "01234567-89ab-cdef-0123-456789abcdef",
		"fingerprint": strings.TrimSuffix(strings.Repeat("ab:", 32), ":"),
		"upid":        `UPID:localhost:00000C3A:0000A1B2:00000000:6745A1B2:garbage_collection:store1:root@pam:`,
	}
	for _, r := range ReadEndpoints {
		concrete := pathParamRe.ReplaceAllStringFunc(r.Path, func(m string) string {
			v, ok := samples[strings.Trim(m, "{}")]
			require.True(t, ok, "no sample for %s", m)
			require.True(t, pathParamPatterns[strings.Trim(m, "{}")].MatchString(v), m)
			return v
		})
		got, err := ValidateReadPath(concrete)
		if assert.NoError(t, err, concrete) {
			assert.Equal(t, r.Permission, ReadPermission(got), concrete)
		}
	}
}
