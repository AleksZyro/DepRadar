package version

import (
	"testing"

	"github.com/AleksZyro/DepRadar/internal/model"
)

func TestLatestStable(t *testing.T) {
	tests := []struct {
		eco        model.Ecosystem
		name, want string
		candidates []string
	}{
		{model.NPM, "demo", "1.10.0", []string{"1.9.0", "1.10.0", "2.0.0-rc.1", "3.0", "garbage"}},
		{model.Python, "demo", "1!1.0.post1", []string{"99.1", "2!1.0rc1", "2!1.0.dev1", "1!1.0.post1", "1!1.0.post1+local"}},
		{model.Go, "example.org/tool/v2", "v2.10.0", []string{"v2.9.0", "v2.10.0", "v3.0.0", "v2.11.0-beta.1", "v2.10.1-0.20260101000000-abcdefabcdef"}},
		{model.Go, "example.org/tool", "v2.0.0+incompatible", []string{"v1.9.0", "v2.0.0+incompatible"}},
		{model.NuGet, "demo", "01.2.0.10", []string{"1.2.0.9", "01.2.0.10", "2.0.0-RC.1", "1.2.0.11.1"}},
	}
	for _, tc := range tests {
		t.Run(string(tc.eco)+tc.name+tc.want, func(t *testing.T) {
			if got := LatestStable(tc.eco, tc.name, tc.candidates); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestClassify(t *testing.T) {
	tests := []struct {
		eco             model.Ecosystem
		current, latest string
		want            model.Status
	}{
		{model.NPM, "1.1.2", "1.1.3", model.Patch},
		{model.NPM, "1.9.0", "1.10.0", model.Minor},
		{model.NPM, "1.0.0", "2.0.0", model.Major},
		{model.NPM, "2.0.0", "1.8.0", model.UpToDate},
		{model.NPM, "1.0.0-beta.1", "1.0.0", model.Update},
		{model.NPM, "^1.0.0", "1.8.0", model.Unknown},
		{model.NPM, "", "1.8.0", model.Unknown},
		{model.Python, "1.2", "1.2.0", model.UpToDate},
		{model.Python, "1.2", "1.2.1", model.Patch},
		{model.Python, "1.2", "1.3", model.Minor},
		{model.Python, "1.2", "1.2.post1", model.Update},
		{model.Python, "1.2.0.4", "1.2.0.5", model.Update},
		{model.Python, "5", "1!1", model.Update},
		{model.NuGet, "1.0.0.9", "1.0.0.10", model.Update},
		{model.Go, "v0.1.0", "v0.2.0", model.Minor},
	}
	for _, tc := range tests {
		t.Run(string(tc.eco)+"/"+tc.current+"/"+tc.latest, func(t *testing.T) {
			got, reason := Classify(tc.eco, "example.org/module", tc.current, tc.latest)
			if got != tc.want {
				t.Fatalf("got %q (%s), want %q", got, reason, tc.want)
			}
		})
	}
}
