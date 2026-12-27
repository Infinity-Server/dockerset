package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"go.yaml.in/yaml/v3"
)

type routeSpec struct {
	Route  string     `yaml:"route"`
	Path   string     `yaml:"path"`
	Fields fieldPaths `yaml:"fields"`
	All    bool       `yaml:"all"`
}

type fieldPaths [][]string

// Split dotted paths once at startup. Escape literal dots and backslashes.
func (paths *fieldPaths) UnmarshalYAML(node *yaml.Node) error {
	var fields []string
	if err := node.Decode(&fields); err != nil {
		return err
	}
	for _, field := range fields {
		var parts []string
		var key strings.Builder
		escaped := false
		for _, r := range field {
			switch {
			case escaped:
				if r != '.' && r != '\\' {
					return fmt.Errorf("invalid escape in field %q", field)
				}
				key.WriteRune(r)
				escaped = false
			case r == '\\':
				escaped = true
			case r == '.':
				if key.Len() == 0 {
					return fmt.Errorf("empty segment in field %q", field)
				}
				parts = append(parts, key.String())
				key.Reset()
			default:
				key.WriteRune(r)
			}
		}
		if escaped || key.Len() == 0 {
			return fmt.Errorf("invalid field path %q", field)
		}
		*paths = append(*paths, append(parts, key.String()))
	}
	return nil
}

func validPath(path string) bool {
	if !strings.HasPrefix(path, "/") {
		return false
	}
	for _, part := range strings.Split(path[1:], "/") {
		if part == "." || part == ".." || !safeName.MatchString(part) {
			return false
		}
	}
	return true
}

// Only configured paths are sent to the in-cluster API server. Query
// parameters come from the deployment and never from the browser.
func clusterPath(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || !strings.HasPrefix(raw, "/") || u.IsAbs() || u.Host != "" || strings.HasPrefix(raw, "//") || strings.Contains(raw, "#") || strings.Contains(u.Path, "\\") {
		return "", errors.New("expected a Kubernetes API path")
	}
	for _, segment := range strings.Split(u.Path, "/") {
		if segment == ".." || segment == "." {
			return "", errors.New("invalid path segment")
		}
	}
	path := u.RequestURI()
	if !strings.HasPrefix(path, "/api/") && !strings.HasPrefix(path, "/apis/") {
		return "", errors.New("Kubernetes path must start with /api/ or /apis/")
	}
	return path, nil
}

func parseRoutes(config string) (map[string]routeSpec, error) {
	var entries []routeSpec
	dec := yaml.NewDecoder(strings.NewReader(config))
	dec.KnownFields(true)
	if err := dec.Decode(&entries); err != nil {
		return nil, fmt.Errorf("API_MAP: %w", err)
	}
	if len(entries) == 0 || dec.Decode(new(any)) != io.EOF {
		return nil, errors.New("API_MAP requires one nonempty list")
	}
	routes := make(map[string]routeSpec, len(entries))
	for _, spec := range entries {
		route := spec.Route
		upstream, err := clusterPath(spec.Path)
		if err != nil {
			return nil, fmt.Errorf("API_MAP route %q: %w", route, err)
		}
		spec.Path = upstream
		if _, exists := routes[route]; exists {
			return nil, fmt.Errorf("duplicate API_MAP route %q", route)
		}
		routes[route] = spec
		if !validPath(route) || spec.All == (len(spec.Fields) > 0) {
			return nil, fmt.Errorf("invalid API_MAP route %q: check paths and choose fields or all", route)
		}
	}
	return routes, nil
}

// Merge selected branches, retaining the original JSON structure.
func project(w http.ResponseWriter, body io.Reader, fields [][]string) {
	var src map[string]any
	dec := json.NewDecoder(body)
	dec.UseNumber()
	if dec.Decode(&src) != nil {
		http.Error(w, "invalid upstream response", 502)
		return
	}
	out := map[string]any{}
	for _, field := range fields {
		from, to := src, out
		for i, key := range field {
			value, ok := from[key]
			if !ok {
				http.Error(w, "field unavailable", 502)
				return
			}
			if i == len(field)-1 {
				to[key] = value
				break
			}
			from, _ = value.(map[string]any)
			if _, ok := to[key]; !ok {
				to[key] = map[string]any{}
			}
			to, _ = to[key].(map[string]any)
		}
	}
	json.NewEncoder(w).Encode(out)
}
