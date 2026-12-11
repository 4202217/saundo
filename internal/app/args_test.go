package app

import "testing"

// TestContainsArg pins the flag lookup the second-instance handler and the
// first-instance guard share: an exact argument only, since the build script
// hands the running app the same string.
func TestContainsArg(t *testing.T) {
	cases := []struct {
		args []string
		want bool
	}{
		{[]string{"--quit"}, true},
		{[]string{"--tray", "--quit"}, true},
		{[]string{"--quit=1"}, false},
		{[]string{"--quitting"}, false},
		{[]string{"--tray"}, false},
		{nil, false},
	}
	for _, c := range cases {
		if got := containsArg(c.args, "--quit"); got != c.want {
			t.Fatalf("containsArg(%q, --quit) = %v, want %v", c.args, got, c.want)
		}
	}
}
