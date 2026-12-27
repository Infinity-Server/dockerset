package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAPIMap(t *testing.T) {
	routes, err := parseRoutes(`
- route: /info/release
  path: /api/v1/namespaces/example/configmaps/release
  fields:
    - data.version
    - data.build\.id
- route: /jobs
  path: /apis/batch/v1/jobs
  all: true
`)
	if err != nil || len(routes) != 2 || !routes["/jobs"].All {
		t.Fatal(routes, err)
	}
	w := httptest.NewRecorder()
	project(w, strings.NewReader(`{"metadata":{},"data":{"version":"a","build.id":9007199254740993,"other":false}}`), routes["/info/release"].Fields)
	if strings.TrimSpace(w.Body.String()) != `{"data":{"build.id":9007199254740993,"version":"a"}}` {
		t.Fatal(w.Body.String())
	}
}
func TestInvalidAPIMap(t *testing.T) {
	for _, config := range []string{
		"- {route: x, path: /api/v1/jobs, all: true}",
		"- {route: /x, path: api/v1/jobs, all: true}",
		"- {route: /x, path: /api/v1/jobs}",
		"- {route: /x, path: /api/v1/jobs, fields: [data..key]}",
		"- {route: /x, path: /api/v1/jobs, fields: [data.]}",
		"- {route: /x, path: /api/v1/jobs, fields: [data.key\\]}",
		"- {route: /x, path: /api/v1/jobs, fields: [data.\\q]}",
		"- {route: /x, path: /api/v1/jobs, fields: [[]]}",
		"- {route: /x, path: /api/v1/jobs, all: true, fields: [data.version]}",
		"- {route: /x, path: /api/v1/jobs, al: true}",
		"- {route: /x, path: /api/v1/../jobs, all: true}",
		"- {route: /x, path: https://example.org, all: true}",
		"- {route: /x, path: /api/v1/jobs, all: true}\n- {route: /x, path: /api/v1/jobs, all: true}",
	} {
		if _, err := parseRoutes(config); err == nil {
			t.Error(config)
		}
	}
}

func TestClusterPath(t *testing.T) {
	for _, path := range []string{"/api/v1/pods?limit=2", "/apis/custom.example/v1/widgets"} {
		got, err := clusterPath(path)
		if err != nil || got != path {
			t.Errorf("%s: got %q, %v", path, got, err)
		}
	}
	for _, path := range []string{"", "api/v1/pods", "apis/apps/v1", "/version", "/healthz", "/readyz?verbose", "/openapi/v3", "/api-extra/v1", "/apisx/v1", "//example.org", "https://example.org", "/api/%2e%2e/x"} {
		if _, err := clusterPath(path); err == nil {
			t.Error(path)
		}
	}
}
