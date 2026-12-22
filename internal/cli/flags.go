package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/pflag"
)

func Flags(usage string) *pflag.FlagSet {
	fs := pflag.NewFlagSet("ts-plug", pflag.ContinueOnError)
	fs.SetInterspersed(false)
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Usage:", usage)
		fs.PrintDefaults()
	}
	return fs
}

// Reject old spellings before pflag can read -dir as -d with value "ir"
// or -help as a request for -h. Skip values and leave child arguments alone.
func Parse(fs *pflag.FlagSet, args []string) error {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" || arg == "-" || !strings.HasPrefix(arg, "-") {
			break
		}
		name, _, inline := strings.Cut(arg[1:], "=")
		if long, ok := strings.CutPrefix(name, "-"); ok {
			f := fs.Lookup(long)
			if f == nil {
				break
			}
			if !inline && f.NoOptDefVal == "" {
				i++
			}
			continue
		}
		if len(name) > 1 && (name == "help" || fs.Lookup(name) != nil) {
			return fmt.Errorf("invalid flag -%s, use --%s", name, name)
		}
		if !inline && takesValue(fs, name) {
			i++
		}
	}
	return fs.Parse(args)
}

// In a cluster like -vd, only the last flag can consume the next argument.
// With -vdstate, the rest of the cluster is already the value of -d.
func takesValue(fs *pflag.FlagSet, shorts string) bool {
	for i := 0; i < len(shorts); i++ {
		f := fs.ShorthandLookup(shorts[i : i+1])
		if f == nil {
			return false
		}
		if f.NoOptDefVal == "" {
			return i == len(shorts)-1
		}
	}
	return false
}
