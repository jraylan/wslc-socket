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
	ace := "(A;;GA;;;" + tu.User.Sid.String() + ")"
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
