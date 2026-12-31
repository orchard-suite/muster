package sync

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	gosync "sync"
	"testing"
	"time"

	"github.com/orchard-suite/muster/internal/catalog"
	"github.com/orchard-suite/muster/internal/provider"
	"github.com/orchard-suite/muster/internal/provider/providertest"
	"github.com/orchard-suite/muster/internal/services"
	"github.com/orchard-suite/muster/internal/telemetry"
	"github.com/orchard-suite/orrery/v2/sdk"
)

// hub is a fake Orrery with its write rules: a run's write replaces every
// field its source wrote before, a patch merges, a field the hub does not
// define refuses the whole entity, and a committed snapshot marks missing
// each entity of its scope that the run did not write.
type hub struct {
	*httptest.Server
	mu        gosync.Mutex
	entities  map[string]map[string]any
	relations map[string]map[string]any
	scopes    map[string]string
	missing   map[string]bool
	runs      map[string]*fakeRun
	lacks     map[string]bool
}

// fakeRun is one open run on the fake hub and the entities it wrote.
type fakeRun struct {
	mode, scope string
	seen        map[string]bool
}

func newHub(t *testing.T, lacks ...string) *hub {
	t.Helper()
	h := &hub{entities: map[string]map[string]any{}, relations: map[string]map[string]any{}, scopes: map[string]string{},
		missing: map[string]bool{}, runs: map[string]*fakeRun{}, lacks: map[string]bool{}}
	for _, f := range lacks {
		h.lacks[f] = true
	}
	h.Server = httptest.NewServer(http.HandlerFunc(h.serve))
	t.Cleanup(h.Close)
	return h
}

func (h *hub) serve(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	defer h.mu.Unlock()
	body, _ := io.ReadAll(r.Body)
	w.Header().Set("Content-Type", "application/json")
	path := r.URL.Path
	switch {
	case r.Method == http.MethodPut && path == "/v1/ingest/blueprints":
		_, _ = w.Write([]byte(`{"created":[],"extended":[],"kept":[],"rejected":[]}`))
	case r.Method == http.MethodPut && strings.HasPrefix(path, "/v1/icons/"):
		_, _ = w.Write([]byte(`{}`))
	case r.Method == http.MethodPost && path == "/v1/ingest/runs":
		var in struct{ Mode, Scope string }
		_ = json.Unmarshal(body, &in)
		id := fmt.Sprintf("run-%d", len(h.runs)+1)
		h.runs[id] = &fakeRun{mode: in.Mode, scope: in.Scope, seen: map[string]bool{}}
		_ = json.NewEncoder(w).Encode(map[string]any{"id": id, "sightings": false})
	case r.Method == http.MethodPut && strings.HasSuffix(path, "/entities"):
		run := h.runs[strings.Split(path, "/")[4]]
		var in struct{ Entities []sdk.Entity }
		_ = json.Unmarshal(body, &in)
		rejected := []sdk.WriteError{}
		for _, e := range in.Entities {
			if f := h.refused(e.Fields); f != "" {
				rejected = append(rejected, sdk.WriteError{Blueprint: e.Blueprint, Key: e.Key, Field: f, Reason: "not a field"})
				continue
			}
			h.entities[e.ID()], h.relations[e.ID()] = clone(e.Fields), clone(e.Relations)
			h.scopes[e.ID()], run.seen[e.ID()] = run.scope, true
			delete(h.missing, e.ID())
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"accepted": len(in.Entities) - len(rejected), "rejected": rejected})
	case r.Method == http.MethodPost && strings.HasSuffix(path, "/commit"):
		if run := h.runs[strings.Split(path, "/")[4]]; run.mode == string(sdk.Snapshot) {
			for id, scope := range h.scopes {
				if scope == run.scope && !run.seen[id] {
					h.missing[id] = true
				}
			}
		}
		_, _ = w.Write([]byte(`{"id":"run","state":"committed","counts":{}}`))
	case r.Method == http.MethodPost && strings.HasSuffix(path, "/fail"):
		_, _ = w.Write([]byte(`{}`))
	case r.Method == http.MethodPatch && strings.HasPrefix(path, "/v1/ingest/entities/"):
		var e sdk.Entity
		_ = json.Unmarshal(body, &e)
		parts := strings.SplitN(strings.TrimPrefix(r.URL.EscapedPath(), "/v1/ingest/entities/"), "/", 2)
		bp, _ := url.PathUnescape(parts[0])
		key, _ := url.PathUnescape(parts[1])
		if f := h.refused(e.Fields); f != "" {
			w.WriteHeader(http.StatusUnprocessableEntity)
			_ = json.NewEncoder(w).Encode(map[string]any{"message": "refused", "errors": []sdk.WriteError{{Blueprint: bp, Key: key, Field: f, Reason: "not a field"}}})
			return
		}
		id := bp + ":" + key
		if h.entities[id] == nil {
			h.entities[id] = map[string]any{}
		}
		for k, v := range e.Fields {
			h.entities[id][k] = v
		}
		_, _ = w.Write([]byte(`{}`))
	default:
		http.Error(w, `{"message":"not found"}`, http.StatusNotFound)
	}
}

