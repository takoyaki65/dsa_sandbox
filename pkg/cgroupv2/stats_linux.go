package cgroupv2

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// Limit is the configured upper bound on a resource in this cgroup.
// Value is zero when Unlimited is true.
// Ancestor cgroups can impose stricter limits.
type Limit struct {
	Value     uint64
	Unlimited bool
}

// MemoryLimit reads the configured memory limit in bytes while the group is open.
func (g *Group) MemoryLimit() (Limit, error) {
	return g.readLimit(memoryMaxControl)
}

// TaskLimit reads the configured limit on processes and threads while the group is open.
func (g *Group) TaskLimit() (Limit, error) {
	return g.readLimit(pidsMaxControl)
}

// MemoryCurrent reads current memory usage in bytes while the group is open.
func (g *Group) MemoryCurrent() (uint64, error) {
	return g.readUsage("memory.current")
}

// MemoryPeak reads peak memory usage in bytes while the group is open.
// It returns a missing file error if the kernel does not expose memory.peak.
func (g *Group) MemoryPeak() (uint64, error) {
	return g.readUsage("memory.peak")
}

// TasksCurrent reads the current number of processes and threads while the group is open.
func (g *Group) TasksCurrent() (uint64, error) {
	return g.readUsage("pids.current")
}

func (g *Group) readLimit(name string) (Limit, error) {
	value, err := g.readControl(name)
	if err != nil {
		return Limit{}, err
	}
	if value == "max" {
		return Limit{Unlimited: true}, nil
	}
	limit, err := parseControlValue(name, value)
	return Limit{Value: limit}, err
}

func (g *Group) readUsage(name string) (uint64, error) {
	value, err := g.readControl(name)
	if err != nil {
		return 0, err
	}
	return parseControlValue(name, value)
}

func parseControlValue(name, value string) (uint64, error) {
	number, err := strconv.ParseUint(value, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("parse %s: %w", name, err)
	}
	return number, nil
}

func (g *Group) readControl(name string) (string, error) {
	conn, err := g.directory.SyscallConn()
	if err != nil {
		return "", err
	}
	var fd int
	var openErr error
	// Keep the group descriptor valid while opening the control file relative to it.
	if err := conn.Control(func(dirFD uintptr) {
		fd, openErr = syscall.Openat(int(dirFD), name, syscall.O_RDONLY|syscall.O_CLOEXEC, 0)
	}); err != nil {
		return "", err
	}
	path := filepath.Join(g.directory.Name(), name)
	if openErr != nil {
		return "", &os.PathError{
			Op:   "open",
			Path: path,
			Err:  openErr,
		}
	}
	file := os.NewFile(uintptr(fd), path)
	defer file.Close()
	value, err := io.ReadAll(file)
	return strings.TrimSpace(string(value)), err
}
