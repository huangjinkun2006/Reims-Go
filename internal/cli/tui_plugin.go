package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/Nwflower/reims-go/internal/config"
	"github.com/Nwflower/reims-go/internal/i18n"
	runtimesvc "github.com/Nwflower/reims-go/internal/service/runtime"
	tea "github.com/charmbracelet/bubbletea"
)

func loadTuiPlugins(cfg *config.Config) ([]tuiPluginRow, error) {
	mgr, _, err := openCLIPluginManager(cfg, false)
	if err != nil {
		return nil, err
	}
	defer mgr.Close()
	infos := mgr.LocalizePluginInfos(mgr.Registry().ListVisible())
	rows := make([]tuiPluginRow, 0, len(infos))
	for _, p := range infos {
		name := p.Name.Get(string(i18n.EffectiveLocale(cfg.Locale)))
		if name == "" {
			name = p.ID
		}
		tier := strings.TrimPrefix(strings.ToUpper(string(p.Tier)), "TIER")
		rows = append(rows, tuiPluginRow{
			id: p.ID, name: name, version: p.Version,
			state: string(p.State), enabled: p.Enabled, tier: tier,
		})
	}
	return rows, nil
}

func (m *tuiModel) viewPlugin() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("插件") + dimStyle.Render(fmt.Sprintf("  (%d)", len(m.plugins))))
	b.WriteString("\n\n")
	if len(m.plugins) == 0 {
		b.WriteString(dimStyle.Render("暂无插件。"))
		return b.String()
	}
	b.WriteString(fmt.Sprintf("%-3s %-30s %-22s %-12s %-10s %s\n", "", "名称", "ID", "等级", "版本", "状态"))
	for i, p := range m.plugins {
		mark := "  "
		if i == m.plugCursor {
			mark = selStyle.Render("▶ ")
		}
		state := dimStyle.Render("禁用")
		if p.enabled {
			state = okStyle.Render("启用")
		}
		line := fmt.Sprintf("%s%-30s %-22s %-12s %-10s %s", mark,
			truncate(p.name, 30), truncate(p.id, 22), p.tier, truncate(p.version, 10), state)
		if i == m.plugCursor {
			line = selStyle.Render(line)
		}
		b.WriteString(line + "\n")
	}
	b.WriteString("\n")
	b.WriteString(dimStyle.Render("u 启用/禁用   n 安装   d 移除   r 刷新"))
	return b.String()
}

func (m *tuiModel) currentPlugin() *tuiPluginRow {
	if m.plugCursor < 0 || m.plugCursor >= len(m.plugins) {
		return nil
	}
	return &m.plugins[m.plugCursor]
}

func (m *tuiModel) handlePluginKey(k string) (tea.Model, tea.Cmd) {
	switch k {
	case "down", "j":
		if m.plugCursor < len(m.plugins)-1 {
			m.plugCursor++
		}
	case "up", "k":
		if m.plugCursor > 0 {
			m.plugCursor--
		}
	case "r":
		return m, m.refreshCmd()
	case "u":
		p := m.currentPlugin()
		if p == nil {
			return m, nil
		}
		id, enable := p.id, !p.enabled
		verb := "启用"
		if !enable {
			verb = "禁用"
		}
		return m, m.run(verb+"插件 "+id, func() error {
			mgr, _, err := openCLIPluginManager(m.cfg, false)
			if err != nil {
				return err
			}
			defer mgr.Close()
			ctx := context.Background()
			if enable {
				return mgr.Enable(ctx, id, false)
			}
			return mgr.Disable(ctx, id)
		})
	case "d":
		p := m.currentPlugin()
		if p == nil {
			return m, nil
		}
		id := p.id
		return m, m.run("移除插件 "+id, func() error {
			mgr, _, err := openCLIPluginManager(m.cfg, false)
			if err != nil {
				return err
			}
			defer mgr.Close()
			return mgr.Remove(context.Background(), id, false)
		})
	case "n":
		m.inputFor = "install-plugin"
		m.input.Placeholder = "市场插件 ID 或本地 .zip 路径"
		m.input.SetValue("")
		m.input.Focus()
		return m, textinputBlink
	}
	return m, nil
}

// applyTUIExtraInput covers prompts owned by the image/runtime/plugin tabs.
func (m *tuiModel) applyTUIExtraInput(kind, value string) tea.Cmd {
	switch {
	case strings.HasPrefix(kind, "create-vm-from-image:"):
		id := strings.TrimPrefix(kind, "create-vm-from-image:")
		return m.run("新建 "+value, func() error {
			h := hooks()
			if h.CreateVM == nil {
				return fmt.Errorf("此构建不支持从 TUI 新建虚拟机")
			}
			return h.CreateVM(m.cfg.DataRoot, value, id, "", "", 2, 2048, 20)
		})
	case kind == "install-runtime":
		commit := strings.TrimSpace(value)
		return m.run("安装运行时", func() error {
			_, err := runtimesvc.New(nil).FetchAndInstall(context.Background(), m.cfg, commit, false, runtimesvc.FetchOptions{
				Activate: func(ctx context.Context, cfg *config.Config, c string) (string, error) {
					return c, activateRuntime(ctx, cfg, m.loc, c)
				},
			})
			return err
		})
	case kind == "install-plugin":
		target := strings.TrimSpace(value)
		return m.run("安装插件 "+target, func() error {
			return pluginInstall(context.Background(), m.cfg, m.loc, []string{target})
		})
	}
	return nil
}
