// Package cgroupv2 creates and manages Linux cgroups with resource limits.
package cgroupv2

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

const (
	cgroup2SuperMagic = 0x63677270
	memoryMaxControl  = "memory.max"
	pidsMaxControl    = "pids.max"
)

// Group owns a cgroup directory at the path assigned by Create and its open file descriptor.
type Group struct {
	directory *os.File
}

// Create creates a new cgroup directly under an existing, writable cgroup v2 parent.
// The caller must close the returned Group.
func Create(parent string) (*Group, error) {
	if parent == "" {
		return nil, errors.New("create cgroup: parent cgroup is required")
	}
	var fsInfo syscall.Statfs_t
	if err := syscall.Statfs(parent, &fsInfo); err != nil {
		return nil, &os.PathError{
			Op:   "statfs",
			Path: parent,
			Err:  err,
		}
	}
	if fsInfo.Type != cgroup2SuperMagic {
		return nil, fmt.Errorf("create cgroup: expected a cgroup v2 parent at %q", parent)
	}

	groupPath, err := os.MkdirTemp(parent, "exec-")
	if err != nil {
		return nil, err
	}
	directory, err := os.Open(groupPath)
	if err != nil {
		if cleanupErr := os.Remove(groupPath); cleanupErr != nil {
			err = errors.Join(err, fmt.Errorf("clean up cgroup: %w", cleanupErr))
		}
		return nil, err
	}
	return &Group{directory: directory}, nil
}

// FD returns the borrowed cgroup descriptor for starting a process in the group.
// It is valid until Close is called.
func (g *Group) FD() int {
	return int(g.directory.Fd())
}

// Close removes the cgroup and releases the descriptor, killing remaining
// processes if needed. The group must be a leaf cgroup.
func (g *Group) Close() error {
	return errors.Join(g.removeCgroup(), g.directory.Close())
}

func (g *Group) openControl(name string, flags int) (*os.File, error) {
	conn, err := g.directory.SyscallConn()
	if err != nil {
		return nil, err
	}
	var fd int
	var openErr error
	// Keep the group descriptor valid while opening the control file relative to it.
	if err := conn.Control(func(dirFD uintptr) {
		fd, openErr = syscall.Openat(int(dirFD), name, flags|syscall.O_CLOEXEC, 0)
	}); err != nil {
		return nil, err
	}
	path := filepath.Join(g.directory.Name(), name)
	if openErr != nil {
		return nil, &os.PathError{
			Op:   "open",
			Path: path,
			Err:  openErr,
		}
	}
	return os.NewFile(uintptr(fd), path), nil
}

func (g *Group) writeControl(name, value string) error {
	file, err := g.openControl(name, os.O_WRONLY)
	if err != nil {
		return err
	}
	defer file.Close()
	_, err = file.WriteString(value)
	return err
}

func (g *Group) removeCgroup() error {
	path := g.directory.Name()
	err := os.Remove(path)
	if !errors.Is(err, syscall.EBUSY) {
		return err
	}
	// The cgroup may still contain processes.
	if err := g.writeControl("cgroup.kill", "1"); err != nil {
		return err
	}
	deadline := time.Now().Add(time.Second)
	for {
		err := os.Remove(path)
		if !errors.Is(err, syscall.EBUSY) || time.Now().After(deadline) {
			return err
		}
		time.Sleep(10 * time.Millisecond)
	}
}