func (h *hub) refused(fields map[string]any) string {
	for k := range fields {
		if h.lacks[k] {
			return k
		}
	}
	return ""
}

func (h *hub) fields(blueprint, key string) map[string]any {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.entities[blueprint+":"+key]
}

// has says whether the hub holds an entity that has not gone missing.
func (h *hub) has(blueprint, key string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	id := blueprint + ":" + key
	return h.entities[id] != nil && !h.missing[id]
}

func (h *hub) related(blueprint, key string) map[string]any {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.relations[blueprint+":"+key]
}

func clone(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// described is an engine over one tracked repository whose orrery.yaml
// declares fields for the service at its root, writing to h. key is the
// repository's, and the service's.
func described(t *testing.T, h *hub, fields map[string]any) (*Engine, provider.Account, string) {
	t.Helper()
	ctx := context.Background()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	tel, err := telemetry.Setup(ctx, "", "", "test", log)
	if err != nil {
		t.Fatal(err)
	}
	e := New(Options{Store: providertest.Store(t), Push: sdk.New(h.URL, "token", sdk.WithLogger(log)), Tel: tel, Log: log})
	a := provider.Account{ID: "1", Provider: provider.GitLab, Login: "example"}
	repo := &provider.Repo{ID: "7", Provider: provider.GitLab, AccountLogin: "example", Name: "service", FullName: "example/group/service",
		URL: "https://forge.example.com/example/group/service", DefaultBranch: "main"}
	key := catalog.RepoKey(repo.Provider, repo.FullName)
	found := &services.Found{
		Services:     []services.Service{{ID: "", Name: "service", Type: "app", Language: "Go"}},
		Descriptions: []services.Description{{Descriptor: services.Descriptor{Service: key, Fields: fields}, File: "orrery.yaml"}},
	}
	e.repos[key] = &tracked{account: a, ref: provider.RepoRef{ID: repo.ID, FullName: repo.FullName}, repo: repo, found: found, ok: true}
	return e, a, key
}

func TestASweepAfterAPushKeepsTheDeclaredFields(t *testing.T) {
	h := newHub(t)
	declared := map[string]any{"description": "Takes orders", "lifecycle": "production", "tier": "2", "deploy_component": "service-api"}
	e, a, key := described(t, h, declared)
	ctx := context.Background()

	e.pushRepo(ctx, key)
	e.pushAccount(ctx, a, []string{key})

	got := h.fields(catalog.Service, key)
	for k, v := range declared {
		if got[k] != v {
			t.Errorf("after the sweep, %s = %v, want %v (service holds %v)", k, got[k], v, got)
		}
	}
	if got["origin"] != "built" {
		t.Errorf("the service lost what muster reads itself: %v", got)
	}

	e.pushAccount(ctx, a, []string{key})
	if got := h.fields(catalog.Service, key); got["tier"] != "2" {
		t.Errorf("a second sweep blanked the declared fields: %v", got)
	}
}

func TestAPlaceTheHubRefusesLeavesTheServiceStanding(t *testing.T) {
	h := newHub(t, "tier")
	e, a, key := described(t, h, map[string]any{"lifecycle": "production", "tier": "2"})
	ctx := context.Background()

	e.pushAccount(ctx, a, []string{key})

	got := h.fields(catalog.Service, key)
	if got == nil || got["origin"] != "built" {
		t.Fatalf("a place the hub refuses took its service with it: %v", got)
	}
	if _, ok := got["tier"]; ok {
		t.Errorf("the hub lacks tier, yet the service holds it: %v", got)
	}
}

func TestDomainsAndFeaturesArePushedUnderTheirProgramAndLeaveWithTheFile(t *testing.T) {
	h := newHub(t)
	e, a, key := described(t, h, nil)
	ctx := context.Background()
	d := &e.repos[key].found.Descriptions[0]
	d.Program = "shop"
	d.Domains = []services.Domain{{ID: "orders", Title: "Orders", Doc: "shop/service#orders"}}
	d.Features = []services.Feature{
		{ID: "place-order", Title: "Place an order", Domain: "orders", Status: "released", Since: "1.4.0",
			Surfaces: map[string][]string{"api": {"POST /v1/orders"}, "pages": {"Checkout"}}},
		{ID: "cancel-order", Title: "Cancel an order", Domain: "orders", Status: "preview"},
	}

	e.pushAccount(ctx, a, []string{key})

	area := "shop/orders"
	if !h.has(catalog.Domain, area) || h.related(catalog.Domain, area)["program"] != "shop" {
		t.Fatalf("the domain is not under its program: %v", h.related(catalog.Domain, area))
	}
	if got := h.fields(catalog.Domain, area)["doc"]; got != "shop/service#orders" {
		t.Errorf("domain doc = %v", got)
	}
	if got := h.related(catalog.Service, key)["program"]; got != "shop" {
		t.Errorf("the service is not in its program: %v", got)
	}
	place := key + "/place-order"
	if rel := h.related(catalog.Feature, place); rel["domain"] != area || rel["service"] != key {
		t.Errorf("the feature is not in its domain and service: %v", rel)
	}
	got := h.fields(catalog.Feature, place)
	if got["status"] != "released" || got["since"] != "1.4.0" {
		t.Errorf("feature fields = %v", got)
	}
	if s, _ := json.Marshal(got["surfaces"]); string(s) != `["api: POST /v1/orders","pages: Checkout"]` {
		t.Errorf("surfaces = %s", s)
	}

	d.Features = d.Features[:1]
	e.pushAccount(ctx, a, []string{key})

	if h.has(catalog.Feature, key+"/cancel-order") {
		t.Error("a feature taken out of the file is still in the catalog")
	}
	if !h.has(catalog.Feature, place) || !h.has(catalog.Domain, area) {
		t.Error("a feature still in the file went missing")
	}
}

// grouped is a forge that keeps its repositories in projects.
type grouped struct{ provider.Provider }

func (grouped) Kind() provider.Kind { return provider.AzureDevOps }
func (grouped) Projects(context.Context, provider.Account) ([]provider.Project, error) {
	return []provider.Project{{FullName: "example/Web Shop", Name: "Web Shop"}, {FullName: "example/Empty", Name: "Empty"}}, nil
}

// A hub that will not take projects still gets the repositories: a link it
// does not know would refuse each repository whole.
func TestRepositoriesStandWithAndWithoutTheirProject(t *testing.T) {
	for _, refuses := range []bool{false, true} {
		h := newHub(t)
		e, _, _ := described(t, h, nil)
		a := provider.Account{ID: "2", Provider: provider.AzureDevOps, Login: "example"}
		repo := &provider.Repo{ID: "9", Provider: provider.AzureDevOps, AccountLogin: "example", Name: "site", FullName: "example/Web Shop/site", Project: "example/Web Shop",
			Pipelines: []provider.Pipeline{{ID: "7", Name: "CI"}}}
		key := catalog.RepoKey(repo.Provider, repo.FullName)
		e.o.Providers = []provider.Provider{grouped{}}
		e.repos[key] = &tracked{account: a, repo: repo, found: &services.Found{}, ok: true}
		if refuses {
			e.offer.done, e.offer.refusedAt = true, time.Now()
			e.offer.refused = map[string]bool{catalog.Project: true, extraRepoProject: true, extraPipelineProject: true}
		}
		e.pushAccount(context.Background(), a, []string{key})
		project := "azuredevops/example/web shop"
		want := any(project)
		if refuses {
			want = nil
		}
		if !h.has(catalog.Repository, key) || h.related(catalog.Repository, key)[catalog.InProject] != want || h.related(catalog.Pipeline, key+"/7")[catalog.InProject] != want {
			t.Errorf("refuses %v: repository %v, pipeline %v", refuses, h.related(catalog.Repository, key), h.related(catalog.Pipeline, key+"/7"))
		}
		if h.has(catalog.Project, project) == refuses || h.has(catalog.Project, "azuredevops/example/empty") == refuses {
			t.Errorf("refuses %v: the projects written are wrong", refuses)
		}
	}
}

// A part of the offer the hub refused is offered again once reoffer passes,
// so a grant the estate adds later takes hold without a restart.
func TestOfferTriesARefusedPartAgain(t *testing.T) {
	var offers int
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		offers++
		if offers == 1 {
			_, _ = w.Write([]byte(`{"created":[],"extended":[],"kept":[],"rejected":[{"blueprint":"sw_domain","reason":"source \"muster\" may not write blueprint \"sw_domain\""}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"created":["sw_domain"],"extended":[],"kept":[],"rejected":[]}`))
	}))
	defer h.Close()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	o := newOffer(sdk.New(h.URL, "token", sdk.WithLogger(log)), log, CheckoutOptions{})
	o.extras = map[string]sdk.Blueprint{}
	clock := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	o.now = func() time.Time { return clock }
	allowed, _ := o.ready(context.Background())
	if allowed(catalog.Domain) {
		t.Fatal("a refused blueprint was allowed")
	}
	clock = clock.Add(reoffer - time.Second)
	if allowed, _ = o.ready(context.Background()); allowed(catalog.Domain) || offers != 1 {
		t.Fatalf("offered again before reoffer: %d offers", offers)
	}
	clock = clock.Add(time.Second)
	if allowed, _ = o.ready(context.Background()); !allowed(catalog.Domain) || offers != 2 {
		t.Fatalf("the refused part was not offered again: %d offers", offers)
	}
}

