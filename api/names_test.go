package api

import (
	"net/http"
	"testing"

	"github.com/jraylan/wslc-socket/internal/fakewslc"
)

func TestNamesThatLookLikeOptionsAreRejected(t *testing.T) {
	s, rec := newTestServer(t, fakewslc.Fake{})
	for _, tc := range []struct{ method, path, body string }{
		{"GET", "/images/get?names=alpine&names=--output%3DC%3A%5Cx", ""},
		{"GET", "/images/--output=x/get", ""},
		{"GET", "/images/%2D%2Doutput=x/get", ""},
		{"GET", "/images/--output=C:/x/y/get", ""}, // routed by handleNoRoute
		{"GET", "/images//-x/json", ""},
		{"DELETE", "/images/--force", ""},
		{"DELETE", "/images/%20--force", ""},
		{"GET", "/images/get?names=%09--output%3Dx", ""},
		{"DELETE", "/containers/%C2%A0--force", ""},
		{"POST", "/volumes/create", `{"Name":" --driver"}`},
		{"POST", "/networks/web/connect", `{"Container":"\u200b--ip"}`},
		{"POST", "/images/create?fromImage=--quiet", ""},
		{"POST", "/images/-a/push?tag=1", ""},
		{"POST", "/images/alpine/tag?repo=-x&tag=1", ""},
		{"GET", "/images/search?term=--limit", ""},
		{"GET", "/containers/--all/json", ""},
		{"GET", "/containers/-f/logs?stdout=1", ""},
		{"POST", "/containers/--all/start", ""},
		{"DELETE", "/containers/--force", ""},
		{"POST", "/containers/create?name=-x", `{"Image":"alpine"}`},
		{"POST", "/containers/create", `{"Image":"--privileged"}`},
		{"GET", "/volumes/--all", ""},
		{"DELETE", "/volumes/--force", ""},
		{"POST", "/volumes/create", `{"Name":"--driver"}`},
		{"DELETE", "/networks/-x", ""},
		{"POST", "/networks/create", `{"Name":"--internal"}`},
		{"POST", "/networks/web/connect", `{"Container":"--ip"}`},
		{"POST", "/networks/web/disconnect", `{"Container":"--force"}`},
	} {
		if w := do(s, tc.method, "/v1.57"+tc.path, tc.body); w.Code != http.StatusBadRequest {
			t.Errorf("%s %s %s = %d, want 400", tc.method, tc.path, tc.body, w.Code)
		}
	}
	if calls := rec.Calls(); len(calls) != 0 {
		t.Errorf("wslc was called: %q", calls)
	}
}

func TestLooksLikeOption(t *testing.T) {
	for _, before := range []string{"", " ", "  ", "\t", "\n", "\r\n", "\v", "\f", "\x00", "\u00a0", "\u2003", "\u3000", "\u200b", "\u2060", "\ufeff", "/", " / "} {
		for _, option := range []string{"-", "-f", "--force", "--output=x"} {
			if !looksLikeOption(before + option) {
				t.Errorf("%q was accepted", before+option)
			}
		}
	}
	for _, name := range []string{"", " ", "web", "web-1", "web --force", "my-org/-app", " web -x", "_-x"} {
		if looksLikeOption(name) {
			t.Errorf("%q was rejected", name)
		}
	}
}

// A dash anywhere else, and in option values or container arguments, is fine.
func TestNamesWithInnerDashesAreAccepted(t *testing.T) {
	for _, tc := range []struct{ method, path, body string }{
		{"GET", "/images/get?names=my-org/my-app:v1-rc", ""},
		{"DELETE", "/images/registry.local:5000/-/app", ""},
		{"GET", "/containers/web-1/logs?stdout=1&tail=-1", ""},
		{"POST", "/containers/create?name=web-1", `{"Image":"alpine","Cmd":["-c","--flag"]}`},
		{"POST", "/volumes/create", `{}`},
	} {
		s, rec := newTestServer(t, fakewslc.Fake{})
		if w := do(s, tc.method, "/v1.57"+tc.path, tc.body); w.Code == http.StatusBadRequest || len(rec.Calls()) == 0 {
			t.Errorf("%s %s %s = %d, want it passed on to wslc", tc.method, tc.path, tc.body, w.Code)
		}
	}
}
