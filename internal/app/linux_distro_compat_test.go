package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLinuxOVMFFirmwarePairs(t *testing.T) {
	// Probe shouldn't panic and should only return a pair when both files exist.
	code, vars := linuxOVMFFirmware()
	if code == "" && vars != "" {
		t.Fatalf("vars without code: %q %q", code, vars)
	}
	if code != "" && vars == "" {
		t.Fatalf("code without vars: %q %q", code, vars)
	}
	if code != "" {
		if _, err := os.Stat(code); err != nil {
			t.Fatalf("missing code %q: %v", code, err)
		}
		if _, err := os.Stat(vars); err != nil {
			t.Fatalf("missing vars %q: %v", vars, err)
		}
		if filepath.Dir(code) != filepath.Dir(vars) {
			t.Fatalf("mismatched dirs: %q vs %q", code, vars)
		}
	}
}

func TestLinuxBridgeHelperCandidates(t *testing.T) {
	if len(linuxBridgeHelperCandidates()) < 4 {
		t.Fatal("expected multi-distro helper candidates")
	}
	for _, p := range linuxBridgeHelperCandidates() {
		if !strings.HasSuffix(p, "qemu-bridge-helper") {
			t.Fatalf("unexpected candidate %q", p)
		}
	}
	arg := linuxBridgeNetdevArg("br0")
	if !strings.HasPrefix(arg, "bridge,id=net0,br=br0") {
		t.Fatalf("unexpected netdev arg %q", arg)
	}
}
