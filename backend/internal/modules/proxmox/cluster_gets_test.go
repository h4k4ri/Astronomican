package proxmox

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeClusterReadClient struct {
	getCalls         []string
	getWithParams    []string
	getErrByPath     map[string]error
	getWithParamsErr error
}

func (f *fakeClusterReadClient) Get(_ context.Context, path string, v interface{}) error {
	f.getCalls = append(f.getCalls, path)
	if out, ok := v.(*any); ok {
		*out = map[string]any{"data": []any{map[string]any{"name": "child-a"}}}
	}
	if f.getErrByPath != nil {
		if err, ok := f.getErrByPath[path]; ok {
			return err
		}
	}
	return nil
}

func (f *fakeClusterReadClient) GetWithParams(_ context.Context, path string, d interface{}, v interface{}) error {
	f.getWithParams = append(f.getWithParams, path)
	if out, ok := v.(*any); ok {
		*out = map[string]any{"data": map[string]any{"path": path, "params": d}}
	}
	return f.getWithParamsErr
}

func TestNormalizeClusterPath(t *testing.T) {
	assert.Equal(t, "/cluster/status", normalizeClusterPath("cluster/status"))
	assert.Equal(t, "/cluster/status", normalizeClusterPath("/cluster/status"))
	assert.Equal(t, "/cluster/status", normalizeClusterPath("//cluster//status"))
	assert.Equal(t, "/", normalizeClusterPath(""))
}

func TestJoinClusterEndpoint(t *testing.T) {
	assert.Equal(t, "/cluster/ha/resources", JoinClusterEndpoint("/cluster/ha", "resources"))
	assert.Equal(t, "/cluster/ha/resources", JoinClusterEndpoint("cluster/ha", "/resources"))
	assert.Equal(t, "/resources", JoinClusterEndpoint("/", "resources"))
}

func TestClusterRawGetUsesGetWhenNoParams(t *testing.T) {
	client := &fakeClusterReadClient{}

	out, err := ClusterRawGet(context.Background(), client, "cluster/status", nil)
	require.NoError(t, err)

	assert.Len(t, client.getCalls, 1)
	assert.Equal(t, "/cluster/status", client.getCalls[0])
	assert.Len(t, client.getWithParams, 0)
	assert.NotNil(t, out)
}

func TestClusterRawGetUsesGetWithParamsWhenParamsPresent(t *testing.T) {
	client := &fakeClusterReadClient{}

	out, err := ClusterRawGet(context.Background(), client, "/cluster/log", map[string]any{"max": 20})
	require.NoError(t, err)

	assert.Len(t, client.getCalls, 0)
	assert.Len(t, client.getWithParams, 1)
	assert.Equal(t, "/cluster/log", client.getWithParams[0])
	assert.NotNil(t, out)
}

func TestCollectClusterGETsContinuesOnError(t *testing.T) {
	client := &fakeClusterReadClient{
		getErrByPath: map[string]error{
			"/cluster/status": errors.New("boom"),
		},
	}

	results := CollectClusterGETs(context.Background(), client, []ClusterGetEndpoint{
		{Name: "ok", Path: "/cluster"},
		{Name: "fail", Path: "/cluster/status"},
	})

	require.Len(t, results, 2)
	assert.Equal(t, "ok", results[0].Name)
	assert.Empty(t, results[0].Error)
	assert.Equal(t, "fail", results[1].Name)
	assert.NotEmpty(t, results[1].Error)
}

func TestDiscoverChildren(t *testing.T) {
	client := &fakeClusterReadClient{}

	children, err := DiscoverChildren(context.Background(), client, "/cluster")
	require.NoError(t, err)

	assert.Equal(t, []string{"/cluster/child-a"}, children)
}

func TestNormalizeClusterEndpointDataForSDNVnets(t *testing.T) {
	raw := map[string]any{
		"data": []any{
			map[string]any{"vnet": "vnet10", "alias": "demo"},
			map[string]any{"vnet": "sdn/vnet11", "alias": "poc"},
			map[string]any{"name": "vnet10"},
		},
	}

	got := normalizeClusterEndpointData("sdn_vnets", raw)

	assert.Equal(t, []string{"vnet10", "vnet11"}, got)
}

func TestNormalizeClusterEndpointDataPreservesOtherEndpoints(t *testing.T) {
	raw := map[string]any{"data": []any{map[string]any{"name": "vmbr0"}}}

	got := normalizeClusterEndpointData("cluster_status", raw)

	assert.Equal(t, raw, got)
}
