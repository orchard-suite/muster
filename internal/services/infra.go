package services

import (
	"context"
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

// roots reads every infra.yaml. Each names its service in
// config.orrery.service, resolved as infra resolves it; one that names none,
// cannot be read, or names a service of another repository is the service
// in its own folder, and the last two are problems.
func (f *Found) roots(ctx context.Context, files Files, paths []string, repoKey string) error {
	f.Roots = nil
	for _, file := range infraFiles(paths) {
		own := repoKey
		if dir := path.Dir(file); dir != "." {
			own += "/" + strings.ToLower(dir)
		}
		key := own
		text, err := files.Read(ctx, file)
		if err != nil {
			return err
		}
		if text != nil {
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
		}
		f.Roots = append(f.Roots, Root{File: file, Service: key})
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
