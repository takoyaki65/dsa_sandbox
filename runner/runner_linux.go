package runner

import (
	"os/exec"

	"github.com/takoyaki65/dsa-sandbox/pkg/cgroupv2"
)

// Runner starts commands with cgroup v2 limits. Zero limits are disabled.
type Runner struct {
	// CgroupParent is required when a limit is set. It must be writable and
	// have the requested controllers enabled for its children.
	CgroupParent string
	MemoryBytes  int64
	MaxProcesses int // Counts processes and threads.
}

// Run starts an unstarted cmd, waits for it, and cleans up its cgroup.
// For limited commands, a zero WaitDelay defaults to one second during Run.
// If a descendant holds an I/O pipe open after a successful exit, Run may
// return exec.ErrWaitDelay.
func (r Runner) Run(cmd *exec.Cmd) error {
	config := cgroupv2.Config{
		Parent:      r.CgroupParent,
		MemoryBytes: r.MemoryBytes,
		MaxTasks:    r.MaxProcesses,
	}
	return config.Run(cmd)
}
