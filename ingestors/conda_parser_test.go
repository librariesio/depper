package ingestors

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const condaRepodata = `{
  "info": {"subdir": "linux-64"},
  "packages.conda": {"big-1.0-0.conda": {"name": "big", "version": "1.0", "timestamp": 1700000000000}},
  "packages": {
    "old-1.0-0.tar.bz2": {"name": "old", "version": "1.0", "build": "0", "depends": ["a", "b"], "timestamp": 1000},
    "new-2.0-0.tar.bz2": {"name": "new", "version": "2.0", "build": "0", "depends": [], "timestamp": 1700000000000},
    "notime-3.0-0.tar.bz2": {"name": "notime", "version": "3.0"}
  },
  "removed": []
}`

func newCondaTestServer(t *testing.T, body string) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/linux-64/") || strings.HasPrefix(r.URL.Path, "/noarch/") {
			_, _ = w.Write([]byte(body))
			return
		}
		_, _ = w.Write([]byte(`{"packages": {}}`))
	}))
	t.Cleanup(server.Close)
	return server
}

func TestCondaParser_GetPackages(t *testing.T) {
	server := newCondaTestServer(t, condaRepodata)
	parser := NewCondaParser(server.URL, "conda_forge")

	results, err := parser.GetPackages(time.UnixMilli(1600000000000))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// "new" is returned once for each of the two architectures serving the body.
	if len(results) != 2 {
		t.Fatalf("got %d results, wanted 2: %v", len(results), results)
	}
	for _, result := range results {
		if result.Name != "new" || result.Version != "2.0" || result.Platform != "conda_forge" {
			t.Errorf("unexpected result %+v", result)
		}
		if !result.CreatedAt.Equal(time.UnixMilli(1700000000000)) {
			t.Errorf("unexpected CreatedAt %v", result.CreatedAt)
		}
		if result.DiscoveryLag <= 0 {
			t.Errorf("expected a positive DiscoveryLag, got %v", result.DiscoveryLag)
		}
	}
}

func TestCondaParser_GetPackagesZeroLastRunIncludesMissingTimestamps(t *testing.T) {
	server := newCondaTestServer(t, condaRepodata)
	parser := NewCondaParser(server.URL, "conda_main")

	results, err := parser.GetPackages(time.Unix(0, 0))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// old, new and notime for each of two architectures.
	if len(results) != 6 {
		t.Fatalf("got %d results, wanted 6", len(results))
	}
}

func TestCondaParser_GetPackagesErrors(t *testing.T) {
	bodies := map[string]string{
		"missing packages key": `{"info": {}}`,
		"truncated":            `{"info": {}, "packages": {"a-1": {"name": "a", "version": "1", "timestamp": 1`,
		"truncated skip":       `{"packages.conda": {"a": {"name":`,
		"not an object":        `[]`,
		"empty":                ``,
	}
	for name, body := range bodies {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte(body))
			}))
			defer server.Close()

			if _, err := NewCondaParser(server.URL, "conda_forge").GetPackages(time.Unix(0, 0)); err == nil {
				t.Error("expected an error")
			}
		})
	}
}
