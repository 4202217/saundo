// Command check-commits validates the commit message against the record the
// next agent session reads. The body is the durable part: a session that
// cannot see the work needs what ran, what pinned the change, what a device
// showed, and which document moved.
//
// Usage:
//
//	go run ./scripts/check-commits            # the tip commit
//	go run ./scripts/check-commits BASE..HEAD # every commit in a range
//
// The subject is `<area>: <what is now true>`, where area is a package or a
// layer. The body must carry a `Checks:` line. Merge commits are skipped: they
// record a branch, not a change. No length cap is enforced: the repository
// never set one, and a gate the history does not follow is noise.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
)

// areas are the package names and layers a subject may name. A new area is a
// deliberate addition here, the same way a dependency joins check-arch's
// allowlist; otherwise a typo would mint a new layer.
var areas = []string{
	"alac", "app", "arch", "audio", "build", "capture", "comments", "creds",
	"crypto", "darwin", "device", "discovery", "docs", "engine", "io", "landing",
	"lamp", "nowplaying", "ptp", "receivers", "sender", "settings", "site", "verify",
}

var subjectPattern = regexp.MustCompile(`^([a-z][a-z0-9-]*): \S`)

func main() {
	rangeArg := "HEAD"
	if len(os.Args) > 1 {
		rangeArg = os.Args[1]
	}
	if err := run(".", rangeArg); err != nil {
		fmt.Fprintln(os.Stderr, "check-commits:", err)
		os.Exit(1)
	}
}

func run(dir, rangeArg string) error {
	args := []string{"log", "--no-merges", "--format=%H%x1f%s%x1f%b%x1e"}
	if !strings.Contains(rangeArg, "..") {
		args = append(args, "-1")
	}
	args = append(args, rangeArg)
	log, err := git(dir, args...)
	if err != nil {
		return err
	}
	commits := strings.Split(strings.TrimSuffix(log, "\x1e"), "\x1e")
	checked := 0
	var violations []string
	for _, rec := range commits {
		rec = strings.TrimPrefix(rec, "\n")
		if strings.TrimSpace(rec) == "" {
			continue
		}
		fields := strings.SplitN(rec, "\x1f", 3)
		if len(fields) != 3 {
			return fmt.Errorf("unreadable commit record %q", rec)
		}
		checked++
		sha, subject, body := fields[0], fields[1], fields[2]
		for _, v := range checkMessage(subject, body) {
			violations = append(violations, fmt.Sprintf("%s %s", short(sha), v))
		}
	}
	if len(violations) > 0 {
		return fmt.Errorf("commit messages do not record the work:\n  %s", strings.Join(violations, "\n  "))
	}
	fmt.Printf("check-commits: %d commit(s) record their checks\n", checked)
	return nil
}

// checkMessage reports what a commit message is missing. It judges shape only:
// the subject names a known area, and the body carries the Checks line.
func checkMessage(subject, body string) []string {
	var out []string
	m := subjectPattern.FindStringSubmatch(subject)
	if m == nil {
		out = append(out, fmt.Sprintf("subject %q is not `<area>: <what is now true>`", subject))
	} else if !knownArea(m[1]) {
		out = append(out, fmt.Sprintf("subject area %q is not a known package or layer (%s)", m[1], strings.Join(areas, ", ")))
	}
	if !hasChecks(body) {
		out = append(out, fmt.Sprintf("subject %q has no `Checks:` line", subject))
	}
	return out
}

func knownArea(area string) bool {
	for _, a := range areas {
		if a == area {
			return true
		}
	}
	return false
}

// hasChecks reports whether any line of the body starts with Checks:. A
// wrapped continuation line is part of the same field.
func hasChecks(body string) bool {
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(line, "Checks:") {
			return true
		}
	}
	return false
}

func short(sha string) string {
	if len(sha) > 7 {
		return sha[:7]
	}
	return sha
}

func git(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %v: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return string(out), nil
}
