package api

import (
	"net/http"
	"runtime"
	"testing"

	"github.com/jraylan/wslc-socket/internal/fakewslc"
)

func TestMachineArch(t *testing.T) {
	for m, want := range map[uint16]string{
		imageFileMachineAMD64: "amd64",
		imageFileMachineARM64: "arm64",
		imageFileMachineI386:  "386",
		imageFileMachineARMNT: "arm",
		0:                     "",
	} {
		if got := machineArch(m); got != want {
			t.Errorf("machineArch(%#x) = %q, want %q", m, got, want)
		}
	}
}

func TestUnameArch(t *testing.T) {
	for in, want := range map[string]string{"amd64": "x86_64", "arm64": "aarch64", "386": "i686", "riscv64": "riscv64"} {
		if got := unameArch(in); got != want {
			t.Errorf("unameArch(%q) = %q, want %q", in, got, want)
		}
	}
}

// Not emulated, the test binary runs on its own architecture.
func TestHostArchNative(t *testing.T) {
	if got := hostArch(); got != runtime.GOARCH {
		t.Skipf("hostArch() = %q, GOARCH = %q: running under emulation", got, runtime.GOARCH)
	}
}

func TestArchFields(t *testing.T) {
	s, _ := newTestServer(t, fakewslc.Fake{Stdout: "[]"})
	v := decode[map[string]any](t, do(s, http.MethodGet, "/v1.57/version", ""))
	i := decode[map[string]any](t, do(s, http.MethodGet, "/v1.57/info", ""))
	if v["Arch"] != hostArch() || i["Architecture"] != unameArch(hostArch()) {
		t.Errorf("version Arch = %v, info Architecture = %v", v["Arch"], i["Architecture"])
	}
}
