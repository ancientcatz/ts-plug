package cli

import (
	"slices"
	"testing"

	"github.com/spf13/pflag"
)

func TestMixedFlags(t *testing.T) {
	for _, args := range [][]string{
		{"-vd", "-hostname", "--hostname", "web"},
		{"-vd-hostname", "-nweb"},
		{"-v", "-d=-hostname", "-n=web"},
		{"-v", "--dir", "-hostname", "--hostname=web", "--"},
	} {
		fs := Flags("test")
		verbose := fs.BoolP("verbose", "v", false, "")
		dir := fs.StringP("dir", "d", "", "")
		host := fs.StringP("hostname", "n", "", "")
		child := []string{"server", "-hostname", "test", "-v"}
		if err := Parse(fs, append(args, child...)); err != nil {
			t.Fatal(err)
		}
		if !*verbose || *dir != "-hostname" || *host != "web" || !slices.Equal(fs.Args(), child) {
			t.Errorf("%q: verbose=%v dir=%q hostname=%q args=%q", args, *verbose, *dir, *host, fs.Args())
		}
	}
}

func TestRejectSingleDashNames(t *testing.T) {
	fs := Flags("test")
	fs.StringP("dir", "d", "", "")
	fs.StringP("hostname", "n", "", "")
	for _, arg := range []string{"-help", "-dir", "-dir=state", "-hostname"} {
		if err := Parse(fs, []string{arg}); err == nil || err == pflag.ErrHelp {
			t.Errorf("%s: expected an invalid flag error, got %v", arg, err)
		}
	}
}
