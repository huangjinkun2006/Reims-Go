package cli

import (
	"testing"

	"github.com/Nwflower/reims-go/internal/config"
	"github.com/Nwflower/reims-go/internal/dataroot"
	"github.com/Nwflower/reims-go/internal/driver"
	"github.com/Nwflower/reims-go/internal/i18n"
	tea "github.com/charmbracelet/bubbletea"
)

func testTUIModel() *tuiModel {
	m := newTUIModel(nil, &config.Config{}, i18n.EnUS, dataroot.Status{})
	m.ready = true
	m.width, m.height = 80, 24
	return m
}

func press(m *tuiModel, key string) {
	// Simulate the refresh completing, as bubbletea would after running the Cmd.
	m.active = false
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)})
}

func pressSpecial(m *tuiModel, keyType tea.KeyType) {
	m.active = false
	_, _ = m.Update(tea.KeyMsg{Type: keyType})
}

func TestTUITabSwitchByNumber(t *testing.T) {
	m := testTUIModel()
	for i, want := range []tuiTab{tabVM, tabImage, tabRuntime, tabPlugin, tabDoctor} {
		press(m, string(rune('1'+i)))
		if m.tab != want {
			t.Fatalf("key %d: got tab %d want %d", i+1, m.tab, want)
		}
	}
}

func TestTUITabSwitchByTabKey(t *testing.T) {
	m := testTUIModel()
	pressSpecial(m, tea.KeyTab)
	if m.tab != tabImage {
		t.Fatalf("got %d want image tab", m.tab)
	}
	pressSpecial(m, tea.KeyShiftTab)
	if m.tab != tabVM {
		t.Fatalf("got %d want vm tab", m.tab)
	}
}

func TestTUIHelpToggle(t *testing.T) {
	m := testTUIModel()
	press(m, "?")
	if !m.showHelp {
		t.Fatal("help should open")
	}
	// keys are swallowed while help is open
	press(m, "2")
	if m.tab != tabVM {
		t.Fatal("tab should not change while help is open")
	}
	pressSpecial(m, tea.KeyEsc)
	if m.showHelp {
		t.Fatal("help should close on esc")
	}
}

func TestTUIRefreshResetsActive(t *testing.T) {
	m := testTUIModel()
	m.active = true
	_, _ = m.Update(tuiRefreshMsg{vms: []driver.VMInfo{
		{Name: "alpha", State: "running"},
		{Name: "beta", State: "stopped"},
	}})
	if m.active {
		t.Fatal("active should reset after refresh")
	}
	if len(m.vms) != 2 || m.vms[0].Name != "alpha" {
		t.Fatalf("unexpected vms: %+v", m.vms)
	}
}

func TestTUICursorMovement(t *testing.T) {
	m := testTUIModel()
	_, _ = m.Update(tuiRefreshMsg{vms: []driver.VMInfo{
		{Name: "a"}, {Name: "b"}, {Name: "c"},
	}})
	press(m, "j")
	if m.vmCursor != 1 {
		t.Fatalf("cursor %d want 1", m.vmCursor)
	}
	press(m, "k")
	if m.vmCursor != 0 {
		t.Fatalf("cursor %d want 0", m.vmCursor)
	}
	// cannot go below zero
	press(m, "k")
	if m.vmCursor != 0 {
		t.Fatalf("cursor %d want 0", m.vmCursor)
	}
}

func TestTUICursorClampAfterRefresh(t *testing.T) {
	m := testTUIModel()
	_, _ = m.Update(tuiRefreshMsg{vms: []driver.VMInfo{{Name: "a"}, {Name: "b"}, {Name: "c"}}})
	press(m, "j")
	press(m, "j")
	if m.vmCursor != 2 {
		t.Fatalf("cursor %d want 2", m.vmCursor)
	}
	_, _ = m.Update(tuiRefreshMsg{vms: []driver.VMInfo{{Name: "only"}}})
	if m.vmCursor != 0 {
		t.Fatalf("cursor not clamped: %d", m.vmCursor)
	}
}

func TestTUIViewRendersAllTabs(t *testing.T) {
	m := testTUIModel()
	_, _ = m.Update(tuiRefreshMsg{
		vms:      []driver.VMInfo{{Name: "vm1", State: "running", CPUs: 2, Memory: "4G"}},
		images:   []TUIImage{{ID: "x", Name: "Debian", Version: "13", Arch: "x86_64", Size: "1G"}},
		runtimes: []tuiRuntimeRow{{commit: "abc123", kind: "reims-vgpu", active: true, version: "1.0"}},
		plugins:  []tuiPluginRow{{id: "p1", name: "Plugin", version: "1.0", enabled: true, tier: "L1"}},
		doctor:   []string{"  OS  Linux/amd64"},
	})
	for i := range tuiTabNames {
		m.tab = tuiTab(i)
		view := m.View()
		if view == "" {
			t.Fatalf("tab %d rendered empty", i)
		}
		if !containsStr(view, tuiTabNames[i]) {
			t.Fatalf("tab %d view missing title: %s", i, view)
		}
	}
}

func containsStr(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
