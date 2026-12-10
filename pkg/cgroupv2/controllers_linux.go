package cgroupv2

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

// Limit is the configured upper bound on a resource in this cgroup.
// Unlimited represents "max" and takes precedence over Value.
// Ancestor cgroups can impose stricter limits.
type Limit struct {
	Value     uint64
	Unlimited bool
}

// SetMemoryMax writes the hard memory limit in bytes to memory.max.
func (g *Group) SetMemoryMax(limit Limit) error {
	return g.writeLimit(memoryMaxControl, limit)
}

// MemoryMax reads the configured hard memory limit in bytes from memory.max.
func (g *Group) MemoryMax() (Limit, error) {
	return g.readLimit(memoryMaxControl)
}

// SetPIDsMax writes the limit on the number of threads to pids.max.
// The pids controller counts each thread, including a process's main thread.
func (g *Group) SetPIDsMax(limit Limit) error {
	return g.writeLimit(pidsMaxControl, limit)
}

// PIDsMax reads the configured thread limit from pids.max.
func (g *Group) PIDsMax() (Limit, error) {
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

// PIDsCurrent reads the number of threads in the group and its descendants from pids.current.
func (g *Group) PIDsCurrent() (uint64, error) {
	return g.readUsage("pids.current")
}

func (g *Group) writeLimit(name string, limit Limit) error {
	if limit.Unlimited {
		return g.writeControl(name, "max")
	}
	return g.writeControl(name, strconv.FormatUint(limit.Value, 10))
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
	file, err := g.openControl(name, os.O_RDONLY)
	if err != nil {
		return "", err
	}
	defer file.Close()
	value, err := io.ReadAll(file)
	return strings.TrimSpace(string(value)), err
}
