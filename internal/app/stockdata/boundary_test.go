package stockdata

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTransportLayersDoNotReachIntoRawTDXClient(t *testing.T) {
	// The HTTP transport (pkg/server) was removed in WAN-418. The remaining
	// transports are the CLI and the MyGo desktop app; both must go through
	// the typed service boundary instead of reaching into *tdx.Client.
	for _, directory := range []string{
		filepath.Join("..", "..", "..", "cmd", "cli"),
		filepath.Join("..", "..", "..", "internal", "desktop"),
	} {
		entries, err := os.ReadDir(directory)
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") ||
				strings.HasSuffix(entry.Name(), "_test.go") {
				continue
			}
			path := filepath.Join(directory, entry.Name())
			source, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			text := string(source)
			for _, forbidden := range []string{"*tdx.Client", ".Client.", "ExecDo("} {
				if strings.Contains(text, forbidden) {
					t.Errorf("%s reaches through the typed service boundary using %q", path, forbidden)
				}
			}
		}
	}
}
