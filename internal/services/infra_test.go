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

// project is the least infra accepts: a version, one environment, and where
// its Terraform is built from. Tests add to config after it.
const project = "version: 1\nenvironments:\n  prod:\n    description: Production\n    vars_file: prod.tfvars\n    state_container: prod\nconfig:\n  terraform:\n    build_context: .\n"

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
		files[root+"/infra.yaml"] = "version: 1\nenvironments:\n  prod: {description: Production, vars_file: prod.tfvars, state_container: prod}\nvars:\n  org: acme\n  project: github/${var.org}/platform\n  root: " + root + "\nconfig:\n  terraform:\n    build_context: .\n    image: \"${var.org}/{username}\"\n  orrery:\n    service: ${var.project}/${var.root}\n"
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
	})
	same(t, found.Roots, []Root{{File: "a/infra.yaml", Service: "github/acme/edge/a"}})
	if len(found.Problems) != 1 || !strings.Contains(found.Problems[0], "github/other/edge") {
		t.Errorf("problems = %v", found.Problems)
	}
}

// full is an infra project as a team writes one: variables, a registry, a
// state store, two environments with drift, and the catalog it reports to.
const full = `version: 1
vars:
  project: platform-dns
config:
  tenant_id: 00000000-0000-0000-0000-000000000000
  acr_name: acmeregistry
  terraform:
    registry: acmeregistry.azurecr.io
    image: ${var.project}
    build_context: .
    dockerfile: Dockerfile
    keyvault: acme-kv
    tf_project: terraform
  orrery:
    url: https://orrery.example.com
    service: github/acme/edge/dns
environments:
  prod:
    description: Production
    vars_file: vars/prod.tfvars
    state_container: prod
    drift:
      schedule: "0 6 * * *"
  test:
    description: Test
    vars_file: vars/test.tfvars
    state_container: test
utilities:
  - name: fmt
    commands: [terraform fmt -recursive]
`

// legacy is a project from infra's first release: the single depot block,
// no catalog, and nothing added since.
const legacy = `version: 1
config:
  tenant_id: 00000000-0000-0000-0000-000000000000
  terraform:
    build_context: ..
    platform: linux/amd64
  depot:
    template: depot.bicep
environments:
  dev:
    description: Development
    vars_file: dev.tfvars
    state_container: tfstate-dev
`

// shelf is another tool's settings file that is also called infra.yaml.
const shelf = `id: infra
description: Plans and applies the estate's infrastructure.
authority: platform
product: infra
serve:
  paths: [/v1/plans]
levels:
  - name: read
    scopes: [plans.read]
`

func TestOnlyAnInfraProjectFileIsARoot(t *testing.T) {
	found := readRoots(t, "github/acme/edge", "edge", map[string]string{
		"dns/infra.yaml":          full,
		"dns/main.tf":             "",
		"zone/infra.yaml":         project,
		"config/shelf/infra.yaml": shelf,
		"config/shelf/README.md":  "the shelf",
		"empty/infra.yaml":        "",
		"list/infra.yaml":         "- version: 1\n",
		"half/infra.yaml":         "version: 1\nconfig:\n  terraform:\n    build_context: .\n",
		"legacy/infra.yaml":       legacy,
	})
	same(t, shape("github/acme/edge", found), map[string]string{
		"github/acme/edge/dns":    "dns infrastructure Terraform root",
		"github/acme/edge/legacy": "legacy infrastructure Terraform root",
		"github/acme/edge/zone":   "zone infrastructure Terraform root",
	})
	same(t, found.Roots, []Root{
		{File: "dns/infra.yaml", Service: "github/acme/edge/dns"},
		{File: "legacy/infra.yaml", Service: "github/acme/edge/legacy"},
		{File: "zone/infra.yaml", Service: "github/acme/edge/zone"},
	})
	same(t, found.NotProjects, []string{"config/shelf/infra.yaml", "empty/infra.yaml", "half/infra.yaml", "list/infra.yaml"})
	same(t, found.Problems, []string(nil))
}

func TestAForeignInfraFileMakesNoTerraformFolderARoot(t *testing.T) {
	tf := map[string]string{"ops/main.tf": "resource \"null_resource\" \"a\" {}\n", "ops/README.md": ""}
	with := func(text string) map[string]string {
		out := map[string]string{"ops/infra.yaml": text}
		for k, v := range tf {
			out[k] = v
		}
		return out
	}
	same(t, detect(with(shelf), "edge"), detect(tf, "edge"))
	same(t, detect(with(project), "edge"), []string{"ops infrastructure Terraform edge"})
}

func TestAnInfraFileThatCannotBeReadChangesNothing(t *testing.T) {
	files := map[string][]byte{
		"kept/infra.yaml":   nil,
		"broken/infra.yaml": []byte("version: 1\nconfig: [\n"),
		"vars/infra.yaml":   []byte("vars:\n  a: b\n" + project + "  orrery:\n    service: ${var.missing}\n"),
		"new/infra.yaml":    nil,
	}
	previous := &Found{Commit: "a", Rules: Rules, Roots: []Root{
		{File: "broken/infra.yaml", Service: "github/acme/edge/broken"},
		{File: "kept/infra.yaml", Service: "github/acme/edge/network"},
		{File: "vars/infra.yaml", Service: "github/acme/edge/vars"},
	}}
	found, _, err := Read(context.Background(), memFiles{commit: "b", files: files}, "github/acme/edge", "edge", previous, Bots{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	same(t, found.Roots, previous.Roots)
	if len(found.Problems) != 4 {
		t.Fatalf("each unreadable infra.yaml is a problem: %v", found.Problems)
	}
	for i, want := range []string{"broken/infra.yaml", "kept/infra.yaml", "new/infra.yaml", "vars/infra.yaml"} {
		if !strings.HasPrefix(found.Problems[i], want+": ") {
			t.Errorf("problem %d = %q, want it about %s", i, found.Problems[i], want)
		}
	}
	if !strings.Contains(found.Problems[2], "no root until it can be read") || !strings.Contains(found.Problems[1], "github/acme/edge/network, stands") {
		t.Errorf("problems = %v", found.Problems)
	}
	if !found.IsRoot("github/acme/edge/network") || found.IsRoot("github/acme/edge/new") {
		t.Errorf("roots = %v", found.Roots)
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
