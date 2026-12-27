package wslc

import (
	"slices"
	"strings"
	"syscall"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/jraylan/wslc-socket/internal/fakewslc"
)

var hostileArgs = []string{
	"a b", "web --force", `"`, `a" --env X=1 "b`, `web" "other`, `\`, `C:\with space\`, `\"`, `a\" b\\`, "",
	"\t", "a\nb", "a\r\nb", "it's", "%PATH%", "^&|<>()!", "$(id) `id`", "ação 日本 🎄", "  padded  ", "*?[x]", "'a' \"b\"",
}

// One argument must arrive as exactly one argument, whatever it contains.
func TestArgumentsReachWslcUnchanged(t *testing.T) {
	bin, rec := fakewslc.Install(t, fakewslc.Fake{})
	w := NewWSLContainer(bin)

	if _, err := w.ContainerCreate("web", "alpine", hostileArgs); err != nil {
		t.Fatal(err)
	}
	if got := rec.Last()[5:]; !slices.Equal(got, hostileArgs) {
		t.Errorf("buildCmd:\n got %q\nwant %q", got, hostileArgs)
	}
	for how, run := range map[string]func() error{
		"Command":        func() error { return w.Command(hostileArgs...).Run() },
		"CommandContext": func() error { return w.CommandContext(t.Context(), hostileArgs...).Run() },
	} {
		if err := run(); err != nil {
			t.Fatal(err)
		}
		if got := rec.Last(); !slices.Equal(got, hostileArgs) {
			t.Errorf("%s:\n got %q\nwant %q", how, got, hostileArgs)
		}
	}
	for _, name := range hostileArgs {
		if _, err := w.ContainerRemove(name, false); err != nil {
			t.Fatal(err)
		}
		if got, want := rec.Last(), []string{"container", "rm", name}; !slices.Equal(got, want) {
			t.Errorf("rm: got %q, want %q", got, want)
		}
	}
}

// The command line os/exec builds must split back into the same arguments by
// Windows' own rules, which are the ones wslc.exe follows.
func FuzzCommandLineRoundTrip(f *testing.F) {
	for i, arg := range hostileArgs {
		f.Add(arg, hostileArgs[len(hostileArgs)-1-i])
	}
	f.Fuzz(func(t *testing.T, a, b string) {
		a, b = strings.ToValidUTF8(a, ""), strings.ToValidUTF8(b, "")
		if strings.ContainsRune(a+b, 0) {
			t.Skip("os/exec refuses NUL bytes")
		}
		want := []string{"wslc.exe", a, b, "end"}
		var line []string
		for _, arg := range want {
			line = append(line, syscall.EscapeArg(arg))
		}
		got, err := windows.DecomposeCommandLine(strings.Join(line, " "))
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("got %q, %v; want %q", got, err, want)
		}
	})
}

func TestCheckBinaryRefusesBatchFiles(t *testing.T) {
	for path, ok := range map[string]bool{
		"wslc.exe": true, `C:\Program Files\WSL\wslc.exe`: true, "wslc": true, `C:\x.cmd\wslc.exe`: true,
		"wslc.cmd": false, `C:\tools\WSLC.BAT`: false, "wslc.cmd.": false, "wslc.bat ": false,
	} {
		if err := CheckBinary(path); (err == nil) != ok {
			t.Errorf("CheckBinary(%q) = %v, want ok = %v", path, err, ok)
		}
	}
}
