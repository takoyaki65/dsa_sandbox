package cgroupv2_test

import (
	"errors"
	"io/fs"
	"os"
	"testing"

	"github.com/takoyaki65/dsa-sandbox/pkg/cgroupv2"
)

func TestCreateCleansUpAfterSetupFailure(t *testing.T) {
	// A regular directory lacks the control files created by cgroupfs.
	parent := t.TempDir()
	config := cgroupv2.Config{
		Parent:      parent,
		MemoryBytes: 1,
	}
	group, err := cgroupv2.Create(config)
	if group != nil {
		t.Cleanup(func() { _ = group.Close() })
		t.Error("Create returned a group after setup failed")
	}
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("Create returned %v, want a missing control file error", err)
	}
	entries, err := os.ReadDir(parent)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("Create left entries under the parent after setup failed: %v", entries)
	}
}
