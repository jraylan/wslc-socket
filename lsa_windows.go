package main

import (
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// golang.org/x/sys/windows doesn't wrap the LSA policy API, which is the only
// way to grant an account the "Log on as a service" right. Without that right
// a service configured to run as a regular user fails to start (error 1069).

var (
	modadvapi32               = windows.NewLazySystemDLL("advapi32.dll")
	procLsaOpenPolicy         = modadvapi32.NewProc("LsaOpenPolicy")
	procLsaAddAccountRights   = modadvapi32.NewProc("LsaAddAccountRights")
	procLsaClose              = modadvapi32.NewProc("LsaClose")
	procLsaNtStatusToWinError = modadvapi32.NewProc("LsaNtStatusToWinError")
)

const (
	policyCreateAccount = 0x00000010
	policyLookupNames   = 0x00000800
	seServiceLogonRight = "SeServiceLogonRight"
)

type lsaUnicodeString struct {
	Length        uint16
	MaximumLength uint16
	Buffer        *uint16
}

type lsaObjectAttributes struct {
	Length                   uint32
	RootDirectory            windows.Handle
	ObjectName               *lsaUnicodeString
	Attributes               uint32
	SecurityDescriptor       uintptr
	SecurityQualityOfService uintptr
}

func ntStatusError(status uintptr) error {
	code, _, _ := procLsaNtStatusToWinError.Call(status)
	return syscall.Errno(code)
}

// grantLogonAsService adds SeServiceLogonRight to account. Granting a right
// the account already holds succeeds.
func grantLogonAsService(account string) error {
	sid, _, _, err := windows.LookupSID("", account)
	if err != nil {
		return err
	}

	var attrs lsaObjectAttributes
	attrs.Length = uint32(unsafe.Sizeof(attrs))
	var policy windows.Handle
	status, _, _ := procLsaOpenPolicy.Call(0, uintptr(unsafe.Pointer(&attrs)),
		policyCreateAccount|policyLookupNames, uintptr(unsafe.Pointer(&policy)))
	if status != 0 {
		return ntStatusError(status)
	}
	defer procLsaClose.Call(uintptr(policy))

	name, err := windows.UTF16FromString(seServiceLogonRight)
	if err != nil {
		return err
	}
	right := lsaUnicodeString{
		Length:        uint16((len(name) - 1) * 2), // bytes, without the NUL
		MaximumLength: uint16(len(name) * 2),
		Buffer:        &name[0],
	}
	status, _, _ = procLsaAddAccountRights.Call(uintptr(policy),
		uintptr(unsafe.Pointer(sid)), uintptr(unsafe.Pointer(&right)), 1)
	runtime.KeepAlive(name)
	runtime.KeepAlive(sid)
	if status != 0 {
		return ntStatusError(status)
	}
	return nil
}
