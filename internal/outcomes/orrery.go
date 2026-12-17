package outcomes

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/orchard-suite/muster/internal/provider"
	"github.com/orchard-suite/muster/internal/state"
)

// The hub's entities as /v1/entities answers them, the parts read here.

type related struct {
	Key string `json:"key"`
}

// HubDeployment is an sw_deployment another source wrote, such as an Argo CD sync.
type HubDeployment struct {
	Key    string `json:"key"`
	Fields struct {
		Status     string `json:"status"`
		Revision   string `json:"revision"`
		DeployedAt string `json:"deployed_at"`
	} `json:"fields"`
	Relations struct {
		App []related `json:"app"`
	} `json:"relations"`
}

// HubReport is an sw_deployment that names the forge job it records by its
// address: one a CI job reports itself, or Muster's own.
type HubReport struct {
	Key    string `json:"key"`
	Owner  string `json:"owner"`
	Fields struct {
		URL        string `json:"url"`
		DeployedAt string `json:"deployed_at"`
		Status     string `json:"status"`
		Revision   string `json:"revision"`
	} `json:"fields"`
	Relations struct {
		Service     []related `json:"service"`
		Environment []related `json:"environment"`
	} `json:"relations"`
}

// Handover is what the hub says of the forge jobs another source reports.
type Handover struct {
	// Elsewhere is, by the forge job's address, the entity another source keeps for it.
	Elsewhere map[string]string
	// Copies are Muster's own entities for those jobs, to be deleted.
	Copies []string
	// Unseen are the deployments other sources report that no forge job
	// Muster read covers: Muster judges them from what the hub says.
	Unseen []HubReport
}

// HandOver reads the reports for the jobs another source keeps. Muster is
// whoever owns one of its own keys (`own`), so it needs no name of its own; a
// job reported by Muster alone is Muster's. Until the hub holds one of its
// keys, nothing is handed over. A report of another source whose job no forge
// deployment Muster read covers (`covered`, by address) is Unseen.
func HandOver(reports []HubReport, own func(key string) bool, covered func(url string) bool) Handover {
	self := map[string]bool{}
	for _, r := range reports {
		if own(r.Key) {
			self[r.Owner] = true
		}
	}
	out := Handover{Elsewhere: map[string]string{}}
	for _, r := range reports {
		if !own(r.Key) && !self[r.Owner] && (r.Fields.URL == "" || !covered(r.Fields.URL)) {
			out.Unseen = append(out.Unseen, r)
		}
	}
	if len(self) == 0 {
		return out
	}
	byURL := map[string][]HubReport{}
	for _, r := range reports {
		if r.Fields.URL != "" {
			byURL[r.Fields.URL] = append(byURL[r.Fields.URL], r)
		}
	}
	for url, list := range byURL {
		other := ""
		for _, r := range list {
			if !self[r.Owner] && (other == "" || r.Key < other) {
				other = r.Key
			}
		}
		if other == "" {
			continue
		}
		out.Elsewhere[url] = other
		for _, r := range list {
			if self[r.Owner] {
				out.Copies = append(out.Copies, r.Key)
			}
		}
	}
	sort.Strings(out.Copies)
	return out
}

// MapReports makes a record of each deployment another source reports that
// no forge job of Muster's covers: on the service the report names, in the
// repository and folder the hub names for that service, so it joins that
// service's stream of deployments.
func MapReports(list []HubReport, services []HubService) ([]Record, Skipped) {
	home := map[string]HubService{}
	for _, s := range services {
		home[strings.ToLower(s.Key)] = s
	}
	skipped := Skipped{}
	var out []Record
	for _, d := range list {
		at, err := time.Parse(time.RFC3339, d.Fields.DeployedAt)
		if (d.Fields.Status != provider.DeploySucceeded && d.Fields.Status != provider.DeployFailed) || err != nil {
			skipped["unfinished"]++
			continue
		}
		if len(d.Relations.Service) == 0 {
			skipped["unplaced"]++
			continue
		}
		r := Record{Key: d.Key, Source: "reported", Service: d.Relations.Service[0].Key, Status: d.Fields.Status, Revision: d.Fields.Revision, FinishedAt: at}
		if len(d.Relations.Environment) > 0 {
			r.Environment = d.Relations.Environment[0].Key
		}
		if s, ok := home[strings.ToLower(r.Service)]; ok && len(s.Relations.Repository) > 0 {
			r.RepoKey, r.Folder = s.Relations.Repository[0].Key, s.Fields.Path
		}
		out = append(out, r)
	}
	return out, skipped
}

