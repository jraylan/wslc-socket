package api

import (
	"bufio"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jraylan/wslc-socket/common"
	"github.com/jraylan/wslc-socket/internal/fakewslc"
)

// What `wslc events --format json` prints (wslc 3.0.5).
const wslcStartEvent = `{"Action":"start","Actor":{"Attributes":{"image":"alpine","name":"web"},"ID":"65ad8392f3fcffaae1937aaaa13eff6a523778466c7f127108ae24518428e47b"},"Type":"container","from":"alpine","id":"65ad8392f3fcffaae1937aaaa13eff6a523778466c7f127108ae24518428e47b","scope":"local","status":"start","time":1798558718,"timeNano":1798558718786379961}`

func eventsCall(t *testing.T, rec *fakewslc.Recorder) []string {
	t.Helper()
	for _, call := range rec.Calls() {
		if call[0] == "events" {
			return call
		}
	}
	t.Fatalf("wslc events was not run: %q", rec.Calls())
	return nil
}

// `docker stats` subscribes to events first and reads nothing until it has the
// response header. With no event in sight it hung forever.
func TestEventsHeaderDoesNotWaitForAnEvent(t *testing.T) {
	s, _ := newTestServer(t, fakewslc.Fake{Routes: map[string]fakewslc.Fake{"events": {Delay: 20 * time.Second}}})
	srv := httptest.NewServer(s.engine)
	defer srv.Close()

	client := &http.Client{Transport: &http.Transport{ResponseHeaderTimeout: 5 * time.Second}}
	resp, err := client.Get(srv.URL + "/v1.57/events")
	if err != nil {
		t.Fatalf("no response header: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("status = %d", resp.StatusCode)
	}
}

// Decoded the way the Docker client does it: time is a number, and the ID is
// the one container inspect reports.
func TestEventsReachTheClient(t *testing.T) {
	s, rec := newTestServer(t, fakewslc.Fake{Routes: map[string]fakewslc.Fake{
		"events": {Stdout: wslcStartEvent + "\n"},
	}})
	w := do(s, http.MethodGet, "/v1.57/events", "")
	if w.Code != http.StatusOK {
		t.Fatalf("status %d: %s", w.Code, w.Body)
	}
	sc := bufio.NewScanner(w.Body)
	if !sc.Scan() {
		t.Fatal("no event arrived")
	}
	var evt struct {
		Type, Action string
		Actor        struct {
			ID         string
			Attributes map[string]string
		}
		Time     int64 `json:"time"`
		TimeNano int64 `json:"timeNano"`
	}
	if err := json.Unmarshal(sc.Bytes(), &evt); err != nil {
		t.Fatalf("%s: %v", sc.Text(), err)
	}
	if evt.Type != "container" || evt.Action != "start" || evt.Actor.Attributes["image"] != "alpine" {
		t.Errorf("event = %+v", evt)
	}
	if want := common.Sha256Hex("web"); evt.Actor.ID != want {
		t.Errorf("ID = %s, want the ID of container inspect, %s", evt.Actor.ID, want)
	}
	if evt.Time != 1798558718 || evt.TimeNano != 1798558718786379961 {
		t.Errorf("time = %d, timeNano = %d", evt.Time, evt.TimeNano)
	}
	if call := eventsCall(t, rec); !strings.Contains(strings.Join(call, " "), "--format json") {
		t.Errorf("wslc was not asked for JSON: %q", call)
	}
}

func TestEventsPassTimesAndFilters(t *testing.T) {
	s, rec := newTestServer(t, fakewslc.Fake{})
	q := url.Values{
		"since":   {"1798558000"},
		"until":   {"1798559000"},
		"filters": {`{"type":{"container":true},"event":["die"]}`},
	}
	if w := do(s, http.MethodGet, "/v1.57/events?"+q.Encode(), ""); w.Code != http.StatusOK {
		t.Fatalf("status %d: %s", w.Code, w.Body)
	}
	want := []string{"events", "--format", "json", "--since", "1798558000", "--until", "1798559000",
		"--filter", "event=die", "--filter", "type=container"}
	if got := eventsCall(t, rec); !slices.Equal(got, want) {
		t.Errorf("wslc call\n got %q\nwant %q", got, want)
	}
}

// Everything up to a point in time: "from now on" would leave nothing.
func TestEventsUntilAloneKeepsThePast(t *testing.T) {
	s, rec := newTestServer(t, fakewslc.Fake{})
	do(s, http.MethodGet, "/v1.57/events?until=1798559000", "")
	want := []string{"events", "--format", "json", "--since", "0", "--until", "1798559000"}
	if got := eventsCall(t, rec); !slices.Equal(got, want) {
		t.Errorf("wslc call\n got %q\nwant %q", got, want)
	}
}

// The store knows neither container, as after a removal. wslc must not see the
// filter, because it knows other IDs.
func TestEventsFilterByContainer(t *testing.T) {
	s, rec := newTestServer(t, fakewslc.Fake{Routes: map[string]fakewslc.Fake{
		"events": {Stdout: wslcStartEvent + "\n" + strings.ReplaceAll(wslcStartEvent, `"web"`, `"web-db"`) + "\n"},
	}})
	web, db := common.Sha256Hex("web"), common.Sha256Hex("web-db")
	for value, want := range map[string][]string{
		web:      {web},
		web[:12]: {web},
		"web-db": {db},
		"web":    {web, db}, // Docker takes a name as a prefix, too
		"other":  nil,
	} {
		w := do(s, http.MethodGet, "/v1.57/events?filters="+url.QueryEscape(`{"container":["`+value+`"]}`), "")
		var got []string
		for line := range strings.Lines(w.Body.String()) {
			var evt struct{ Actor struct{ ID string } }
			if err := json.Unmarshal([]byte(line), &evt); err != nil {
				t.Fatalf("%s: %v", line, err)
			}
			got = append(got, evt.Actor.ID)
		}
		if !slices.Equal(got, want) {
			t.Errorf("container=%s\n got %q\nwant %q", value, got, want)
		}
	}
	if call := eventsCall(t, rec); slices.Contains(call, "--filter") {
		t.Errorf("wslc got the container filter: %q", call)
	}
}

// An event must not wait in a buffer until the next one or the end.
func TestEventsArriveWhileWslcIsRunning(t *testing.T) {
	s, _ := newTestServer(t, fakewslc.Fake{Routes: map[string]fakewslc.Fake{
		"events": {Stdout: wslcStartEvent + "\n", Delay: 20 * time.Second},
	}})
	srv := httptest.NewServer(s.engine)
	defer srv.Close()

	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get(srv.URL + "/v1.57/events")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if line, err := bufio.NewReader(resp.Body).ReadString('\n'); err != nil || !strings.Contains(line, "start") {
		t.Errorf("got %q, %v", line, err)
	}
}

func TestEventsRejectBadInput(t *testing.T) {
	s, rec := newTestServer(t, fakewslc.Fake{})
	for _, q := range []string{"since=--session", "until=-1", "filters=nonsense"} {
		if w := do(s, http.MethodGet, "/v1.57/events?"+q, ""); w.Code != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400", q, w.Code)
		}
	}
	if calls := rec.Calls(); len(calls) != 0 {
		t.Errorf("wslc was called: %q", calls)
	}
}
