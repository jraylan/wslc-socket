package main

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

// tokenDefaultDacl mirrors TOKEN_DEFAULT_DACL.
type tokenDefaultDacl struct {
	DefaultDacl *windows.ACL
}

// grantUserDefaultDacl adds the process's own user to the default DACL of
// its token, keeping the entries already there.
//
// A service's token gets a default DACL that names the service's logon
// session, not the user, and every object created without an explicit
// security descriptor gets that DACL. wslc.exe inherits the token, and the
// wslc session it talks to runs in the user's interactive logon: when wslc
// changes a container's state (create, start, stop, kill, rm), the change
// goes through, but wslc then fails with E_ACCESSDENIED. The same commands
// succeed from a terminal, elevated or not. With the user in the default
// DACL, the objects wslc creates are open to the user's session again.
//
// It returns the default DACL from before and after the change, as SDDL, for
// the log.
func grantUserDefaultDacl() (before, after string, err error) {
	var tok windows.Token
	err = windows.OpenProcessToken(windows.CurrentProcess(),
		windows.TOKEN_QUERY|windows.TOKEN_ADJUST_DEFAULT, &tok)
	if err != nil {
		return "", "", fmt.Errorf("open process token: %w", err)
	}
	defer tok.Close()

	tu, err := tok.GetTokenUser()
	if err != nil {
		return "", "", fmt.Errorf("read token user: %w", err)
	}

	old, err := readDefaultDacl(tok)
	if err != nil {
		return "", "", err
	}
	before = daclSDDL(old)

	acl, err := windows.ACLFromEntries([]windows.EXPLICIT_ACCESS{{
		AccessPermissions: windows.GENERIC_ALL,
		AccessMode:        windows.GRANT_ACCESS,
		Inheritance:       windows.NO_INHERITANCE,
		Trustee: windows.TRUSTEE{
			TrusteeForm:  windows.TRUSTEE_IS_SID,
			TrusteeType:  windows.TRUSTEE_IS_USER,
			TrusteeValue: windows.TrusteeValueFromSID(tu.User.Sid),
		},
	}}, old)
	if err != nil {
		return before, "", fmt.Errorf("build default DACL: %w", err)
	}

	tdd := tokenDefaultDacl{DefaultDacl: acl}
	err = windows.SetTokenInformation(tok, windows.TokenDefaultDacl,
		(*byte)(unsafe.Pointer(&tdd)), uint32(unsafe.Sizeof(tdd)))
	if err != nil {
		return before, "", fmt.Errorf("set default DACL: %w", err)
	}
	return before, daclSDDL(acl), nil
}

// readDefaultDacl returns the token's default DACL, or nil if it has none.
// The ACL points into a buffer that stays alive as long as the result does.
func readDefaultDacl(tok windows.Token) (*windows.ACL, error) {
	var n uint32
	_ = windows.GetTokenInformation(tok, windows.TokenDefaultDacl, nil, 0, &n)
	if n == 0 {
		return nil, fmt.Errorf("read default DACL size")
	}
	buf := make([]byte, n)
	if err := windows.GetTokenInformation(tok, windows.TokenDefaultDacl, &buf[0], n, &n); err != nil {
		return nil, fmt.Errorf("read default DACL: %w", err)
	}
	return (*tokenDefaultDacl)(unsafe.Pointer(&buf[0])).DefaultDacl, nil
}

// daclSDDL renders a DACL as SDDL, for logging only.
func daclSDDL(acl *windows.ACL) string {
	sd, err := windows.NewSecurityDescriptor()
	if err != nil {
		return "?"
	}
	if err := sd.SetDACL(acl, acl != nil, false); err != nil {
		return "?"
	}
	return sd.String()
}
