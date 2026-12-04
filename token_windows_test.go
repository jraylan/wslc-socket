package main

import (
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

func TestGrantUserDefaultDacl(t *testing.T) {
	before, after, err := grantUserDefaultDacl()
	if err != nil {
		t.Fatalf("grantUserDefaultDacl: %v", err)
	}
	tu, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	// SDDL writes well-known accounts by alias (the built-in Administrator
	// that CI runs as is "LA"), so render the expected entry the same way.
	sd, err := windows.SecurityDescriptorFromString("D:(A;;GA;;;" + tu.User.Sid.String() + ")")
	if err != nil {
		t.Fatal(err)
	}
	ace := strings.TrimPrefix(sd.String(), "D:")
	if !strings.Contains(after, ace) {
		t.Errorf("default DACL after = %q, want it to contain %q", after, ace)
	}
	// Entries already there are kept.
	for _, part := range strings.Split(strings.TrimPrefix(before, "D:"), ")") {
		if part != "" && !strings.Contains(after, part+")") {
			t.Errorf("entry %q from before (%q) missing after (%q)", part+")", before, after)
		}
	}
	t.Logf("before %s\nafter  %s", before, after)
}
