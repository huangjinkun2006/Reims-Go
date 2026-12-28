package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLinuxVMExtraCDArgsBusSelection(t *testing.T) {
	iso := filepath.Join(t.TempDir(), "extra.iso")
	if err := os.WriteFile(iso, []byte("iso"), 0o644); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		vmName     string
		conf       linuxVMConfig
		wantNotBus string // bus occupied by cd0/disk
	}{
		{"win7", linuxVMConfig{ExtraISO: iso, Installed: true, DiskController: "ide"}, "ide.0"},
		{"testvm", linuxVMConfig{ExtraISO: iso, Installed: true, DiskController: "ide"}, "ide.2"},
		{"win7", linuxVMConfig{ExtraISO: iso, ISO: iso, Installed: false, DiskController: "ide"}, "ide.1"},
		{"testvm", linuxVMConfig{ExtraISO: iso, ISO: iso, Installed: false, DiskController: "ide"}, "ide.0"},
	}
	for _, tc := range cases {
		t.Run(tc.vmName+"-installed="+map[bool]string{true: "y", false: "n"}[tc.conf.Installed], func(t *testing.T) {
			args := linuxVMExtraCDArgs(tc.vmName, tc.conf)
			joined := strings.Join(args, " ")
			if !strings.Contains(joined, "-device ide-cd,bus=ide.") {
				t.Fatalf("no ide-cd device: %q", joined)
			}
			if strings.Contains(joined, "unit=1") {
				t.Fatalf("unit=1 is unsupported on q35 IDE: %q", joined)
			}
			// Must not collide with the cd0/disk bus.
			idx := strings.Index(joined, "bus=")
			bus := strings.Split(strings.Split(joined[idx+4:], ",")[0], " ")[0]
			if bus == tc.wantNotBus {
				t.Fatalf("extra ISO collided with %s: %q", bus, joined)
			}
		})
	}
}
