package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"syscall"

	"github.com/takoyaki65/dsa-sandbox/runner"
)

func main() {
	var r runner.Runner
	flag.StringVar(&r.CgroupParent, "cgroup", "/sys/fs/cgroup", "parent cgroup for limited commands")
	flag.Int64Var(&r.MemoryBytes, "memory", 0, "memory limit in bytes (0 disables the limit)")
	flag.IntVar(&r.MaxProcesses, "pids", 0, "process and thread limit (0 disables the limit)")
	flag.Int64Var(&r.StackBytes, "stack", 0, "process stack limit in bytes via RLIMIT_STACK (0 keeps the inherited limit).\nRequires util-linux prlimit in PATH and a writable cgroup v2 parent for positive values.")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: exec [options] <command> [args...]")
		flag.PrintDefaults()
	}
	flag.Parse()
	args := flag.Args()
	if len(args) == 0 {
		flag.Usage()
		os.Exit(2)
	}

	cmd := exec.Command(args[0], args[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := r.Run(cmd); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			if err != exitErr {
				fmt.Fprintln(os.Stderr, err)
			}
			if status, ok := exitErr.Sys().(syscall.WaitStatus); ok && status.Signaled() {
				os.Exit(128 + int(status.Signal()))
			}
			os.Exit(exitErr.ExitCode())
		}
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
