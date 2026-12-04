package api

import (
	"net/http"
	"slices"
	"testing"

	"github.com/jraylan/wslc-socket/internal/fakewslc"
)

func TestParseHumanSize(t *testing.T) {
	for in, want := range map[string]int64{
		"8.43MB": 8_430_000, "1.64GB": 1_640_000_000, "512kB": 512_000, "17B": 17,
		"1KiB": 1024, "2": 2, "N/A": 0, "": 0,
	} {
		if got := parseHumanSize(in); got != want {
			t.Errorf("parseHumanSize(%q) = %d, want %d", in, got, want)
		}
	}
}

// Two tags of one image, as wslc 3.0.5 lists them: one row each, with
// Size and Containers as text.
const imageRows = `{"Containers":"2","CreatedAt":"2026-11-05 15:00:28 -0300 BRT","ID":"3ea06e4cb95e","Repository":"alpine","Size":"8.43MB","Tag":"latest"}
{"Containers":"2","CreatedAt":"2026-11-05 15:00:28 -0300 BRT","ID":"3ea06e4cb95e","Repository":"probe","Size":"8.43MB","Tag":"t1"}
`

func TestImagesListGroupsTagsAndReadsSizes(t *testing.T) {
	// The fake answers inspect with the rows too, which have no full Id:
	// the summary then comes from the rows alone.
	s, rec := newTestServer(t, fakewslc.Fake{Stdout: imageRows})
	w := do(s, http.MethodGet, "/v1.54/images/json", "")
	if w.Code != http.StatusOK {
		t.Fatalf("GET /images/json = %d: %s", w.Code, w.Body)
	}
	type summary struct {
		Id         string
		RepoTags   []string
		Size       int64
		Containers int64
		Created    int64
	}
	imgs := decode[[]summary](t, w)
	if len(imgs) != 1 {
		t.Fatalf("got %d images, want 1: %s", len(imgs), w.Body)
	}
	img := imgs[0]
	if img.Id != "3ea06e4cb95e" || !slices.Equal(img.RepoTags, []string{"alpine:latest", "probe:t1"}) ||
		img.Size != 8_430_000 || img.Containers != 2 || img.Created != 1793901628 {
		t.Errorf("image = %+v", img)
	}
	if calls := rec.Calls(); len(calls) != 2 || !slices.Equal(calls[1], []string{"image", "inspect", "3ea06e4cb95e"}) {
		t.Errorf("wslc calls = %q, want ls then one inspect", calls)
	}
}

func TestImageSummaryPrefersInspect(t *testing.T) {
	row := map[string]any{"ID": "3ea06e4cb95e", "Size": "8.43MB", "Containers": "0"}
	insp := map[string]any{
		"Id":          "sha256:3ea06e4cb95e726ea6c6cc4377570ac4c4050d78710004cbd631ca809daf7e8e",
		"Size":        float64(8431459),
		"Created":     "2026-11-05T18:00:28.583714131Z",
		"RepoTags":    []any{"alpine:latest"},
		"RepoDigests": []any{"alpine@sha256:f59a"},
		"Config":      map[string]any{"Labels": map[string]any{"a": "1"}},
	}
	got := imageSummary(row, []string{"alpine:latest"}, insp)
	if got["Id"] != insp["Id"] || got["Size"] != int64(8431459) || got["Created"] != int64(1793901628) ||
		!slices.Equal(got["RepoDigests"].([]string), []string{"alpine@sha256:f59a"}) ||
		got["Labels"].(map[string]string)["a"] != "1" || got["Containers"] != int64(0) {
		t.Errorf("imageSummary = %v", got)
	}
}
