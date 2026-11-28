// Command pbsgen generates the Proxmox Backup Server action registry
// (internal/modules/pbsactions/registry_gen.go) from a committed snapshot of
// the PBS API schema, so the registry is reproducible and never hand-written.
//
//	# refresh the snapshot from the api-viewer (apidoc.js) and regenerate
//	go run ./tools/pbsgen -import /path/to/apidoc.js \
//	    -schema internal/modules/pbsactions/schema/pbs-api.json \
//	    -out internal/modules/pbsactions/registry_gen.go
//
//	# regenerate from the committed snapshot (what go:generate runs)
//	go generate ./internal/modules/pbsactions
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
)

func main() {
	importPath := flag.String("import", "", "apidoc.js from https://pbs.proxmox.com/docs/api-viewer/ (refreshes -schema)")
	schemaPath := flag.String("schema", "schema/pbs-api.json", "trimmed schema snapshot")
	outPath := flag.String("out", "registry_gen.go", "generated Go file")
	flag.Parse()

	if *importPath != "" {
		snap, err := importAPIDoc(*importPath)
		if err != nil {
			fail(err)
		}
		if err := writeSnapshot(*schemaPath, snap); err != nil {
			fail(err)
		}
		fmt.Fprintf(os.Stderr, "pbsgen: %d endpoints written to %s\n", len(snap.Endpoints), *schemaPath)
	}

	snap, err := loadSnapshot(*schemaPath)
	if err != nil {
		fail(err)
	}
	out, err := generate(snap, filepath.ToSlash(filepath.Join("schema", filepath.Base(*schemaPath))))
	if err != nil {
		fail(err)
	}
	if err := os.WriteFile(*outPath, out, 0o644); err != nil {
		fail(err)
	}
}

func generate(snap *Snapshot, schemaName string) ([]byte, error) {
	m, err := buildModel(snap)
	if err != nil {
		return nil, err
	}
	return render(m, schemaName)
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "pbsgen:", err)
	os.Exit(1)
}
