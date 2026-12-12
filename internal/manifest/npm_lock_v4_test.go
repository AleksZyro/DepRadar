package manifest

import (
	"testing"

	"github.com/AleksZyro/DepRadar/internal/model"
)

func TestNPMLockV4(t *testing.T) {
	const manifest = `{"dependencies":{"react":"^18.0.0"}}`
	const stale = `{"dependencies":{"react":"^19.0.0"}}`
	const lock = `{"lockfileVersion":4,"packages":{"":{"dependencies":{"react":"^18.0.0"}},"node_modules/react":{"version":"18.2.0"},"node_modules/transitive":{"version":"1.0.0"}}}`
	const missingRoot = `{"lockfileVersion":4,"packages":{"node_modules/react":{"version":"18.2.0"}}}`

	for _, tc := range []struct {
		name, manifest, lock, declared, resolved string
		wantErr                                  bool
	}{
		{"direct", manifest, lock, "^18.0.0", "18.2.0", false},
		{"standalone", "", lock, "^18.0.0", "18.2.0", false},
		{"stale", stale, lock, "^19.0.0", "", false},
		{"missing root", manifest, missingRoot, "^18.0.0", "", true},
		{"standalone missing root", "", missingRoot, "", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var deps []model.Dependency
			if tc.manifest != "" {
				var err error
				deps, err = parseNPM([]byte(tc.manifest))
				if err != nil {
					t.Fatal(err)
				}
			}
			got, err := applyNPMLock(deps, []byte(tc.lock))
			if (err != nil) != tc.wantErr {
				t.Fatalf("unexpected error: %v", err)
			}
			if tc.declared == "" {
				if len(got) != 0 {
					t.Fatalf("got %+v, want no dependencies", got)
				}
				return
			}
			if len(got) != 1 || got[0].Name != "react" || got[0].Declared != tc.declared || got[0].Resolved != tc.resolved || got[0].Current != tc.resolved || got[0].Skip != "" {
				t.Fatalf("got %+v (%v)", got, err)
			}
			if tc.resolved != "" && got[0].Source != "lockfile" {
				t.Fatalf("unexpected source: %q", got[0].Source)
			}
		})
	}
}
