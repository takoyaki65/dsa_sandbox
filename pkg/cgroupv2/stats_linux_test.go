package cgroupv2

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

func TestGroupReadsLimits(t *testing.T) {
	group := groupWithControls(t, map[string]string{
		"memory.max": "max\n",
		"pids.max":   "0\n",
	})
	if limit, err := group.MemoryMax(); err != nil || limit != (Limit{Unlimited: true}) {
		t.Errorf("MemoryMax = %+v, %v, want unlimited", limit, err)
	}
	if limit, err := group.PIDsMax(); err != nil || limit != (Limit{}) {
		t.Errorf("PIDsMax = %+v, %v, want a finite limit of zero", limit, err)
	}
}

func TestGroupReadsUsage(t *testing.T) {
	group := groupWithControls(t, map[string]string{
		"memory.current": "4096\n",
		"memory.peak":    "8192\n",
		"pids.current":   "3\n",
	})
	if usage, err := group.MemoryCurrent(); err != nil || usage != 4096 {
		t.Errorf("MemoryCurrent = %d, %v, want 4096", usage, err)
	}
	if peak, err := group.MemoryPeak(); err != nil || peak != 8192 {
		t.Errorf("MemoryPeak = %d, %v, want 8192", peak, err)
	}
	if pids, err := group.PIDsCurrent(); err != nil || pids != 3 {
		t.Errorf("PIDsCurrent = %d, %v, want 3", pids, err)
	}
	path := filepath.Join(group.directory.Name(), "pids.current")
	if err := os.WriteFile(path, []byte("0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if pids, err := group.PIDsCurrent(); err != nil || pids != 0 {
		t.Errorf("PIDsCurrent after the update = %d, %v, want 0", pids, err)
	}
}

func TestGroupReadErrors(t *testing.T) {
	group := groupWithControls(t, map[string]string{"memory.current": "max\n"})
	if _, err := group.MemoryCurrent(); !errors.Is(err, strconv.ErrSyntax) {
		t.Errorf("MemoryCurrent returned %v, want a parse error", err)
	}
	if _, err := group.MemoryPeak(); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("MemoryPeak returned %v, want a missing control file error", err)
	}
	if _, err := group.PIDsMax(); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("PIDsMax returned %v, want a missing control file error", err)
	}
}

func groupWithControls(t *testing.T, controls map[string]string) *Group {
	t.Helper()
	path := t.TempDir()
	for name, value := range controls {
		if err := os.WriteFile(filepath.Join(path, name), []byte(value), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	directory, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := directory.Close(); err != nil {
			t.Errorf("close test directory: %v", err)
		}
	})
	return &Group{directory: directory}
}
