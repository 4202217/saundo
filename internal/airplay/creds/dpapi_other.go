//go:build !windows && !darwin

package creds

import (
	"errors"
	"fmt"
)

func protect([]byte) ([]byte, error) {
	return nil, errors.New("creds: OS secret store is only available on Windows and macOS")
}

func unprotect([]byte) ([]byte, error) {
	// No at-rest key exists on this platform, so the failure is on the key
	// side: fail closed without quarantining whatever file is present.
	return nil, fmt.Errorf("%w: OS secret store is only available on Windows and macOS", errKeyUnavailable)
}
