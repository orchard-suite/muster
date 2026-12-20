package services

import (
	"context"
	"strings"
	"testing"
)

func readRoots(t *testing.T, repoKey, repoName string, files map[string]string) *Found {
	t.Helper()
	raw := map[string][]byte{}
	for p, s := range files {
		raw[p] = []byte(s)
	}
	found, _, err := Read(context.Background(), memFiles{commit: "a", files: raw}, repoKey, repoName, nil, Bots{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return found
}

// shape is each service as key, path, type, and language, and whether an infra.yaml names it.
func shape(repoKey string, f *Found) map[string]string {
	out := map[string]string{}
	for _, s := range f.Services {
		key := Key(repoKey, s.ID)
		root := ""
		if f.IsRoot(key) {
			root = " root"
		}
		out[key] = s.Path + " " + s.Type + " " + s.Language + root
	}
	return out
}

const project = "version: 1\nconfig:\n  terraform:\n    build_context: .\n"

func TestARootAndASubfolderWithOnlyAnInfraFileAreBothRoots(t *testing.T) {
	found := readRoots(t, "github/acme/edge", "edge", map[string]string{
		"infra.yaml":     project,
		"main.tf":        "resource \"null_resource\" \"a\" {}\n",
		"dns/infra.yaml": project,
		"dns/README.md":  "the zone",
	})
	same(t, shape("github/acme/edge", found), map[string]string{
		"github/acme/edge":     " infrastructure Terraform root",
		"github/acme/edge/dns": "dns infrastructure Terraform root",
	})
	for _, s := range found.Services {
		if s.ID == "dns" && (s.Name != "dns" || !s.Files.Readme) {
			t.Errorf("a made root is made as any service, with what sits beside it: %+v", s)
		}
	}
	same(t, found.Roots, []Root{{File: "dns/infra.yaml", Service: "github/acme/edge/dns"}, {File: "infra.yaml", Service: "github/acme/edge"}})
}

func TestARootInfraFileNamesTheFolderItsTerraformLivesIn(t *testing.T) {
	found := readRoots(t, "github/acme/edge", "edge", map[string]string{
		"infra.yaml":             project + "  orrery:\n    url: https://orrery.example.com\n    service: github/acme/edge/terraform\n",
		"main.go":                "package main\nfunc main() {}\n",
		"terraform/main.tf":      "terraform {\n  backend \"azurerm\" {}\n}\n",
		"terraform/variables.tf": "",
	})
	same(t, shape("github/acme/edge", found), map[string]string{
		"github/acme/edge":           " tool Go",
		"github/acme/edge/terraform": "terraform infrastructure Terraform root",
	})
}

func TestAMonorepoNamesEachRootByItsVariables(t *testing.T) {
	files := map[string]string{}
	for _, root := range []string{"network", "dns", "data", "apps"} {
		files[root+"/infra.yaml"] = "version: 1\nvars:\n  org: acme\n  project: github/${var.org}/platform\n  root: " + root + "\nconfig:\n  terraform:\n    build_context: .\n    image: \"${var.org}/{username}\"\n  orrery:\n    service: ${var.project}/${var.root}\n"
		files[root+"/main.tf"] = ""
	}
	files["network/.terraform/modules/vnet/infra.yaml"] = project
	files["dns/.infra/cache/infra.yaml"] = project
	found := readRoots(t, "github/acme/platform", "platform", files)
	same(t, shape("github/acme/platform", found), map[string]string{
		"github/acme/platform/apps":    "apps infrastructure Terraform root",
		"github/acme/platform/data":    "data infrastructure Terraform root",
		"github/acme/platform/dns":     "dns infrastructure Terraform root",
		"github/acme/platform/network": "network infrastructure Terraform root",
	})
	if len(found.Roots) != 4 || len(found.Problems) != 0 {
		t.Errorf("one root per infra.yaml outside vendored copies: %+v %v", found.Roots, found.Problems)
	}
}

func TestAKeyNamingNoFolderSitsInItsInfraFilesFolder(t *testing.T) {
	found := readRoots(t, "github/acme/platform", "platform", map[string]string{
		"stacks/prod/infra.yaml": project + "  orrery:\n    service: github/acme/platform/prod-network\n",
	})
	same(t, shape("github/acme/platform", found), map[string]string{
		"github/acme/platform/prod-network": "stacks/prod infrastructure Terraform root",
	})
}

func TestAnInfraFileThatCannotNameItsServiceIsItsFolders(t *testing.T) {
	found := readRoots(t, "github/acme/edge", "edge", map[string]string{
		"a/infra.yaml": project + "  orrery:\n    service: github/other/edge\n",
		"b/infra.yaml": "vars:\n  a: b\n" + project + "  orrery:\n    service: ${var.missing}\n",
	})
	same(t, found.Roots, []Root{{File: "a/infra.yaml", Service: "github/acme/edge/a"}, {File: "b/infra.yaml", Service: "github/acme/edge/b"}})
	if len(found.Problems) != 2 || !strings.Contains(found.Problems[0], "github/other/edge") || !strings.Contains(found.Problems[1], "undefined variable references") {
		t.Errorf("problems = %v", found.Problems)
	}
}

func TestAServiceAnOrreryFileDescribesIsNotMadeTwice(t *testing.T) {
	found := readRoots(t, "github/acme/edge", "edge", map[string]string{
		"orrery.yaml": "service: github/acme/edge/zone\n",
		"infra.yaml":  project + "  orrery:\n    service: github/acme/edge/zone\n",
	})
	if len(found.Services) != 0 || !found.IsRoot("github/acme/edge/zone") || found.Describing("github/acme/edge/zone") == nil {
		t.Errorf("services = %+v, roots = %+v", found.Services, found.Roots)
	}
}

func TestInfraVariablesResolveAsInfraResolvesThem(t *testing.T) {
	for _, c := range []struct{ name, text, want, err string }{
		{"no vars", "config:\n  orrery:\n    service: GitHub/Acme/Edge\n", "github/acme/edge", ""},
		{"none named", "version: 1\n", "", ""},
		{"chained", "vars:\n  a: ${var.b}/x\n  b: ${var.c}\n  c: github/acme\nconfig:\n  orrery:\n    service: ${var.a}\n", "github/acme/x", ""},
		{"dotted name", "vars:\n  repo.key: github/acme/edge\nconfig:\n  orrery:\n    service: ${var.repo.key}\n", "github/acme/edge", ""},
		{"runtime placeholder kept", "vars:\n  a: b\nconfig:\n  orrery:\n    service: x/{username}\n", "x/{username}", ""},
		{"cycle", "vars:\n  a: ${var.b}\n  b: ${var.a}\n", "", "circular variable references detected: [a b]"},
		{"undefined anywhere", "vars:\n  a: b\n# ${var.nope}\n", "", "undefined variable references: [${var.nope}]"},
		{"undefined without vars is left", "config:\n  orrery:\n    service: ${var.nope}\n", "${var.nope}", ""},
	} {
		got, err := InfraService([]byte(c.text))
		if c.err != "" {
			if err == nil || !strings.Contains(err.Error(), c.err) {
				t.Errorf("%s: err = %v, want %q", c.name, err, c.err)
			}
			continue
		}
		if err != nil || got != c.want {
			t.Errorf("%s: got %q, %v; want %q", c.name, got, err, c.want)
		}
	}
}
