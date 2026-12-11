package wordpress

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// TestFixtures runs the analyzer over saved homepages in testdata/. Every
// detection miss found in the accuracy test (docs/launch-test.md, Layer 3)
// becomes a fixture here.
func TestFixtures(t *testing.T) {
	raw, err := os.ReadFile("testdata/fixtures.json")
	if err != nil {
		t.Fatal(err)
	}
	var fx []struct {
		File, Target, Final, Verdict, Version string
		Headers                               map[string]string
		Components                            []string
	}
	if err := json.Unmarshal(raw, &fx); err != nil {
		t.Fatal(err)
	}
	for _, c := range fx {
		t.Run(c.File+"→"+c.Final, func(t *testing.T) {
			body, err := os.ReadFile(filepath.Join("testdata", c.File))
			if err != nil {
				t.Fatal(err)
			}
			h := http.Header{}
			for k, v := range c.Headers {
				h.Set(k, v)
			}
			f, _ := run(t, h, string(body), c.Target, c.Final, Options{Components: len(c.Components) > 0})
			if string(f.Verdict) != c.Verdict {
				t.Fatalf("verdict %q, want %q (evidence %v)", f.Verdict, c.Verdict, f.Evidence)
			}
			if c.Version != "" && f.Version != c.Version {
				t.Errorf("version %q, want %q", f.Version, c.Version)
			}
			for _, comp := range c.Components {
				if !slices.Contains(f.Components, comp) {
					t.Errorf("missing component %s in %v", comp, f.Components)
				}
			}
		})
	}
}
