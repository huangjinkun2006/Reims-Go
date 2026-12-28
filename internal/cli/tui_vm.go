package cli

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/Nwflower/reims-go/internal/driver"
	tea "github.com/charmbracelet/bubbletea"
)

func (m *tuiModel) viewVM() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("虚拟机") + dimStyle.Render(fmt.Sprintf("  (%d)", len(m.vms))))
	b.WriteString("\n\n")
	if len(m.vms) == 0 {
		b.WriteString(dimStyle.Render("暂无虚拟机。按 n 新建一个。"))
		return b.String()
	}
	b.WriteString(fmt.Sprintf("%-3s %-22s %-14s %-10s %-12s %s\n", "", "名称", "状态", "CPU/内存", "磁盘", "客户机"))
	for i, vm := range m.vms {
		mark := "  "
		if i == m.vmCursor {
			mark = selStyle.Render("▶ ")
		}
		state := vm.State
		switch state {
		case "running":
			state = okStyle.Render("● running")
		case "stopped":
			state = dimStyle.Render("○ stopped")
		case "broken", "driver_unavailable":
			state = errStyle.Render("× " + state)
		}
		spec := ""
		if vm.CPUs > 0 {
			spec = fmt.Sprintf("%dC/%s", vm.CPUs, vm.Memory)
		}
		disk := vm.DiskSummary
		if disk == "" {
			disk = "-"
		}
		guest := ""
		if vm.GuestOS != nil {
			guest = vm.GuestOS.Family
		}
		if guest == "" {
			guest = vm.DriverID
		}
		line := fmt.Sprintf("%s%-22s %-14s %-10s %-12s %s",
			mark, truncate(vm.Name, 22), state, truncate(spec, 10), truncate(disk, 12), guest)
		if i == m.vmCursor {
			line = selStyle.Render(line)
		}
		b.WriteString(line + "\n")
	}
	b.WriteString("\n")
	b.WriteString(dimStyle.Render("s 启动/停止   p 挂起/恢复   e 设置   n 新建   d 删除"))
	return b.String()
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

func (m *tuiModel) currentVM() *driver.VMInfo {
	if m.vmCursor < 0 || m.vmCursor >= len(m.vms) {
		return nil
	}
	return &m.vms[m.vmCursor]
}

func (m *tuiModel) handleVMKey(k string) (tea.Model, tea.Cmd) {
	switch k {
	case "down", "j":
		if m.vmCursor < len(m.vms)-1 {
			m.vmCursor++
		}
	case "up", "k":
		if m.vmCursor > 0 {
			m.vmCursor--
		}
	case "r":
		return m, m.refreshCmd()
	case "s":
		vm := m.currentVM()
		if vm == nil {
			return m, nil
		}
		if vm.State == "running" {
			return m, m.run("停止 "+vm.Name, func() error {
				return stopVM(m.ctx, m.cfg, "", vm.Name, false)
			})
		}
		return m, m.run("启动 "+vm.Name, func() error {
			return startVMWithWait(m.ctx, m.cfg, vm.DriverID, vm.Name, false, false, false)
		})
	case "p":
		vm := m.currentVM()
		if vm == nil {
			return m, nil
		}
		if vm.State == "running" {
			return m, m.run("挂起 "+vm.Name, func() error {
				return suspendVM(m.ctx, m.cfg, "", vm.Name)
			})
		}
		return m, m.run("恢复 "+vm.Name, func() error {
			return resumeVM(m.ctx, m.cfg, "", vm.Name, false, false)
		})
	case "d":
		vm := m.currentVM()
		if vm == nil {
			return m, nil
		}
		name := vm.Name
		return m, m.run("删除 "+name, func() error {
			return deleteVM(m.ctx, m.cfg, vm.DriverID, name, false)
		})
	case "n":
		m.inputFor = "create-vm"
		m.input.Placeholder = "VM 名称（字母/数字/._-）"
		m.input.SetValue("")
		m.input.Focus()
		return m, textinputBlink
	case "e":
		vm := m.currentVM()
		if vm == nil {
			return m, nil
		}
		m.inputFor = "set:" + vm.Name
		m.input.Placeholder = "cpus=4 memory=8G gpu=auto  (可只填一项)"
		m.input.SetValue("")
		m.input.Focus()
		return m, textinputBlink
	}
	return m, nil
}

// applyInput handles inline text prompts.
func (m *tuiModel) applyInput(kind, value string) tea.Cmd {
	switch {
	case kind == "create-vm":
		// Accept "name" or "name image-id". When no image is given, prefer the
		// first cached catalog image so creation works out of the box.
		parts := strings.Fields(value)
		name := parts[0]
		imageID := ""
		if len(parts) > 1 {
			imageID = parts[1]
		}
		return m.run("新建 "+name, func() error {
			h := hooks()
			if h.CreateVM == nil {
				return fmt.Errorf("此构建不支持从 TUI 新建虚拟机")
			}
			if imageID == "" {
				for _, im := range h.ListImages(m.cfg.DataRoot) {
					if im.Cached {
						imageID = im.ID
						break
					}
				}
			}
			if imageID == "" {
				return fmt.Errorf("没有可用的镜像，请先在「镜像」页下载一个，或用「名称 镜像ID」格式指定")
			}
			return h.CreateVM(m.cfg.DataRoot, name, imageID, "", "", 2, 2048, 20)
		})
	case strings.HasPrefix(kind, "create-vm-from-image:"), kind == "install-runtime", kind == "install-plugin":
		return m.applyTUIExtraInput(kind, value)
	case strings.HasPrefix(kind, "set:"):
		name := strings.TrimPrefix(kind, "set:")
		changes := map[string]any{}
		for _, field := range strings.Fields(value) {
			kv := strings.SplitN(field, "=", 2)
			if len(kv) != 2 {
				continue
			}
			switch kv[0] {
			case "cpus":
				if n, err := strconv.Atoi(kv[1]); err == nil {
					changes["cpus"] = n
				}
			case "memory", "memory_mib":
				changes["memory"] = kv[1]
			case "gpu":
				changes["gpu"] = kv[1]
			case "iso":
				changes["iso"] = kv[1]
			case "disk-controller":
				changes["disk_controller"] = kv[1]
			case "resolution":
				changes["resolution"] = kv[1]
			}
		}
		if len(changes) == 0 {
			return func() tea.Msg { return tuiDoneMsg{err: fmt.Errorf("未识别的设置项")} }
		}
		return m.run("设置 "+name, func() error {
			return setVM(m.ctx, m.cfg, "", name, changes, true)
		})
	}
	return nil
}
