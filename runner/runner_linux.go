package runner

import (
	"errors"
	"fmt"
	"os/exec"
	"syscall"
	"time"

	"github.com/takoyaki65/dsa-sandbox/pkg/cgroupv2"
)

// CgroupConfig configures the cgroup for a command. Zero limits are disabled.
type CgroupConfig struct {
	// Parent must be writable and have the requested controllers enabled for its children.
	Parent string
	// MemoryMax sets memory.max in bytes.
	MemoryMax int64
	// PIDsMax sets pids.max, which counts all threads including each process's main thread.
	PIDsMax int
}

// Runner starts commands with cgroup v2 limits.
type Runner struct {
	Cgroup CgroupConfig
}

// Run starts an unstarted cmd, waits for it, and cleans up its cgroup.
// For limited commands, a zero WaitDelay defaults to one second during Run.
// If a descendant holds an I/O pipe open after a successful exit, Run may
// return exec.ErrWaitDelay.
func (r Runner) Run(cmd *exec.Cmd) (runErr error) {
	config := r.Cgroup
	if config.MemoryMax < 0 || config.PIDsMax < 0 {
		return errors.New("resource limits must be non-negative")
	}
	if config.MemoryMax == 0 && config.PIDsMax == 0 {
		return cmd.Run()
	}
	group, err := cgroupv2.Create(config.Parent)
	if err != nil {
		return err
	}
	defer func() {
		if err := group.Close(); err != nil {
			runErr = errors.Join(runErr, fmt.Errorf("clean up cgroup: %w", err))
		}
	}()
	if config.MemoryMax > 0 {
		if err := group.SetMemoryMax(cgroupv2.Limit{Value: uint64(config.MemoryMax)}); err != nil {
			return err
		}
	}
	if config.PIDsMax > 0 {
		if err := group.SetPIDsMax(cgroupv2.Limit{Value: uint64(config.PIDsMax)}); err != nil {
			return err
		}
	}
	return runInCgroup(cmd, group.FD())
}

func runInCgroup(cmd *exec.Cmd, groupFD int) error {
	sysProcAttr, waitDelay := cmd.SysProcAttr, cmd.WaitDelay
	defer func() {
		cmd.SysProcAttr, cmd.WaitDelay = sysProcAttr, waitDelay
	}()

	// Start inside the cgroup so the child is limited before it can execute.
	attr := syscall.SysProcAttr{}
	if sysProcAttr != nil {
		attr = *sysProcAttr
	}
	attr.UseCgroupFD, attr.CgroupFD = true, groupFD
	cmd.SysProcAttr = &attr
	if cmd.WaitDelay == 0 {
		cmd.WaitDelay = time.Second
	}
	return cmd.Run()
}
