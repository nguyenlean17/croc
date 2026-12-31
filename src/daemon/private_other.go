//go:build !windows

package daemon

import "os"

// CreateTemp creates the file with mode 0600 before applying the umask.
func privateTemp(dir, prefix string) (*os.File, error) {
	return os.CreateTemp(dir, prefix+"*.tmp")
}
