package cgroupv2_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/takoyaki65/dsa-sandbox/pkg/cgroupv2"
)

func TestCreateFailsWhenParentDoesNotExist(t *testing.T) {
	parent := t.TempDir()
	group, err := cgroupv2.Create(filepath.Join(parent, "missing"))
	if group != nil {
		t.Cleanup(func() { _ = group.Close() })
		t.Error("Create returned a group with a missing parent")
	}
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("Create returned %v, want a missing parent error", err)
	}
	entries, err := os.ReadDir(parent)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("Create created entries for the missing parent: %v", entries)
	}
}
