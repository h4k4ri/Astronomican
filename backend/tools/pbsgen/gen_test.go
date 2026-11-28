package main

import (
	"os"
	"testing"
)

const (
	snapshotPath = "../../internal/modules/pbsactions/schema/pbs-api.json"
	registryPath = "../../internal/modules/pbsactions/registry_gen.go"
)

// The committed registry must be exactly what the generator produces from
// the committed snapshot (run `go generate ./internal/modules/pbsactions`).
func TestRegistryIsUpToDate(t *testing.T) {
	snap, err := loadSnapshot(snapshotPath)
	if err != nil {
		t.Fatal(err)
	}
	want, err := generate(snap, "schema/pbs-api.json")
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(registryPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Fatal("registry_gen.go is stale: run go generate ./internal/modules/pbsactions")
	}
}

func TestEveryEndpointIsClassifiedOnce(t *testing.T) {
	snap, err := loadSnapshot(snapshotPath)
	if err != nil {
		t.Fatal(err)
	}
	m, err := buildModel(snap)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(m.Actions) + len(m.Reads) + len(m.Excluded); got != len(snap.Endpoints) {
		t.Fatalf("actions+reads+excluded = %d, schema has %d endpoints", got, len(snap.Endpoints))
	}
}

func TestSecretDetection(t *testing.T) {
	for _, name := range []string{"password", "new-password", "secret-key", "access-key", "token", "eab_hmac_key", "client-key", "key", "totp"} {
		if !isSecretParam("/x", name) {
			t.Errorf("%s should be secret", name)
		}
	}
	for _, name := range []string{"keep-last", "comment", "fingerprint", "encryption-key", "hint", "keyring", "store"} {
		if isSecretParam("/x", name) {
			t.Errorf("%s should not be secret", name)
		}
	}
	if !isSecretParam("/config/acme/plugins", "data") {
		t.Error("ACME plugin data carries DNS API credentials")
	}
}

func TestActionKeys(t *testing.T) {
	collections := map[string]bool{"/config/remote": true}
	cases := map[[2]string]string{
		{"POST", "/config/remote"}:                        "config.remote.create",
		{"PUT", "/config/remote/{name}"}:                  "config.remote.update",
		{"DELETE", "/config/remote/{name}"}:               "config.remote.delete",
		{"POST", "/admin/datastore/{store}/gc"}:           "admin.datastore.gc",
		{"PUT", "/nodes/{node}/network"}:                  "nodes.network.reload",
		{"POST", "/nodes/{node}/services/{service}/stop"}: "nodes.services.stop",
	}
	for mp, want := range cases {
		if got := actionKey(Endpoint{Method: mp[0], Path: mp[1]}, collections); got != want {
			t.Errorf("%s %s: got %s, want %s", mp[0], mp[1], got, want)
		}
	}
}