// HubApp is an Argo CD application: where its manifests are read, and what
// it deploys.
type HubApp struct {
	Key    string `json:"key"`
	Fields struct {
		RepoURL string `json:"repo_url"`
		Path    string `json:"path"`
	} `json:"fields"`
	Relations struct {
		Workload    []related `json:"workload"`
		Environment []related `json:"environment"`
		// Service is the service a catalog file says the app deploys.
		Service []related `json:"service"`
	} `json:"relations"`
}

// HubWorkload is a catalog workload; its repo URL names the repository and folder it is built from.
type HubWorkload struct {
	Key    string `json:"key"`
	Fields struct {
		Repo string `json:"repo"`
	} `json:"fields"`
}

// HubIncident is an it_incident Dispatch wrote.
type HubIncident struct {
	Key    string `json:"key"`
	Fields struct {
		Severity    string `json:"severity"`
		OpenedAt    string `json:"opened_at"`
		StartedAt   string `json:"started_at"`
		MitigatedAt string `json:"mitigated_at"`
		ResolvedAt  string `json:"resolved_at"`
	} `json:"fields"`
	Relations struct {
		Workload []related `json:"workload"`
		Service  []related `json:"service"`
	} `json:"relations"`
}

// Opened is when the incident opened: its opened_at, else the started_at of
// a source that keeps alert episodes.
func (i HubIncident) Opened() string {
	if i.Fields.OpenedAt != "" {
		return i.Fields.OpenedAt
	}
	return i.Fields.StartedAt
}

// HubService is an sw_service on the hub, whoever wrote it: the repository
// it is homed in and its folder there, when the hub knows them.
type HubService struct {
	Key    string `json:"key"`
	Fields struct {
		Path string `json:"path"`
	} `json:"fields"`
	Relations struct {
		Repository []related `json:"repository"`
	} `json:"relations"`
}

// Skipped counts why syncs or incidents were left out.
type Skipped map[string]int

// MapIncidents ties each incident to the service it names, else to the
// repository and folder of its workload.
func MapIncidents(list []HubIncident, workloads []HubWorkload, gitlabHost string) ([]Incident, Skipped) {
	workloadBy := map[string]HubWorkload{}
	for _, w := range workloads {
		workloadBy[w.Key] = w
	}
	parse := func(s string) *time.Time {
		t, err := time.Parse(time.RFC3339, s)
		if err != nil {
			return nil
		}
		return &t
	}
	skipped := Skipped{}
	var out []Incident
	for _, i := range list {
		opened := parse(i.Opened())
		if opened == nil {
			skipped["unopened"]++
			continue
		}
		if len(i.Relations.Service) > 0 {
			out = append(out, Incident{Service: i.Relations.Service[0].Key, Severity: i.Fields.Severity, OpenedAt: *opened, MitigatedAt: parse(i.Fields.MitigatedAt), ResolvedAt: parse(i.Fields.ResolvedAt)})
			continue
		}
		if len(i.Relations.Workload) == 0 {
			skipped["no_workload"]++
			continue
		}
		w, ok := workloadBy[i.Relations.Workload[0].Key]
		if !ok {
			skipped["no_workload"]++
			continue
		}
		ref, ok := ParseRepoURL(w.Fields.Repo, gitlabHost)
		if !ok {
			skipped["no_repo_url"]++
			continue
		}
		out = append(out, Incident{RepoKey: ref.Key(), Folder: ref.Path, Severity: i.Fields.Severity, OpenedAt: *opened, MitigatedAt: parse(i.Fields.MitigatedAt), ResolvedAt: parse(i.Fields.ResolvedAt)})
	}
	return out, skipped
}

// Reader reads the hub with an access token: a source token may not read.
// Every page goes through `provider.Get`: the hub tags each list answer, so a
// page asked again with its tag is answered 304 with nothing when nothing the
// list reads has moved, and the page kept from the last answer is used.
type Reader struct {
	URL   string
	Fetch *provider.Fetcher
}

