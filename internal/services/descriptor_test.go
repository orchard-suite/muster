package services

import (
	"slices"
	"strings"
	"testing"
)

const featuresHead = "service: github/acme/tally\n"

const goodFeatures = featuresHead + `areas:
  - id: costs
    title: Costs
    doc: platform/tally#costs
  - id: budgets
    title: Budgets
features:
  - id: cost-by-namespace
    title: Cost by namespace
    area: costs
    status: preview
    since: 1.4.0
    doc: https://docs.example.com/tally#cost-by-namespace
    surfaces:
      api: ["GET /v1/costs/**"]
      pages: [Costs]
      tools: [get_costs]
      commands: [tally costs]
      jobs: [cost-sync]
      events: [Cost Viewed]
  - id: budget-alerts
    title: Budget alerts
    area: budgets
`

func TestADescriptorDeclaresAreasAndFeatures(t *testing.T) {
	d, err := ParseDescriptor([]byte(goodFeatures), "github/acme/tally")
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Areas) != 2 || d.Areas[0].Doc != "platform/tally#costs" {
		t.Fatalf("areas = %+v", d.Areas)
	}
	if len(d.Features) != 2 {
		t.Fatalf("features = %+v", d.Features)
	}
	cost := d.Features[0]
	if cost.Area != "costs" || cost.Status != "preview" || cost.Since != "1.4.0" {
		t.Errorf("cost-by-namespace = %+v", cost)
	}
	want := []string{"api: GET /v1/costs/**", "pages: Costs", "tools: get_costs", "commands: tally costs", "jobs: cost-sync", "events: Cost Viewed"}
	if got := cost.SurfaceList(); !slices.Equal(got, want) {
		t.Errorf("surfaces = %q, want %q", got, want)
	}
	if got := d.Features[1].Status; got != "released" {
		t.Errorf("a feature with no status is %q, want released", got)
	}
	if got := d.Features[1].SurfaceList(); got == nil || len(got) != 0 {
		t.Errorf("a feature with no surfaces lists %v, want an empty list", got)
	}
}

func TestADescriptorRefusesWhatTheHubWouldRefuse(t *testing.T) {
	area := "areas:\n  - {id: costs, title: Costs}\n"
	feature := func(extra string) string {
		return "features:\n  - {id: cost-by-namespace, title: Cost by namespace, area: costs" + extra + "}\n"
	}
	cases := map[string]struct{ file, says string }{
		"an area id that is no slug":   {"areas:\n  - {id: Costs, title: Costs}\n" + "features:\n  - {id: x, title: X, area: Costs}\n", "areas[0] needs an id"},
		"an area with no title":        {"areas:\n  - {id: costs}\n" + feature(""), "areas[0] needs an id"},
		"an area listed twice":         {area + "  - {id: costs, title: Again}\n" + feature(""), `area "costs" is listed twice`},
		"a feature id that is no slug": {area + "features:\n  - {id: cost_by_namespace, title: X, area: costs}\n", "features[0] needs an id"},
		"a feature listed twice":       {area + feature("") + "  - {id: cost-by-namespace, title: Again, area: costs}\n", `feature "cost-by-namespace" is listed twice`},
		"a feature in a missing area":  {area + feature("") + "  - {id: budget-alerts, title: Budget alerts, area: budgets}\n", `area "budgets", which the file does not list`},
		"a feature with no area":       {feature(""), `area "costs", which the file does not list`},
		"an unknown status":            {area + feature(", status: beta"), `status "beta"`},
		"an unknown surface kind":      {area + feature(", surfaces: {screens: [Costs]}"), `surface kind "screens"`},
		"an empty surface":             {area + feature(`, surfaces: {pages: [""]}`), "empty pages surface"},
		"an area with no feature":      {area + "  - {id: budgets, title: Budgets}\n" + feature(""), `area "budgets" has no feature`},
		"an unknown key in a feature":  {area + feature(", owner: someone"), "field owner not found"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := ParseDescriptor([]byte(featuresHead+c.file), "github/acme/tally")
			if err == nil || !strings.Contains(err.Error(), c.says) {
				t.Errorf("err = %v, want one that says %q", err, c.says)
			}
		})
	}
}
