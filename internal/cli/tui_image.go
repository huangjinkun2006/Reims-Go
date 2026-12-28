package cli

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

func (m *tuiModel) viewImage() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("镜像 / 安装器") + dimStyle.Render(fmt.Sprintf("  (%d)", len(m.images))))
	b.WriteString("\n\n")
	if len(m.images) == 0 {
		b.WriteString(dimStyle.Render("内置镜像目录不可用。"))
		return b.String()
	}
	b.WriteString(fmt.Sprintf("%-3s %-34s %-12s %-10s %-10s %s\n", "", "名称", "版本", "架构", "大小", "状态"))
	for i, im := range m.images {
		mark := "  "
		if i == m.imgCursor {
			mark = selStyle.Render("▶ ")
		}
		state := dimStyle.Render("未下载")
		if im.Cached {
			state = okStyle.Render("✓ 已缓存")
		} else if strings.HasSuffix(im.Path, ".part") {
			state = okStyle.Render("… 部分")
		}
		line := fmt.Sprintf("%s%-34s %-12s %-10s %-10s %s", mark,
			truncate(im.Name, 34), truncate(im.Version, 12), im.Arch, im.Size, state)
		if i == m.imgCursor {
			line = selStyle.Render(line)
		}
		b.WriteString(line + "\n")
	}
	if m.active && m.dlMsg != "" {
		pct := m.dlPct
		if pct < 0 {
			pct = 0
		}
		b.WriteString(fmt.Sprintf("\n下载 %d%%  %s\n", pct, m.dlMsg))
	}
	b.WriteString("\n")
	b.WriteString(dimStyle.Render("Enter 下载   d 删除缓存   n 用镜像新建 VM   r 刷新"))
	return b.String()
}

func (m *tuiModel) currentImage() *TUIImage {
	if m.imgCursor < 0 || m.imgCursor >= len(m.images) {
		return nil
	}
	return &m.images[m.imgCursor]
}

func (m *tuiModel) handleImageKey(k string) (tea.Model, tea.Cmd) {
	switch k {
	case "down", "j":
		if m.imgCursor < len(m.images)-1 {
			m.imgCursor++
		}
	case "up", "k":
		if m.imgCursor > 0 {
			m.imgCursor--
		}
	case "r":
		return m, m.refreshCmd()
	case "enter":
		im := m.currentImage()
		if im == nil {
			return m, nil
		}
		if im.Cached {
			m.status = im.Name + " 已在本地缓存"
			return m, nil
		}
		id, name := im.ID, im.Name
		return m, m.run("下载 "+name, func() error {
			h := hooks()
			if h.DownloadImage == nil {
				return fmt.Errorf("此构建不支持从 TUI 下载镜像")
			}
			return h.DownloadImage(m.cfg.DataRoot, id, func(pct int, msg string) {
				if m.program != nil {
					m.program.Send(tuiProgressMsg{pct: pct, msg: msg})
				}
			})
		})
	case "d":
		im := m.currentImage()
		if im == nil {
			return m, nil
		}
		id, name := im.ID, im.Name
		return m, m.run("删除缓存 "+name, func() error {
			h := hooks()
			if h.DeleteImage == nil {
				return fmt.Errorf("此构建不支持从 TUI 删除镜像")
			}
			return h.DeleteImage(m.cfg.DataRoot, id)
		})
	case "n":
		im := m.currentImage()
		if im == nil {
			return m, nil
		}
		m.inputFor = "create-vm-from-image:" + im.ID
		m.input.Placeholder = "新 VM 名称"
		m.input.SetValue("")
		m.input.Focus()
		return m, textinputBlink
	}
	return m, nil
}