// NewReader reads the hub at url with token, keeping each page's tag and
// what it held in store. With no store, nothing is kept and every page is
// asked in full.
func NewReader(url, token string, store *state.Store, client *http.Client, log *slog.Logger) Reader {
	auth := func(context.Context) (map[string]string, error) {
		return map[string]string{"Authorization": "Bearer " + token}, nil
	}
	return Reader{URL: strings.TrimRight(url, "/"), Fetch: &provider.Fetcher{Store: store, HTTP: client, Scope: "orrery-read", Auth: auth, Log: log}}
}

// page is how many entities one list call asks for.
const page = 2000

// Ask is one list read: the blueprint, which of its entities, and only the
// fields and relations a mapping here reads. The hub answers each entity in
// its usual shape, cut to those.
type Ask struct {
	Blueprint string
	Filter    any
	Fields    []string
	Relations []string
}

// listed is one page of a list answer, decoded into T.
type listed[T any] struct {
	Entities []T `json:"entities"`
	Total    int `json:"total"`
}

// Entities reads every entity an ask matches, decoded into T.
func Entities[T any](ctx context.Context, r Reader, ask Ask) ([]T, error) {
	var out []T
	for offset := 0; ; offset += page {
		q := url.Values{
			"blueprint": {ask.Blueprint},
			"limit":     {fmt.Sprint(page)},
			"offset":    {fmt.Sprint(offset)},
			"fields":    {strings.Join(ask.Fields, ",")},
			"relations": {strings.Join(ask.Relations, ",")},
		}
		if ask.Filter != nil {
			b, err := json.Marshal(ask.Filter)
			if err != nil {
				return nil, err
			}
			q.Set("filter", string(b))
		}
		address := r.URL + "/v1/entities?" + q.Encode()
		var res listed[T]
		var err error
		if r.Fetch.Store == nil {
			res, err = provider.Once(ctx, r.Fetch, address, provider.JSON[listed[T]])
		} else {
			res, err = provider.Get(ctx, r.Fetch, address, provider.JSON[listed[T]])
		}
		if err != nil {
			return nil, err
		}
		out = append(out, res.Entities...)
		if len(out) >= res.Total || len(res.Entities) == 0 {
			return out, nil
		}
	}
}

// since is a filter on a datetime field from a moment on. The hub is asked
// from the start of that day, so the question, and the tag it is answered
// with, stay the same all day; the caller trims to the moment itself.
func since(field string, from time.Time) map[string]any {
	return map[string]any{"field": field, "op": "gte", "value": from.UTC().Truncate(24 * time.Hour).Format(time.RFC3339)}
}

// after keeps what a datetime field says is at or after a moment; a value that
// is not a time is kept for the mapping to judge.
func after[T any](list []T, at func(T) string, from time.Time) []T {
	out := list[:0]
	for _, x := range list {
		t, err := time.Parse(time.RFC3339, at(x))
		if err == nil && t.Before(from) {
			continue
		}
		out = append(out, x)
	}
	return out
}

// Reported reads the deployments since `from` that are no Argo CD sync,
// whoever wrote them. A forge job another source reports is that source's:
// Muster adds its outcome to it and keeps no entity of its own (`HandOver`).
// One no forge job of Muster's covers is judged from the hub (`MapReports`).
func (r Reader) Reported(ctx context.Context, from time.Time) ([]HubReport, error) {
	filter := map[string]any{"and": []any{since("deployed_at", from), map[string]any{"not": map[string]any{"relation": "app"}}}}
	list, err := Entities[HubReport](ctx, r, Ask{Blueprint: "sw_deployment", Filter: filter, Fields: []string{"url", "deployed_at", "status", "revision"}, Relations: []string{"service", "environment"}})
	if err != nil {
		return nil, fmt.Errorf("reported deployments: %w", err)
	}
	return after(list, func(d HubReport) string { return d.Fields.DeployedAt }, from), nil
}

