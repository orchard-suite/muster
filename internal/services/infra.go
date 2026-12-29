package services

import (
	"context"
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// Root is one infra.yaml: a Terraform root infra applies, and the service it is.
type Root struct {
	// File is the infra.yaml, from the repository root.
	File string `json:"file"`
	// Service is the key of the service the root is.
	Service string `json:"service"`
}

// vendoredInfra are folders that hold copies of other projects' files:
// infra's own working folder and Terraform's.
var vendoredInfra = map[string]bool{".infra": true, ".terraform": true}

// infraFiles are every infra.yaml in the tree outside vendored copies, in order.
func infraFiles(paths []string) []string {
	var out []string
	for _, p := range paths {
		if baseOf(p) != InfraFile {
			continue
		}
		parts := strings.Split(p, "/")
		if slices.ContainsFunc(parts[:len(parts)-1], func(f string) bool { return vendoredInfra[strings.ToLower(f)] }) {
			continue
		}
		out = append(out, p)
	}
	slices.Sort(out)
	return out
}

// roots reads every infra.yaml. Only an infra project is a root
// (InfraProject); another tool's file of the same name is named in
// NotProjects. A file that cannot be read for it keeps the root the previous
// read found there, and is no root until it can be read when none was. A
// project names its service in config.orrery.service, resolved as infra
// resolves it; one that names none or names a service of another repository
// is the service in its own folder, and the last is a problem.
func (f *Found) roots(ctx context.Context, files Files, paths []string, repoKey string, previous []Root) error {
	f.Roots, f.NotProjects = nil, nil
	for _, file := range infraFiles(paths) {
		text, err := files.Read(ctx, file)
		if err != nil {
			return err
		}
		project, why := false, error(nil)
		if text == nil {
			why = errors.New("it cannot be read")
		} else {
			project, why = InfraProject(text)
		}
		switch {
		case why != nil:
			f.unreadRoot(file, why, previous)
			continue
		case !project:
			f.NotProjects = append(f.NotProjects, file)
			continue
		}
		key := repoKey
		if dir := path.Dir(file); dir != "." {
			key += "/" + strings.ToLower(dir)
		}
		named, err := InfraService(text)
		switch {
		case err != nil:
			f.Problems = append(f.Problems, file+": "+err.Error()+"; it is the service in its own folder")
		case named == "":
		case named != repoKey && !strings.HasPrefix(named, repoKey+"/"):
			f.Problems = append(f.Problems, fmt.Sprintf("%s: config.orrery.service %q is not %q or a folder in it; it is the service in its own folder", file, named, repoKey))
		default:
			key = named
		}
		f.Roots = append(f.Roots, Root{File: file, Service: key})
	}
	return nil
}

// unreadRoot keeps the root an infra.yaml that cannot be read was before,
// and says so.
func (f *Found) unreadRoot(file string, why error, previous []Root) {
	i := slices.IndexFunc(previous, func(r Root) bool { return r.File == file })
	if i < 0 {
		f.Problems = append(f.Problems, fmt.Sprintf("%s: %v, so whether it is an infra project is not known; it is no root until it can be read", file, why))
		return
	}
	f.Roots = append(f.Roots, previous[i])
	f.Problems = append(f.Problems, fmt.Sprintf("%s: %v, so whether it is an infra project is not known; the root it was, %s, stands", file, why, previous[i].Service))
}

// InfraProject says whether an infra.yaml is an infra project file, by what
// infra has asked of every one since its first release: version 1, at least
// one environment, and config.terraform.build_context. Any other file of the
// name is another tool's. The keys are looked for as written, and their
// values once infra's variables are resolved. An error says it cannot be
// read for it: it is not YAML, or a file with infra's keys has variables
// that do not resolve.
func InfraProject(text []byte) (bool, error) {
	var raw any
	if err := yaml.Unmarshal(text, &raw); err != nil {
		return false, fmt.Errorf("parsing YAML: %w", err)
	}
	if !infraShaped(raw, func(v any) bool { return v != nil }) {
		return false, nil
	}
	resolved, err := interpolateInfraVars(text)
	if err != nil {
		return false, fmt.Errorf("interpolating variables: %w", err)
	}
	var doc any
	if err := yaml.Unmarshal(resolved, &doc); err != nil {
		return false, fmt.Errorf("parsing YAML: %w", err)
	}
	return infraShaped(doc, func(v any) bool {
		switch v := v.(type) {
		case int:
			return v == 1
		case map[string]any:
			return len(v) > 0
		case string:
			return strings.TrimSpace(v) != ""
		}
		return false
	}), nil
}

// infraShaped says whether doc holds version, environments, and
// config.terraform.build_context, each as holds says.
func infraShaped(doc any, holds func(any) bool) bool {
	return holds(member(doc, "version")) && holds(member(doc, "environments")) &&
		holds(member(member(member(doc, "config"), "terraform"), "build_context"))
}

// member is a mapping's value at key, or nil when v is no mapping.
func member(v any, key string) any {
	if m, ok := v.(map[string]any); ok {
		return m[key]
	}
	return nil
}

// IsRoot says whether an infra.yaml names the service at key as its root.
func (f *Found) IsRoot(key string) bool {
	return slices.ContainsFunc(f.Roots, func(r Root) bool { return r.Service == key })
}

// InfraService is the service an infra.yaml names in config.orrery.service,
// lowercase, after its variables are resolved; "" when it names none.
func InfraService(text []byte) (string, error) {
	resolved, err := interpolateInfraVars(text)
	if err != nil {
		return "", fmt.Errorf("infra.yaml: interpolating variables: %w", err)
	}
	var cfg struct {
		Config struct {
			Orrery struct {
				Service string `yaml:"service"`
			} `yaml:"orrery"`
		} `yaml:"config"`
	}
	if err := yaml.Unmarshal(resolved, &cfg); err != nil {
		return "", fmt.Errorf("infra.yaml: parsing config: %w", err)
	}
	return strings.ToLower(strings.TrimSpace(cfg.Config.Orrery.Service)), nil
}

var infraVarRef = regexp.MustCompile(`\$\{var\.([a-zA-Z0-9_.-]+)\}`)

// interpolateInfraVars expands ${var.<name>} across an infra.yaml's text by
// infra's own rules: names come from the top-level vars map, a var may name
// others, a cycle or a reference to a var that is not there is an error, and
// anything else in braces is left as it is.
func interpolateInfraVars(data []byte) ([]byte, error) {
	var partial struct {
		Vars map[string]string `yaml:"vars"`
	}
	if err := yaml.Unmarshal(data, &partial); err != nil {
		return nil, fmt.Errorf("parsing vars section: %w", err)
	}
	vars := partial.Vars
	if len(vars) == 0 {
		return data, nil
	}
	sorted, err := sortInfraVars(vars)
	if err != nil {
		return nil, err
	}
	resolved := make(map[string]string, len(vars))
	for _, name := range sorted {
		resolved[name] = expandInfraVars(vars[name], resolved)
	}
	for name, val := range resolved {
		if refs := infraVarRef.FindAllString(val, -1); len(refs) > 0 {
			return nil, fmt.Errorf("unresolved variable references in var %q: %v", name, refs)
		}
	}
	result := expandInfraVars(string(data), resolved)
	if refs := infraVarRef.FindAllString(result, -1); len(refs) > 0 {
		return nil, fmt.Errorf("undefined variable references: %v", refs)
	}
	return []byte(result), nil
}

// sortInfraVars orders the vars so each comes after the vars it names.
func sortInfraVars(vars map[string]string) ([]string, error) {
	deps := map[string][]string{}
	inDegree := map[string]int{}
	for name, val := range vars {
		inDegree[name] += 0
		for _, m := range infraVarRef.FindAllStringSubmatch(val, -1) {
			if _, ok := vars[m[1]]; ok {
				deps[name] = append(deps[name], m[1])
				inDegree[m[1]]++
			}
		}
	}
	var queue, sorted []string
	for name, degree := range inDegree {
		if degree == 0 {
			queue = append(queue, name)
		}
	}
	for len(queue) > 0 {
		name := queue[0]
		queue = queue[1:]
		sorted = append(sorted, name)
		for _, dep := range deps[name] {
			if inDegree[dep]--; inDegree[dep] == 0 {
				queue = append(queue, dep)
			}
		}
	}
	if len(sorted) != len(vars) {
		var cycled []string
		for name, degree := range inDegree {
			if degree > 0 {
				cycled = append(cycled, name)
			}
		}
		slices.Sort(cycled)
		return nil, fmt.Errorf("circular variable references detected: %v", cycled)
	}
	slices.Reverse(sorted)
	return sorted, nil
}

func expandInfraVars(s string, resolved map[string]string) string {
	return infraVarRef.ReplaceAllStringFunc(s, func(match string) string {
		if val, ok := resolved[infraVarRef.FindStringSubmatch(match)[1]]; ok {
			return val
		}
		return match
	})
}
