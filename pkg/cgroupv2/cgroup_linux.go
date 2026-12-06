// Package cgroupv2 creates and manages Linux cgroups with resource limits.
package cgroupv2

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
)

// Config specifies the parent and limits for a new cgroup. Zero limits are disabled.
type Config struct {
	// Parent must be writable and have the requested controllers enabled for its children.
	Parent      string
	MemoryBytes int64
	MaxTasks    int // Counts processes and threads.
}

// HasLimits reports whether any limit is nonzero, including an invalid negative limit.
func (c Config) HasLimits() bool {
	return c.MemoryBytes != 0 || c.MaxTasks != 0
}

// Group owns a cgroup directory and its open file descriptor.
type Group struct {
	directory *os.File
}

// Create creates a child of c.Parent with the requested limits.
// It removes the child if setup fails. The caller must close the returned Group.
func Create(c Config) (_ *Group, createErr error) {
	if c.MemoryBytes < 0 || c.MaxTasks < 0 {
		return nil, errors.New("resource limits must be non-negative")
	}
	if c.Parent == "" {
		return nil, errors.New("create cgroup: parent cgroup is required")
	}

	groupPath, err := os.MkdirTemp(c.Parent, "exec-")
	if err != nil {
		return nil, err
	}
	defer func() {
		if createErr == nil {
			return
		}
		if err := removeCgroup(groupPath); err != nil {
			createErr = errors.Join(createErr, fmt.Errorf("clean up cgroup: %w", err))
		}
	}()

	if c.MemoryBytes > 0 {
		if err := writeControl(groupPath, "memory.max", strconv.FormatInt(c.MemoryBytes, 10)); err != nil {
			return nil, err
		}
	}
	if c.MaxTasks > 0 {
		if err := writeControl(groupPath, "pids.max", strconv.Itoa(c.MaxTasks)); err != nil {
			return nil, err
		}
	}
	directory, err := os.Open(groupPath)
	if err != nil {
		return nil, err
	}
	return &Group{directory: directory}, nil
}

// FD returns the borrowed cgroup descriptor for starting a process in the group.
// It is valid until Close is called.
func (g *Group) FD() int {
	return int(g.directory.Fd())
}

// Close releases the descriptor and removes the cgroup, killing remaining processes if needed.
func (g *Group) Close() error {
	return errors.Join(g.directory.Close(), removeCgroup(g.directory.Name()))
}

func writeControl(group, name, value string) error {
	file, err := os.OpenFile(filepath.Join(group, name), os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	defer file.Close()
	_, err = io.WriteString(file, value)
	return err
}

func removeCgroup(path string) error {
	err := os.Remove(path)
	if !errors.Is(err, syscall.EBUSY) {
		return err
	}
	// The cgroup may still contain processes.
	if err := writeControl(path, "cgroup.kill", "1"); err != nil {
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
