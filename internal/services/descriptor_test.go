package services

import (
	"slices"
	"strings"
	"testing"
)

const featuresHead = "service: github/acme/tally\n"

const goodFeatures = featuresHead + `program: tally
domains:
  - id: costs
    title: Costs
    owner: finops
    doc: platform/tally#costs
  - id: budgets
    title: Budgets
features:
  - id: cost-by-namespace
    title: Cost by namespace
    domain: costs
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
    domain: budgets
    status: planned
`

func TestADescriptorDeclaresDomainsAndFeatures(t *testing.T) {
	d, err := ParseDescriptor([]byte(goodFeatures), "github/acme/tally")
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Domains) != 2 || d.Domains[0].Doc != "platform/tally#costs" || d.Domains[0].Owner != "finops" {
		t.Fatalf("domains = %+v", d.Domains)
	}
	if got := d.DomainKey("costs"); got != "tally/costs" {
		t.Errorf("a domain of a program is keyed %q, want tally/costs", got)
	}
	if len(d.Features) != 2 {
		t.Fatalf("features = %+v", d.Features)
	}
	cost := d.Features[0]
	if cost.Domain != "costs" || cost.Status != "preview" || cost.Since != "1.4.0" {
		t.Errorf("cost-by-namespace = %+v", cost)
	}
	want := []string{"api: GET /v1/costs/**", "pages: Costs", "tools: get_costs", "commands: tally costs", "jobs: cost-sync", "events: Cost Viewed"}
	if got := cost.SurfaceList(); !slices.Equal(got, want) {
		t.Errorf("surfaces = %q, want %q", got, want)
	}
	if got := d.Features[1].Status; got != "planned" {
		t.Errorf("a planned feature is %q", got)
	}
	if got := d.Features[1].SurfaceList(); got == nil || len(got) != 0 {
		t.Errorf("a feature with no surfaces lists %v, want an empty list", got)
	}
}

// A file written before domains keeps its words: areas are its domains,
// and with no program each sits under its service (ORC-1030).
func TestAFileThatStillSaysAreasReadsAsDomains(t *testing.T) {
	d, err := ParseDescriptor([]byte(featuresHead+"areas:\n  - {id: costs, title: Costs}\nfeatures:\n  - {id: cost-by-namespace, title: Cost by namespace, area: costs}\n"), "github/acme/tally")
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Domains) != 1 || d.Features[0].Domain != "costs" || d.Features[0].Status != "released" {
		t.Fatalf("domains = %+v, features = %+v", d.Domains, d.Features)
	}
	if got := d.DomainKey("costs"); got != "github/acme/tally/costs" {
		t.Errorf("a domain with no program is keyed %q, want under its service", got)
	}
	_, err = ParseDescriptor([]byte(featuresHead+"areas:\n  - {id: costs, title: Costs}\ndomains:\n  - {id: costs, title: Costs}\nfeatures:\n  - {id: x, title: X, domain: costs}\n"), "github/acme/tally")
	if err == nil || !strings.Contains(err.Error(), "keep domains") {
		t.Errorf("a file with both words: err = %v", err)
	}
}

// A new product names its domains before their first features ship (ORC-1011).
func TestADomainMayHaveNoFeatureYet(t *testing.T) {
	domains := "domains:\n  - {id: costs, title: Costs}\n  - {id: budgets, title: Budgets}\n"
	for name, features := range map[string]string{
		"no feature in the file":  "",
		"a feature in one domain": "features:\n  - {id: cost-by-namespace, title: Cost by namespace, domain: costs}\n",
	} {
		t.Run(name, func(t *testing.T) {
			d, err := ParseDescriptor([]byte(featuresHead+domains+features), "github/acme/tally")
			if err != nil {
				t.Fatal(err)
			}
			if len(d.Domains) != 2 {
				t.Errorf("domains = %+v, want both", d.Domains)
			}
		})
	}
}

func TestADescriptorRefusesWhatTheHubWouldRefuse(t *testing.T) {
	area := "domains:\n  - {id: costs, title: Costs}\n"
	feature := func(extra string) string {
		return "features:\n  - {id: cost-by-namespace, title: Cost by namespace, domain: costs" + extra + "}\n"
	}
	cases := map[string]struct{ file, says string }{
		"a domain id that is no slug":   {"domains:\n  - {id: Costs, title: Costs}\n" + "features:\n  - {id: x, title: X, domain: Costs}\n", "domains[0] needs an id"},
		"a domain with no title":        {"domains:\n  - {id: costs}\n" + feature(""), "domains[0] needs an id"},
		"a domain listed twice":         {area + "  - {id: costs, title: Again}\n" + feature(""), `domain "costs" is listed twice`},
		"a feature id that is no slug":  {area + "features:\n  - {id: cost_by_namespace, title: X, domain: costs}\n", "features[0] needs an id"},
		"a feature listed twice":        {area + feature("") + "  - {id: cost-by-namespace, title: Again, domain: costs}\n", `feature "cost-by-namespace" is listed twice`},
		"a feature in a missing domain": {area + feature("") + "  - {id: budget-alerts, title: Budget alerts, domain: budgets}\n", `domain "budgets", which the file does not list`},
		"a feature with no domain":      {feature(""), `domain "costs", which the file does not list`},
		"a program that is no key":      {"program: Tally Co\n" + area + feature(""), `program "Tally Co"`},
		"an unknown status":             {area + feature(", status: beta"), `status "beta"`},
		"an unknown surface kind":       {area + feature(", surfaces: {screens: [Costs]}"), `surface kind "screens"`},
		"an empty surface":              {area + feature(`, surfaces: {pages: [""]}`), "empty pages surface"},
		"an unknown key in a feature":   {area + feature(", owner: someone"), "field owner not found"},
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
