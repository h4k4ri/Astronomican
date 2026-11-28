package main

import (
	"os/exec"
	"strings"
	"testing"
)

// The MCP binary must only link internal packages that cannot write to
// Proxmox. In particular it must never link the modules that hold write paths
// (cloudinit, nodes, proxmox), whose clients expose Post/Put/Delete.
var allowedInternal = map[string]bool{
	"github.com/h4k4ri/astronomican/backend/cmd/mcp":                  true,
	"github.com/h4k4ri/astronomican/backend/internal/mcp":             true,
	"github.com/h4k4ri/astronomican/backend/internal/shared/config":   true,
	"github.com/h4k4ri/astronomican/backend/internal/shared/database": true,
	"github.com/h4k4ri/astronomican/backend/internal/shared/logger":   true,
	"github.com/h4k4ri/astronomican/backend/internal/shared/pveread":  true,
	"github.com/h4k4ri/astronomican/backend/internal/shared/response": true,
	"github.com/h4k4ri/astronomican/backend/internal/shared/security": true,
}

func TestMCPBinaryLinksOnlyReadOnlyPackages(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", "-f", "{{.ImportPath}}", "github.com/h4k4ri/astronomican/backend/cmd/mcp").CombinedOutput()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, out)
	}
	for _, pkg := range strings.Fields(string(out)) {
		if !strings.HasPrefix(pkg, "github.com/h4k4ri/astronomican/backend/") {
			continue
		}
		if !allowedInternal[pkg] {
			t.Errorf("cmd/mcp must not depend on %s", pkg)
		}
	}
}
