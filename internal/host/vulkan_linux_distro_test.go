//go:build linux

package host

import (
	"strings"
	"testing"
)

func TestLinuxVulkanICDDirs(t *testing.T) {
	dirs := LinuxVulkanICDDirs()
	joined := strings.Join(dirs, "\n")
	for _, want := range []string{"/usr/share/vulkan/icd.d", "/usr/lib64/vulkan/icd.d"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing %q in %s", want, joined)
		}
	}
	// dedup
	seen := map[string]bool{}
	for _, d := range dirs {
		if seen[d] {
			t.Fatalf("duplicate dir %q", d)
		}
		seen[d] = true
	}
}
