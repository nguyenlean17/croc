//go:build !windows

package daemon

import (
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/sys/unix"
)

func detach(cmd *exec.Cmd)          { cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }
func lockStore(file *os.File) error { return unix.Flock(int(file.Fd()), unix.LOCK_EX|unix.LOCK_NB) }
func enableScreen() (func(), error) { return func() {}, nil }