func TestARepositoryNeverReplacesAnothersIcon(t *testing.T) {
	h := newHub(t)
	e, _, key := described(t, h, nil)
	mine := e.repos[key].repo
	other := &provider.Repo{Provider: provider.GitLab, FullName: "example/group/other"}
	otherKey := catalog.RepoKey(other.Provider, other.FullName)
	e.repos[otherKey] = &tracked{repo: other}
	wears := func(r *provider.Repo, picture string) bool {
		icon, err := services.CheckIcon(services.IconRef{Name: "shop", File: "logo.svg"}, []byte(picture))
		if err != nil {
			t.Fatal(err)
		}
		return e.logos(context.Background(), r, &services.Found{Descriptions: []services.Description{{Logo: icon}}})["shop"] != ""
	}
	if !wears(mine, "<svg/>") {
		t.Fatal("the first repository to name an icon puts it")
	}
	if wears(other, "<svg id='x'/>") {
		t.Error("another repository replaced the icon")
	}
	if !wears(other, "<svg/>") {
		t.Error("another repository may wear the same picture")
	}
	if !wears(mine, "<svg id='new'/>") {
		t.Error("its own repository could not change it")
	}
	delete(e.repos, key)
	if !wears(other, "<svg id='x'/>") {
		t.Error("the name of a repository that is gone stayed taken")
	}
}
