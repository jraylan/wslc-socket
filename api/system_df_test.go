package api

import (
	"net/http"
	"testing"

	"github.com/jraylan/wsl3-socket/internal/fakewslc"
)

func TestContainerSizes(t *testing.T) {
	for in, want := range map[string][2]int64{
		"0B (virtual 1.64GB)":   {0, 1_640_000_000},
		"12.5MB (virtual 20MB)": {12_500_000, 20_000_000},
		"3kB":                   {3_000, 3_000},
		"":                      {0, 0},
	} {
		rw, root := containerSizes(in)
		if rw != want[0] || root != want[1] {
			t.Errorf("containerSizes(%q) = %d, %d; want %d, %d", in, rw, root, want[0], want[1])
		}
	}
}

func TestSystemDfUsageBlocks(t *testing.T) {
	s, _ := newTestServer(t, fakewslc.Fake{Stdout: imageRows})
	w := do(s, http.MethodGet, "/v1.55/system/df", "")
	if w.Code != http.StatusOK {
		t.Fatalf("GET /system/df = %d: %s", w.Code, w.Body)
	}
	type usage struct {
		TotalCount, ActiveCount, TotalSize, Reclaimable int64
		Items                                           []map[string]any
	}
	got := decode[map[string]*usage](t, w)
	for _, k := range []string{"ImageUsage", "ContainerUsage", "VolumeUsage", "BuildCacheUsage"} {
		if got[k] == nil {
			t.Errorf("%s missing: %s", k, w.Body)
		} else if got[k].Items != nil {
			t.Errorf("%s has items without verbose", k)
		}
	}
	// imageRows: one image, two tags, used by two containers.
	if img := got["ImageUsage"]; img != nil && (img.TotalCount != 1 || img.ActiveCount != 1 ||
		img.TotalSize != 8_430_000 || img.Reclaimable != 0) {
		t.Errorf("ImageUsage = %+v", *img)
	}
}

func TestSystemDfTypeAndVerbose(t *testing.T) {
	s, rec := newTestServer(t, fakewslc.Fake{Stdout: imageRows})
	w := do(s, http.MethodGet, "/v1.55/system/df?type=image&verbose=1", "")
	got := decode[map[string]map[string]any](t, w)
	if len(got) != 1 || got["ImageUsage"] == nil {
		t.Fatalf("type=image answered %s", w.Body)
	}
	if items, _ := got["ImageUsage"]["Items"].([]any); len(items) != 1 {
		t.Errorf("verbose items = %v", got["ImageUsage"]["Items"])
	}
	for _, call := range rec.Calls() {
		if call[0] != "image" {
			t.Errorf("type=image called %q", call)
		}
	}
}
