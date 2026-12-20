package bot

import (
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/AlonaBot/AlonaBot/sdk/config"
	"github.com/AlonaBot/AlonaBot/sdk/render"
)

func TestReportEngine(t *testing.T) {
	schema, err := os.ReadFile("../../plugin_config_schema.json")
	if err != nil {
		t.Fatal(err)
	}
	for raw, want := range map[string]render.EngineName{
		`{"theme":"pig"}`:          "",
		`{"render_engine":"auto"}`: "",
		`{"render_engine":"blitz","theme":"random","random_themes":["pig"]}`: render.Blitz,
		`{"render_engine":"chromium"}`:                                       render.Chromium,
	} {
		cfg, err := config.Prepare(t.Context(), nil, schema, []byte(raw), false)
		if err != nil {
			t.Fatal(err)
		}
		if got := reportEngine(cfg.Values); got != want {
			t.Errorf("%s: got %q, want %q", raw, got, want)
		}
	}
}

func TestReportTheme(t *testing.T) {
	schema, err := os.ReadFile("../../plugin_config_schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]struct{ Options, Labels []string }
	if err := json.Unmarshal(schema, &fields); err != nil {
		t.Fatal(err)
	}
	all := fields["random_themes"].Options
	if len(all) == 0 || slices.Contains(all, "random") || !slices.Equal(fields["theme"].Options, append(slices.Clone(all), "random")) {
		t.Fatal("random choices must match the fixed themes")
	}
	for _, tc := range []struct {
		name, raw string
		want      []string
		fixed     bool
	}{
		{"default", `{}`, []string{"p5"}, true},
		{"existing config", `{"theme":"pig"}`, []string{"pig"}, true},
		{"fixed ignores selection", `{"theme":"trial","random_themes":["shan"]}`, []string{"trial"}, true},
		{"no selection", `{"theme":"random"}`, all, false},
		{"cleared", `{"theme":"random","random_themes":[]}`, all, false},
		{"one", `{"theme":"random","random_themes":["whale"]}`, []string{"whale"}, false},
		{"subset", `{"theme":"random","random_themes":["pig","minimal","pig"]}`, []string{"minimal", "pig"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := config.Prepare(t.Context(), nil, schema, []byte(tc.raw), false)
			if err != nil {
				t.Fatal(err)
			}
			// Exercise every possible draw without probabilistic assertions.
			var got []string
			for i := range tc.want {
				got = append(got, reportTheme(cfg.Values, func(n int) int {
					if tc.fixed || n != len(tc.want) {
						t.Fatalf("unexpected random draw from %d choices", n)
					}
					return i
				}))
			}
			if !slices.Equal(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}
