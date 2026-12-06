package runner

import (
	"errors"
	"fmt"
	"os/exec"
	"syscall"
	"time"

	"github.com/takoyaki65/dsa-sandbox/pkg/cgroupv2"
)

// Runner starts commands with cgroup v2 limits. Zero limits are disabled.
type Runner struct {
	Cgroup cgroupv2.Config
}

// Run starts an unstarted cmd, waits for it, and cleans up its cgroup.
// For limited commands, a zero WaitDelay defaults to one second during Run.
// If a descendant holds an I/O pipe open after a successful exit, Run may
// return exec.ErrWaitDelay.
func (r Runner) Run(cmd *exec.Cmd) (runErr error) {
	if r.Cgroup.MemoryBytes == 0 && r.Cgroup.MaxTasks == 0 {
		return cmd.Run()
	}
	group, err := cgroupv2.Create(r.Cgroup)
	if err != nil {
		return err
	}
	defer func() {
		if err := group.Close(); err != nil {
			runErr = errors.Join(runErr, fmt.Errorf("clean up cgroup: %w", err))
		}
	}()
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
