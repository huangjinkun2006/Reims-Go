package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/Nwflower/reims-go/internal/config"
	"github.com/Nwflower/reims-go/internal/runtime"
	tea "github.com/charmbracelet/bubbletea"
)

func (m *tuiModel) viewRuntime() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("运行时") + dimStyle.Render(fmt.Sprintf("  (%d)", len(m.runtimes))))
	b.WriteString("\n\n")
	if len(m.runtimes) == 0 {
		b.WriteString(dimStyle.Render("未安装任何运行时。按 n 从远端安装。"))
		return b.String()
	}
	b.WriteString(fmt.Sprintf("%-3s %-9s %-14s %-24s %s\n", "", "激活", "类型", "Commit", "版本"))
	for i, rt := range m.runtimes {
		mark := "  "
		if i == m.rtCursor {
			mark = selStyle.Render("▶ ")
		}
		active := " "
		if rt.active {
			active = okStyle.Render("*")
		}
		line := fmt.Sprintf("%s%-9s %-14s %-24s %s", mark, active, rt.kind, truncate(rt.commit, 24), rt.version)
		if i == m.rtCursor {
			line = selStyle.Render(line)
		}
		b.WriteString(line + "\n")
	}
	b.WriteString("\n")
	b.WriteString(dimStyle.Render("u 启用   n 安装   d 移除   r 刷新"))
	return b.String()
}

func (m *tuiModel) handleRuntimeKey(k string) (tea.Model, tea.Cmd) {
	switch k {
	case "down", "j":
		if m.rtCursor < len(m.runtimes)-1 {
			m.rtCursor++
		}
	case "up", "k":
		if m.rtCursor > 0 {
			m.rtCursor--
		}
	case "r":
		return m, m.refreshCmd()
	case "u":
		rt := m.currentRuntime()
		if rt == nil || rt.active {
			return m, nil
		}
		commit := rt.commit
		return m, m.run("启用运行时 "+truncate(commit, 10), func() error {
			return activateRuntime(context.Background(), m.cfg, m.loc, commit)
		})
	case "d":
		rt := m.currentRuntime()
		if rt == nil {
			return m, nil
		}
		commit := rt.commit
		return m, m.run("移除运行时 "+truncate(commit, 10), func() error {
			_, err := runtime.Remove(m.cfg, commit)
			return err
		})
	case "n":
		m.inputFor = "install-runtime"
		m.input.Placeholder = "远端 commit（留空用默认源版本）"
		m.input.SetValue("")
		m.input.Focus()
		return m, textinputBlink
	}
	return m, nil
}

func (m *tuiModel) currentRuntime() *tuiRuntimeRow {
	if m.rtCursor < 0 || m.rtCursor >= len(m.runtimes) {
		return nil
	}
	return &m.runtimes[m.rtCursor]
}

func loadTuiRuntimes(cfg *config.Config) ([]tuiRuntimeRow, error) {
	list, err := runtime.List(cfg)
	if err != nil {
		return nil, err
	}
	rows := make([]tuiRuntimeRow, 0, len(list))
	for _, item := range list {
		if item.BundledWith != "" {
			continue
		}
		kind := item.Kind
		if kind == "" {
			kind = item.Manifest.EffectiveKind()
		}
		rows = append(rows, tuiRuntimeRow{
			commit: item.Commit, kind: kind, active: item.Active,
			version: item.Manifest.QemuVersion, dir: item.Dir,
		})
	}
	return rows, nil
}
