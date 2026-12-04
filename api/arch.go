package api

import (
	"runtime"
	"sync"

	"golang.org/x/sys/windows"
)

// Machine types from winnt.h, as IsWow64Process2 reports them.
const (
	imageFileMachineI386  = 0x014c
	imageFileMachineARMNT = 0x01c4
	imageFileMachineAMD64 = 0x8664
	imageFileMachineARM64 = 0xaa64
)

// machineArch maps a Windows machine type to Go's name for it, which is what
// /version reports; "" when unknown.
func machineArch(m uint16) string {
	switch m {
	case imageFileMachineAMD64:
		return "amd64"
	case imageFileMachineARM64:
		return "arm64"
	case imageFileMachineI386:
		return "386"
	case imageFileMachineARMNT:
		return "arm"
	}
	return ""
}

// unameArch maps Go's architecture name to the `uname -m` spelling that
// /info's Architecture uses.
func unameArch(goarch string) string {
	switch goarch {
	case "amd64":
		return "x86_64"
	case "arm64":
		return "aarch64"
	case "386":
		return "i686"
	}
	return goarch
}

var nativeArch = sync.OnceValue(func() string {
	var process, native uint16
	if err := windows.IsWow64Process2(windows.CurrentProcess(), &process, &native); err == nil {
		if a := machineArch(native); a != "" {
			return a
		}
	}
	return runtime.GOARCH
})

// hostArch is the architecture of the machine, and so of the WSL VM that runs
// the containers. It is not the shim's own GOARCH: an amd64 build running
// under emulation on Windows on ARM still reports arm64.
func hostArch() string { return nativeArch() }
