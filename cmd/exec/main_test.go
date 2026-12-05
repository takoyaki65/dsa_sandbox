package main

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestExecUnlimited(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "exec")
	if output, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("build exec: %v\n%s", err, output)
	}

	const input = "hello\n"
	cmd := exec.Command(binary, "cat")
	cmd.Stdin = strings.NewReader(input)
	output, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	if string(output) != input {
		t.Errorf("stdout = %q, want %q", output, input)
	}
}
