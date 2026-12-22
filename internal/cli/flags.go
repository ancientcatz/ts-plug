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

// Parse accepts the single-dash names used by the original Go flag sets.
// Stop at the first operand so child arguments pass through unchanged.
func Parse(fs *pflag.FlagSet, args []string) error {
	args = append([]string(nil), args...)
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" || arg == "-" || !strings.HasPrefix(arg, "-") {
			break
		}
		name, _, inline := strings.Cut(strings.TrimPrefix(arg, "-"), "=")
		if strings.HasPrefix(name, "-") {
			name = name[1:]
		} else if name != "h" {
			args[i] = "-" + arg
		}
		f := fs.Lookup(name)
		if f == nil {
			break
		}
		if !inline && f.NoOptDefVal == "" {
			i++
		}
	}
	return fs.Parse(args)
}
