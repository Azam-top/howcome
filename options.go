//go:build linux && (amd64 || arm64)

package main

import (
	"errors"
	"fmt"
	"strings"
)

const usage = `Usage: howcome [options] [--] command [argument...]

Runs a command and, if it fails, reports what the error message left out.

  -a, --all            also list the other failures that were seen
      --json           write the report as JSON
  -o, --output FILE    write the report to FILE instead of standard error
  -h, --help           show this help
      --version        show the version

The exit status is that of the command, 125 if howcome itself fails, 126 if
the command cannot be started and 127 if it is not found.
`

type options struct {
	all, json, help, version bool
	output                   string
	command                  []string
}

// parseOptions reads options up to the first word that is not one, so that
// the command's own options need no "--". The flag package is not used
// because it accepts -all for --all, which would then have to stay.
func parseOptions(args []string) (options, error) {
	var o options
	for len(args) > 0 {
		arg := args[0]
		if arg == "--" {
			args = args[1:]
			break
		}
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			break
		}
		args = args[1:]
		name, value, hasValue := strings.Cut(arg, "=")
		switch {
		case arg == "-a" || arg == "--all":
			o.all = true
		case arg == "--json":
			o.json = true
		case arg == "-h" || arg == "--help":
			o.help = true
			return o, nil
		case arg == "--version":
			o.version = true
			return o, nil
		case arg == "-o" || arg == "--output":
			if len(args) == 0 {
				return o, fmt.Errorf("%s needs a file name", arg)
			}
			o.output, args = args[0], args[1:]
		case name == "--output" && hasValue:
			o.output = value
		default:
			return o, fmt.Errorf("unknown option %q", arg)
		}
	}
	if len(args) == 0 {
		return o, errors.New("no command given")
	}
	o.command = args
	return o, nil
}