// Read is one pass over what the hub holds: the workloads that place a sync
// or an incident in a repository, the Argo CD apps, the syncs of an app
// since `from`, and the incidents since on a service or a workload. An app
// places its syncs by its source as well as by its workload, so its syncs
// are read on a hub with no workloads.
func (r Reader) Read(ctx context.Context, from time.Time) ([]HubDeployment, []HubApp, []HubWorkload, []HubIncident, error) {
	workloads, err := Entities[HubWorkload](ctx, r, Ask{Blueprint: "sw_workload", Fields: []string{"repo"}, Relations: []string{}})
	if err != nil {
		return nil, nil, nil, nil, fmt.Errorf("workloads: %w", err)
	}
	apps, err := Entities[HubApp](ctx, r, Ask{Blueprint: "argocd_app", Fields: []string{"repo_url", "path"}, Relations: []string{"workload", "environment", "service"}})
	if err != nil {
		return nil, nil, nil, nil, fmt.Errorf("argo cd apps: %w", err)
	}
	var syncs []HubDeployment
	if len(apps) > 0 {
		syncs, err = Entities[HubDeployment](ctx, r, Ask{Blueprint: "sw_deployment", Filter: map[string]any{"and": []any{since("deployed_at", from), map[string]any{"relation": "app"}}}, Fields: []string{"status", "revision", "deployed_at"}, Relations: []string{"app"}})
		if err != nil {
			return nil, nil, nil, nil, fmt.Errorf("deployments: %w", err)
		}
		syncs = after(syncs, func(d HubDeployment) string { return d.Fields.DeployedAt }, from)
	}
	placed := map[string]any{"or": []any{map[string]any{"relation": "service"}, map[string]any{"relation": "workload"}}}
	opened := map[string]any{"or": []any{since("opened_at", from), since("started_at", from)}}
	incidents, err := Entities[HubIncident](ctx, r, Ask{Blueprint: "it_incident", Filter: map[string]any{"and": []any{opened, placed}}, Fields: []string{"severity", "opened_at", "started_at", "mitigated_at", "resolved_at"}, Relations: []string{"service", "workload"}})
	if err != nil {
		return nil, nil, nil, nil, fmt.Errorf("incidents: %w", err)
	}
	incidents = after(incidents, HubIncident.Opened, from)
	return syncs, apps, workloads, incidents, nil
}

// Services reads every service the hub holds, whoever wrote it, with the
// repository and folder it names. An app the hub links to a service, or a
// deployment another source reports, may sit on one no watched repository
// holds.
func (r Reader) Services(ctx context.Context) ([]HubService, error) {
	list, err := Entities[HubService](ctx, r, Ask{Blueprint: "sw_service", Fields: []string{"path"}, Relations: []string{"repository"}})
	if err != nil {
		return nil, fmt.Errorf("services: %w", err)
	}
	return list, nil
}

// HubRecord is any entity read for its key and a few fields.
type HubRecord struct {
	Key    string         `json:"key"`
	Fields map[string]any `json:"fields"`
}

// Records reads every entity of a blueprint with the fields named.
func (r Reader) Records(ctx context.Context, blueprint string, fields ...string) ([]HubRecord, error) {
	return Entities[HubRecord](ctx, r, Ask{Blueprint: blueprint, Fields: fields})
}

// Decides answers the names on a blueprint the hub decides access from. Only
// the source that owns an entity writes one of them (`all` when every name
// is), so an entity another source owns is enriched without them.
func (r Reader) Decides(ctx context.Context, blueprint string) (all bool, names []string, err error) {
	type definition struct {
		Decides struct {
			All   bool     `json:"all"`
			Names []string `json:"names"`
		} `json:"decides"`
	}
	address := r.URL + "/v1/blueprints/" + url.PathEscape(blueprint)
	var def definition
	if r.Fetch.Store == nil {
		def, err = provider.Once(ctx, r.Fetch, address, provider.JSON[definition])
	} else {
		def, err = provider.Get(ctx, r.Fetch, address, provider.JSON[definition])
	}
	if err != nil {
		return false, nil, err
	}
	return def.Decides.All, def.Decides.Names, nil
}

// Restricted says whether the hub gives a blueprint an access rule, so only
// the people the rule lets in read its entities. An access token sees the
// rule; a blueprint the hub does not have is not restricted.
func (r Reader) Restricted(ctx context.Context, blueprint string) (bool, error) {
	type definition struct {
		Access json.RawMessage `json:"access"`
	}
	address := r.URL + "/v1/blueprints/" + url.PathEscape(blueprint)
	var def definition
	var err error
	if r.Fetch.Store == nil {
		def, err = provider.Once(ctx, r.Fetch, address, provider.JSON[definition])
	} else {
		def, err = provider.Get(ctx, r.Fetch, address, provider.JSON[definition])
	}
	if err != nil {
		return false, err
	}
	a := strings.TrimSpace(string(def.Access))
	return a != "" && a != "null", nil
}
