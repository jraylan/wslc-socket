package api

import (
	"encoding/csv"
	"strings"
)

// mountArg builds a --mount value. wslc reads it as one CSV record, so a comma
// or a quote in a path has to be quoted; otherwise the rest of the path would
// be taken for more fields, such as another source.
func mountArg(typ, source, target string, readOnly bool) string {
	fields := []string{"type=" + typ, "source=" + source, "target=" + target}
	if readOnly {
		fields = append(fields, "readonly")
	}
	var b strings.Builder
	w := csv.NewWriter(&b)
	_ = w.Write(fields) // a strings.Builder doesn't fail
	w.Flush()
	return strings.TrimSuffix(b.String(), "\n")
}

// shellJoin turns an argument list into a POSIX shell command that runs
// exactly those arguments. --health-cmd only takes a shell command.
func shellJoin(args []string) string {
	quoted := make([]string, len(args))
	for i, arg := range args {
		quoted[i] = shellQuote(arg)
	}
	return strings.Join(quoted, " ")
}

func shellQuote(s string) string {
	plain := func(r rune) bool {
		return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("_-+./:,@%=", r)
	}
	if s != "" && strings.TrimLeftFunc(s, plain) == "" {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
