package api

import (
	"encoding/csv"
	"slices"
	"strings"
	"testing"
)

func TestMountArg(t *testing.T) {
	for _, tc := range []struct {
		source, target string
		readOnly       bool
		want           string
	}{
		{`C:\data`, "/data", false, `type=bind,source=C:\data,target=/data`},
		{"/my dir", "/data", true, "type=bind,source=/my dir,target=/data,readonly"},
		{`C:\a,b`, "/x,y", true, `type=bind,"source=C:\a,b","target=/x,y",readonly`},
		{"/a", "/x,source=/etc", false, `type=bind,source=/a,"target=/x,source=/etc"`},
		{"/a", `/x"y`, false, `type=bind,source=/a,"target=/x""y"`},
	} {
		if got := mountArg("bind", tc.source, tc.target, tc.readOnly); got != tc.want {
			t.Errorf("got %s, want %s", got, tc.want)
		}
	}
}

func TestBindsAndMountsAreQuoted(t *testing.T) {
	opts, _ := buildCreateArgs(&containerCreateRequest{HostConfig: &hostConfig{
		Binds:  []string{`C:\a,source=\b:/x:ro`},
		Mounts: []mountSpec{{Type: "volume", Source: "v", Target: "/x,type=bind"}},
	}})
	want := []string{
		"--mount", `type=bind,"source=C:\a,source=\b",target=/x,readonly`,
		"--mount", `type=volume,source=v,"target=/x,type=bind"`,
	}
	if !slices.Equal(opts, want) {
		t.Errorf("opts\n got: %q\nwant: %q", opts, want)
	}
}

// Whatever the paths are, the value must read back as the same fields.
func FuzzMountArg(f *testing.F) {
	f.Add("/a", "/b")
	f.Add(`C:\a,b`, `/x",readonly,"`)
	f.Add("a\nb", " x ")
	f.Fuzz(func(t *testing.T, source, target string) {
		if strings.Contains(source+target, "\r") {
			t.Skip("the CSV reader itself folds CRLF")
		}
		r := csv.NewReader(strings.NewReader(mountArg("bind", source, target, true)))
		got, err := r.Read()
		if want := []string{"type=bind", "source=" + source, "target=" + target, "readonly"}; err != nil || !slices.Equal(got, want) {
			t.Errorf("got %q, %v; want %q", got, err, want)
		}
	})
}

func TestHealthcheckKeepsArgumentsApart(t *testing.T) {
	for _, tc := range []struct {
		test []string
		want string
	}{
		{[]string{"CMD", "curl", "-f", "http://localhost:80/"}, "curl -f http://localhost:80/"},
		{[]string{"CMD", "test", "-f", "/my file"}, "test -f '/my file'"},
		{[]string{"CMD", "echo", "a;b", "$HOME", "it's", ""}, `echo 'a;b' '$HOME' 'it'\''s' ''`},
		{[]string{"CMD-SHELL", "curl localhost || exit 1"}, "curl localhost || exit 1"},
	} {
		opts, _ := buildCreateArgs(&containerCreateRequest{Healthcheck: &healthConfig{Test: tc.test}})
		if want := []string{"--health-cmd", tc.want}; !slices.Equal(opts, want) {
			t.Errorf("%q\n got: %q\nwant: %q", tc.test, opts, want)
		}
	}
}

// Every value must arrive whole, not merely without injecting anything.
func TestCreateKeepsValuesWhole(t *testing.T) {
	v := spaced
	opts, cmd := buildCreateArgs(&containerCreateRequest{
		Hostname: v, User: v, WorkingDir: v, StopSignal: v,
		Env: []string{"A=" + v}, Labels: map[string]string{"k " + v: v},
		Entrypoint: []string{v, "x " + v}, Cmd: []string{v, ""},
		HostConfig: &hostConfig{NetworkMode: v, CapAdd: []string{v}, CapDrop: []string{v}},
	})
	for flag, want := range map[string]string{
		"--hostname": v, "--user": v, "--workdir": v, "--stop-signal": v, "--env": "A=" + v,
		"--label": "k " + v + "=" + v, "--entrypoint": v, "--network": v, "--cap-add": v, "--cap-drop": v,
	} {
		if i := slices.Index(opts, flag); i < 0 || i+1 == len(opts) || opts[i+1] != want {
			t.Errorf("%s is not followed by %q: %q", flag, want, opts)
		}
	}
	if want := []string{"x " + v, v, ""}; !slices.Equal(cmd, want) {
		t.Errorf("cmd = %q, want %q", cmd, want)
	}
}
