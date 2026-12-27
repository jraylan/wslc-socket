package wslc

import (
	"fmt"
	"path/filepath"
	"strings"
)

// CheckBinary refuses batch files as the wslc binary. They run through cmd.exe,
// which has its own quoting rules: a "&" or a quote in any argument, and those
// come from API clients, would start another command.
func CheckBinary(path string) error {
	// Windows ignores trailing dots and spaces in file names.
	switch strings.ToLower(filepath.Ext(strings.TrimRight(path, ". "))) {
	case ".bat", ".cmd":
		return fmt.Errorf("%s is a batch file, which can't be given arguments safely; use an .exe", path)
	}
	return nil
}
