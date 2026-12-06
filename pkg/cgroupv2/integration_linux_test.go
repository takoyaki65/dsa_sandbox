package cgroupv2_test

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/takoyaki65/dsa-sandbox/pkg/cgroupv2"
)

func TestGroupLimits(t *testing.T) {
	const memoryBytes = 16 << 20
	const maxTasks = 1
	group, err := cgroupv2.Create(cgroupParent(t))
	if errors.Is(err, syscall.EROFS) || errors.Is(err, fs.ErrPermission) {
		cgroupUnavailable(t, "%v", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := group.Close(); err != nil {
			t.Errorf("close test cgroup: %v", err)
		}
	})

	for _, test := range []struct {
		control string
		set     func(cgroupv2.Limit) error
		read    func() (cgroupv2.Limit, error)
		want    uint64
	}{
		{
			control: "memory.max",
			set:     group.SetMemoryLimit,
			read:    group.MemoryLimit,
			want:    memoryBytes,
		},
		{
			control: "pids.max",
			set:     group.SetTaskLimit,
			read:    group.TaskLimit,
			want:    maxTasks,
		},
	} {
		t.Run(test.control, func(t *testing.T) {
			unlimited := cgroupv2.Limit{Unlimited: true}
			if got, err := test.read(); err != nil || got != unlimited {
				t.Fatalf("initial limit = %+v, %v, want %+v", got, err, unlimited)
			}
			finite := cgroupv2.Limit{Value: test.want}
			if err := test.set(finite); err != nil {
				t.Fatal(err)
			}
			// Check the kernel's setting independently of the public read method.
			path := fmt.Sprintf("/proc/self/fd/%d/%s", group.FD(), test.control)
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if got, want := strings.TrimSpace(string(data)), fmt.Sprint(test.want); got != want {
				t.Errorf("%s = %q, want %q", test.control, got, want)
			}
			if got, err := test.read(); err != nil || got != finite {
				t.Errorf("limit = %+v, %v, want %+v", got, err, finite)
			}
			for _, want := range []cgroupv2.Limit{{}, unlimited} {
				if err := test.set(want); err != nil {
					t.Fatal(err)
				}
				if got, err := test.read(); err != nil || got != want {
					t.Errorf("limit = %+v, %v, want %+v", got, err, want)
				}
			}
		})
	}
}

func cgroupParent(t *testing.T) string {
	t.Helper()
	const root = "/sys/fs/cgroup"
	const parentEnv = "DSA_TEST_CGROUP_PARENT"
	parent, configured := os.LookupEnv(parentEnv)
	if !configured {
		parent = root
	}
	parent = filepath.Clean(parent)
	relative, err := filepath.Rel(root, parent)
	if err != nil || !filepath.IsLocal(relative) {
		t.Fatalf("%s must be an absolute path at or below %s, got %q", parentEnv, root, parent)
	}
	controllers, err := os.ReadFile(filepath.Join(parent, "cgroup.subtree_control"))
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrPermission) {
		cgroupUnavailable(t, "read enabled controllers: %v", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	enabled := strings.Fields(string(controllers))
	if !slices.Contains(enabled, "memory") || !slices.Contains(enabled, "pids") {
		cgroupUnavailable(t, "%s must enable memory and pids for its children", parent)
	}
	return parent
}

func cgroupUnavailable(t *testing.T, format string, args ...any) {
	t.Helper()
	if os.Getenv("DSA_REQUIRE_CGROUP_TESTS") == "1" {
		t.Fatalf(format, args...)
	}
	t.Skipf("%s (try just test-docker)", fmt.Sprintf(format, args...))
}
