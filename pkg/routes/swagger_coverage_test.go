package routes

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/felipeestevanatto/wamux/pkg/config"
)

// Every API route must appear in docs/swagger.json. A route added without
// @Router annotations (or without `make swagger`) fails here, so the API
// reference cannot silently fall behind the code again.
func TestEveryRouteIsInSwagger(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "docs", "swagger.json"))
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}
	if err := json.Unmarshal(raw, &spec); err != nil {
		t.Fatal(err)
	}
	documented := map[string]bool{}
	for path, ops := range spec.Paths {
		for method := range ops {
			documented[strings.ToUpper(method)+" "+path] = true
		}
	}

	// Pages, assets and redirects are not API.
	notAPI := []string{"/manager", "/swagger", "/assets", "/favicon", "/dashboard"}
	param := regexp.MustCompile(`:(\w+)`)
	eng := NewTestRouter(&config.Config{}, fixedAuth{})
	for _, r := range eng.Routes() {
		if r.Path == "/" {
			continue
		}
		skip := false
		for _, p := range notAPI {
			skip = skip || strings.HasPrefix(r.Path, p)
		}
		if skip {
			continue
		}
		key := r.Method + " " + param.ReplaceAllString(r.Path, "{$1}")
		if !documented[key] {
			t.Errorf("%s has no Swagger entry: add @Router annotations and run make swagger", key)
		}
	}
}
