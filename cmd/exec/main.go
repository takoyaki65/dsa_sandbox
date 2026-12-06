package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"syscall"

	"github.com/takoyaki65/dsa-sandbox/pkg/cgroupv2"
	"github.com/takoyaki65/dsa-sandbox/runner"
)

func main() {
	var config cgroupv2.Config
	flag.StringVar(&config.Parent, "cgroup", "/sys/fs/cgroup", "parent cgroup for limited commands")
	flag.Int64Var(&config.MemoryBytes, "memory", 0, "memory limit in bytes (0 disables the limit)")
	flag.IntVar(&config.MaxTasks, "pids", 0, "process and thread limit (0 disables the limit)")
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
	r := runner.Runner{Cgroup: config}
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
