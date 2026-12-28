package plugin

import (
	"reflect"
	"testing"
)

func TestLinuxDeclarativeRelax(t *testing.T) {
	if !LinuxDeclarativeRelax(TierL1, []string{"settings:write"}) {
		t.Fatal("L1 declarative plugin should be relaxed on Linux")
	}
	if LinuxDeclarativeRelax(TierL3, nil) {
		t.Fatal("L3 native sidecar must not be relaxed")
	}
	if LinuxDeclarativeRelax(TierL4, nil) {
		t.Fatal("L4 native sidecar must not be relaxed")
	}
	if LinuxDeclarativeRelax(TierL1, []string{"process:spawn"}) {
		t.Fatal("process:* plugin must not be relaxed")
	}
}

func TestLinuxRelaxedPlatforms(t *testing.T) {
	got := LinuxRelaxedPlatforms([]string{"windows-x64"})
	want := []string{"windows-x64", "linux-x64"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
	// Already declares Linux: no-op.
	if got := LinuxRelaxedPlatforms([]string{"windows-x64", "linux-x64"}); len(got) != 2 {
		t.Fatalf("unexpected %v", got)
	}
}
