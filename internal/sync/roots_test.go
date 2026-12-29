package sync

import (
	"context"
	"sort"
	"testing"

	"github.com/orchard-suite/muster/internal/catalog"
	"github.com/orchard-suite/muster/internal/services"
)

// treeAt is one commit of a repository's files.
type treeAt struct {
	commit string
	files  map[string]string
}

func (f treeAt) Commit() string { return f.commit }
func (f treeAt) List(context.Context) ([]string, error) {
	var out []string
	for p := range f.files {
		out = append(out, p)
	}
	sort.Strings(out)
	return out, nil
}
func (f treeAt) Read(_ context.Context, p string) ([]byte, error) { return []byte(f.files[p]), nil }
func (f treeAt) Commits(context.Context, string) ([]services.Commit, error) {
	return nil, nil
}

const project = "version: 1\nenvironments:\n  prod:\n    description: Production\n    vars_file: prod.tfvars\n    state_container: prod\nconfig:\n  terraform:\n    build_context: .\n"

const shelf = "id: infra\ndescription: Plans the estate.\nauthority: platform\nproduct: infra\nserve:\n  paths: [/v1/plans]\nlevels:\n  - name: read\n"

// A service an infra.yaml alone made leaves the hub with the next sweep once
// that file is read as another tool's; a service of the same key that its
// own files make keeps everything else and only stops being a root.
func TestARootFromAnotherToolsInfraFileLeavesWithTheNextSweep(t *testing.T) {
	h := newHub(t)
	e, a, key := described(t, h, nil)
	ctx := context.Background()
	tr := e.repos[key]
	read := func(commit, text string) {
		t.Helper()
		found, _, err := services.Read(ctx, treeAt{commit: commit, files: map[string]string{
			"main.go":                 "package main\nfunc main() {}\n",
			"infra.yaml":              text,
			"config/shelf/infra.yaml": text,
		}}, key, tr.repo.Name, tr.found, services.Bots{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		tr.found = found
	}
	shelfKey := key + "/config/shelf"

	read("a", project)
	e.pushAccount(ctx, a, []string{key})
	if !h.has(catalog.Service, shelfKey) || h.fields(catalog.Service, shelfKey)["infra_root"] != true || h.fields(catalog.Service, key)["infra_root"] != true {
		t.Fatalf("a real project file is a root: %v %v", h.fields(catalog.Service, shelfKey), h.fields(catalog.Service, key))
	}

	read("b", shelf)
	e.pushAccount(ctx, a, []string{key})
	if h.has(catalog.Service, shelfKey) {
		t.Errorf("the service only another tool's file made is still in the catalog: %v", h.fields(catalog.Service, shelfKey))
	}
	got := h.fields(catalog.Service, key)
	if !h.has(catalog.Service, key) || got["language"] != "Go" || got["origin"] != "built" || got["path"] != "" {
		t.Fatalf("the repository's own service lost what its files say: %v", got)
	}
	if _, ok := got["infra_root"]; ok {
		t.Errorf("the repository's service is still a root: %v", got)
	}
	if rel := h.related(catalog.Service, key); rel["repository"] != key {
		t.Errorf("the service lost its repository: %v", rel)
	}
}
