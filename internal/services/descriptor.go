package services

import (
	"bytes"
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// API is one interface a described service offers.
type API struct {
	ID          string `yaml:"id" json:"id"`
	Title       string `yaml:"title" json:"title"`
	Kind        string `yaml:"kind" json:"kind"`
	Description string `yaml:"description" json:"description,omitempty"`
	// Spec is where its definition is read: a path from the repository root, or a full URL.
	Spec string `yaml:"spec" json:"spec,omitempty"`
}

// Domain is one slice of a program's product: a named group of features,
// which may come from several of the program's services (ORC-1030).
type Domain struct {
	ID    string `yaml:"id" json:"id"`
	Title string `yaml:"title" json:"title"`
	// Owner is the team that answers for it, by its key in the catalog;
	// with none, the program's team does.
	Owner string `yaml:"owner" json:"owner,omitempty"`
	// Doc is its documentation: a Vantage workspace/document#anchor, or a URL.
	Doc string `yaml:"doc" json:"doc,omitempty"`
}

// Feature is one thing a described service lets people and agents do: a
// named group of the surfaces they reach it through, in one of its domains.
type Feature struct {
	ID     string `yaml:"id" json:"id"`
	Title  string `yaml:"title" json:"title"`
	Domain string `yaml:"domain" json:"domain"`
	// Area is the domain under the word the file used before domains (ORC-1030).
	Area   string `yaml:"area" json:"-"`
	Status string `yaml:"status" json:"status"`
	// Since is the release it arrived in.
	Since string `yaml:"since" json:"since,omitempty"`
	// Doc is its documentation: a Vantage workspace/document#anchor, or a URL.
	Doc string `yaml:"doc" json:"doc,omitempty"`
	// Surfaces are its doors by kind, each a name the code registers or a pattern.
	Surfaces map[string][]string `yaml:"surfaces" json:"surfaces,omitempty"`
}

// SurfaceList is a feature's surfaces as "kind: value", in the order of
// SurfaceKinds and then as the file lists them.
func (f Feature) SurfaceList() []string {
	out := []string{}
	for _, kind := range SurfaceKinds {
		for _, v := range f.Surfaces[kind] {
			out = append(out, kind+": "+v)
		}
	}
	return out
}

// Descriptor is a repository's orrery.yaml: the service it says it is, the
// program it is part of, the APIs that service offers and calls, its
// domains and features, and its place in one estate's scheme.
type Descriptor struct {
	Service string `yaml:"service" json:"service"`
	// Program is the program the service is part of, by its key: its
	// domains are the program's, so two services of one program that name
	// the same domain name one domain.
	Program     string         `yaml:"program" json:"program,omitempty"`
	Icon        *IconRef       `yaml:"icon" json:"icon,omitempty"`
	Fields      map[string]any `yaml:"fields" json:"fields,omitempty"`
	Relations   map[string]any `yaml:"relations" json:"relations,omitempty"`
	Provides    []API          `yaml:"provides" json:"provides,omitempty"`
	Consumes    []string       `yaml:"consumes" json:"consumes,omitempty"`
	WillConsume []string       `yaml:"will_consume" json:"willConsume,omitempty"`
	Deploys     *Deploys       `yaml:"deploys" json:"deploys,omitempty"`
	Domains     []Domain       `yaml:"domains" json:"domains,omitempty"`
	// Areas are the domains under the word the file used before domains (ORC-1030).
	Areas    []Domain  `yaml:"areas" json:"-"`
	Features []Feature `yaml:"features" json:"features,omitempty"`
}

// Deploys says how the service reaches its environments where the forge's
// own deployments do not say.
type Deploys struct {
	// Pipeline is the pipeline file, from the repository root, whose
	// successful runs on the default branch or a release tag are the
	// service's deployments. For a service whose forge records none.
	Pipeline string `yaml:"pipeline" json:"pipeline,omitempty"`
	// Environment is where those runs deploy, "production" when unset.
	Environment string `yaml:"environment" json:"environment,omitempty"`
	// ArgoCD are the sources of the Argo CD apps that deploy the service: a
	// repository's browser URL, with the folder its manifests sit in.
	ArgoCD []string `yaml:"argocd" json:"argocd,omitempty"`
}

// DefaultEnvironment is where a pipeline's runs deploy when the file does not say.
const DefaultEnvironment = "production"

// PipelineEnvironment is the environment a pipeline's runs deploy to.
func (d *Deploys) PipelineEnvironment() string {
	if d.Environment == "" {
		return DefaultEnvironment
	}
	return d.Environment
}

var (
	fieldName = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	// APIKinds are the kinds of interface the hub's API blueprint takes.
	APIKinds = []string{"rest", "graphql", "grpc", "event", "web", "mcp"}
	// slug is a program's, a domain's, or a feature's id.
	slug = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	// FeatureStatuses are where a feature stands; released when the file
	// does not say. A planned feature is named before it ships, so work can
	// name it (ORC-1030).
	FeatureStatuses = []string{"planned", "preview", "released", "retiring"}
	// SurfaceKinds are the kinds of door a feature lists, in the order they are written.
	SurfaceKinds = []string{"api", "pages", "tools", "commands", "jobs", "events"}
)

// DefaultFeatureStatus is a feature's status when the file does not say.
const DefaultFeatureStatus = "released"

// ParseDescriptor reads an orrery.yaml and refuses one the hub would refuse.
// scope is the key of the repository it was read from, with the folder it
// sits in: the service it names must be that key or under it, so no file
// describes a service of another repository or another folder.
func ParseDescriptor(text []byte, scope string) (*Descriptor, error) {
	var d Descriptor
	dec := yaml.NewDecoder(bytes.NewReader(text))
	dec.KnownFields(true)
	if err := dec.Decode(&d); err != nil {
		return nil, fmt.Errorf("orrery.yaml: %w", err)
	}
	d.Service = strings.ToLower(d.Service)
	if d.Service == "" {
		return nil, errors.New("orrery.yaml: service is required")
	}
	if d.Service != scope && !strings.HasPrefix(d.Service, scope+"/") {
		return nil, fmt.Errorf("orrery.yaml: service %q is not %q or a folder in it", d.Service, scope)
	}
	if d.Icon != nil {
		if !IconName.MatchString(d.Icon.Name) || d.Icon.File == "" {
			return nil, fmt.Errorf("orrery.yaml: icon needs a name matching %s and a file", IconName)
		}
		if IconType(d.Icon.File) == "" {
			return nil, fmt.Errorf("orrery.yaml: icon file %q is not .svg, .png, or .webp", d.Icon.File)
		}
	}
	for k := range d.Fields {
		if !fieldName.MatchString(k) {
			return nil, fmt.Errorf("orrery.yaml: field %q is not a field name", k)
		}
	}
	for k := range d.Relations {
		if !fieldName.MatchString(k) {
			return nil, fmt.Errorf("orrery.yaml: relation %q is not a relation name", k)
		}
	}
	if err := checkDeploys(d.Deploys); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for i, a := range d.Provides {
		if a.ID == "" || a.Title == "" {
			return nil, fmt.Errorf("orrery.yaml: provides[%d] needs an id and a title", i)
		}
		if !slices.Contains(APIKinds, a.Kind) {
			return nil, fmt.Errorf("orrery.yaml: provides[%d] kind %q is not one of %v", i, a.Kind, APIKinds)
		}
		if seen[a.ID] {
			return nil, fmt.Errorf("orrery.yaml: api %q is listed twice", a.ID)
		}
		if _, err := specPath(a.Spec); err != nil {
			return nil, fmt.Errorf("orrery.yaml: provides[%d] spec: %w", i, err)
		}
		seen[a.ID] = true
	}
	if d.Program != "" && !slug.MatchString(d.Program) {
		return nil, fmt.Errorf("orrery.yaml: program %q is no key matching %s", d.Program, slug)
	}
	if len(d.Areas) > 0 {
		if len(d.Domains) > 0 {
			return nil, errors.New("orrery.yaml: lists both domains and areas, the word it replaced; keep domains")
		}
		d.Domains, d.Areas = d.Areas, nil
	}
	for i := range d.Features {
		if ft := &d.Features[i]; ft.Domain == "" {
			ft.Domain, ft.Area = ft.Area, ""
		} else if ft.Area != "" {
			return nil, fmt.Errorf("orrery.yaml: feature %q names both a domain and an area, the word it replaced; keep domain", ft.ID)
		}
	}
	if err := checkFeatures(d.Domains, d.Features); err != nil {
		return nil, err
	}
	return &d, nil
}

// DomainKey is a domain's key: under its program where the file names one,
// so every service of the program shares it, else under its service.
func (d *Descriptor) DomainKey(id string) string {
	if d.Program != "" {
		return d.Program + "/" + id
	}
	return d.Service + "/" + id
}

// checkFeatures refuses domains and features the hub would refuse: an id
// that is no slug or is listed twice, a feature in a domain the file lacks,
// an unknown status or surface kind, and a domain with no feature. A
// feature with no status is released.
func checkFeatures(domains []Domain, features []Feature) error {
	used := map[string]int{}
	for i, a := range domains {
		if !slug.MatchString(a.ID) || a.Title == "" {
			return fmt.Errorf("orrery.yaml: domains[%d] needs an id matching %s and a title", i, slug)
		}
		if _, ok := used[a.ID]; ok {
			return fmt.Errorf("orrery.yaml: domain %q is listed twice", a.ID)
		}
		used[a.ID] = 0
	}
	seen := map[string]bool{}
	for i := range features {
		ft := &features[i]
		if !slug.MatchString(ft.ID) || ft.Title == "" {
			return fmt.Errorf("orrery.yaml: features[%d] needs an id matching %s and a title", i, slug)
		}
		if seen[ft.ID] {
			return fmt.Errorf("orrery.yaml: feature %q is listed twice", ft.ID)
		}
		seen[ft.ID] = true
		if _, ok := used[ft.Domain]; !ok {
			return fmt.Errorf("orrery.yaml: feature %q is in domain %q, which the file does not list", ft.ID, ft.Domain)
		}
		used[ft.Domain]++
		if ft.Status == "" {
			ft.Status = DefaultFeatureStatus
		}
		if !slices.Contains(FeatureStatuses, ft.Status) {
			return fmt.Errorf("orrery.yaml: feature %q status %q is not one of %v", ft.ID, ft.Status, FeatureStatuses)
		}
		for kind, values := range ft.Surfaces {
			if !slices.Contains(SurfaceKinds, kind) {
				return fmt.Errorf("orrery.yaml: feature %q surface kind %q is not one of %v", ft.ID, kind, SurfaceKinds)
			}
			if slices.Contains(values, "") {
				return fmt.Errorf("orrery.yaml: feature %q lists an empty %s surface", ft.ID, kind)
			}
		}
	}
	for _, a := range domains {
		if used[a.ID] == 0 {
			return fmt.Errorf("orrery.yaml: domain %q has no feature", a.ID)
		}
	}
	return nil
}

// checkDeploys refuses a deploys block that names no file in the repository
// or a source that is no web address. A pipeline path is kept in its clean form.
func checkDeploys(d *Deploys) error {
	if d == nil {
		return nil
	}
	if d.Pipeline == "" && len(d.ArgoCD) == 0 {
		return errors.New("orrery.yaml: deploys needs a pipeline or argocd sources")
	}
	if d.Pipeline != "" {
		file, err := specPath(d.Pipeline)
		if err != nil || file == "" {
			return fmt.Errorf("orrery.yaml: deploys.pipeline %q is not a file in the repository", d.Pipeline)
		}
		d.Pipeline = file
	} else if d.Environment != "" {
		return errors.New("orrery.yaml: deploys.environment is the pipeline's; name the pipeline")
	}
	for i, src := range d.ArgoCD {
		if !strings.HasPrefix(src, "https://") && !strings.HasPrefix(src, "http://") {
			return fmt.Errorf("orrery.yaml: deploys.argocd[%d] %q is not a repository's web address", i, src)
		}
	}
	return nil
}

// specPath is a spec's file in the repository, "" for a full URL or none.
func specPath(spec string) (string, error) {
	if spec == "" || strings.HasPrefix(spec, "https://") || strings.HasPrefix(spec, "http://") {
		return "", nil
	}
	if strings.HasPrefix(spec, "/") || strings.Contains(spec, "://") {
		return "", fmt.Errorf("%q is neither a path in the repository nor a full URL", spec)
	}
	file := path.Clean(spec)
	if file == ".." || strings.HasPrefix(file, "../") {
		return "", fmt.Errorf("%q leaves the repository", spec)
	}
	return file, nil
}

// SpecURL is where an API's definition is read: a full URL as it is, or a
// path's link on the default branch of the repository at repoURL, in the
// forge's own form.
func SpecURL(spec, repoURL, forge string) any {
	file, err := specPath(spec)
	if err != nil || spec == "" {
		return nil
	}
	if file == "" {
		return spec
	}
	base := strings.TrimSuffix(repoURL, "/")
	switch forge {
	case "gitlab":
		return base + "/-/blob/HEAD/" + file
	case "azuredevops":
		return base + "?path=/" + file
	default:
		return base + "/blob/HEAD/" + file
	}
}
