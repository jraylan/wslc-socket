package api

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/jraylan/wslc-socket/internal/fakewslc"
)

func TestPruneRejectsFiltersThatMatchEverything(t *testing.T) {
	bad := []string{
		`{"label":{"app=test":false}}`,
		`{"label":{"app=test":true,"app=other":false}}`,
		`{"label":{}}`,
		`{"label":[]}`,
		`{"label":null}`,
		`{"label!":[]}`,
		`{"label":[""]}`,
		`{"label":"app=test"}`,
		`{"until":{"24h":false}}`,
		`not-json`,
	}
	for _, resource := range []string{"containers", "images", "networks", "volumes", "system"} {
		t.Run(resource, func(t *testing.T) {
			s, rec := newTestServer(t, fakewslc.Fake{})
			path := "/v1.57/" + resource + "/prune"
			for _, f := range bad {
				if w := do(s, http.MethodPost, path+"?filters="+url.QueryEscape(f), ""); w.Code != http.StatusBadRequest {
					t.Errorf("filters=%s: status = %d, want 400", f, w.Code)
				}
			}
			for _, q := range []string{
				`filters=%7B%22label%22%3A%5B%22a%22%5D%7D%zz`, // bad escape
				`filters={"label":["a;b"]}`,                    // raw semicolon
				`filters=%7B%7D&filters=%7B%7D`,
			} {
				req := httptest.NewRequest(http.MethodPost, path, nil)
				req.URL.RawQuery = q
				w := httptest.NewRecorder()
				s.engine.ServeHTTP(w, req)
				if w.Code != http.StatusBadRequest {
					t.Errorf("query %s: status = %d, want 400", q, w.Code)
				}
			}
			if calls := rec.Calls(); len(calls) != 0 {
				t.Errorf("wslc was called for a rejected prune: %q", calls)
			}
			if w := do(s, http.MethodPost, path, ""); w.Code != http.StatusOK {
				t.Errorf("without filters: status = %d, want 200", w.Code)
			}
		})
	}
}

func TestValidatePruneFiltersAcceptsActiveFilters(t *testing.T) {
	for _, f := range []string{
		"", "{}",
		`{"label":{"app=test":true}}`,
		`{"label":["app=test"],"label!":["keep"]}`,
		`{"dangling":{"false":true}}`,
		`{"until":[]}`, // Docker treats this as no filter
	} {
		if err := validatePruneFilters(f); err != nil {
			t.Errorf("filters=%s: %v", f, err)
		}
	}
}
