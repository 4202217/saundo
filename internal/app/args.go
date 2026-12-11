package app

import "os"

// hasArg reports whether this launch's command line holds name.
func hasArg(name string) bool { return containsArg(os.Args[1:], name) }

// containsArg reports whether args holds name, for both this launch's own
// command line and the one a later instance handed over.
func containsArg(args []string, name string) bool {
	for _, arg := range args {
		if arg == name {
			return true
		}
	}
	return false
}
