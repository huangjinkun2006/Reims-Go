package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/Nwflower/reims-go/internal/config"
	"github.com/Nwflower/reims-go/internal/dataroot"
	"github.com/Nwflower/reims-go/internal/host"
	hostsvc "github.com/Nwflower/reims-go/internal/service/host"
)

func loadTuiDoctor(ctx context.Context, cfg *config.Config, root dataroot.Status) ([]string, error) {
	snap := hostsvc.InspectDoctor(ctx, cfg, root, nativeVirtualizationStatus)
	rep := snap.Host
	var lines []string
	add := func(k, v string) {
		if v != "" {
			lines = append(lines, fmt.Sprintf("  %-22s %s", k, v))
		}
	}
	add("系统", rep.OS+"/"+rep.Arch)
	if rep.PhysicalCores > 0 {
		add("CPU", fmt.Sprintf("%d 核 / %d 线程", rep.PhysicalCores, rep.LogicalCPUs))
	}
	if rep.TotalRAMGB > 0 {
		add("内存", fmt.Sprintf("%.1f GB", rep.TotalRAMGB))
	}
	if rep.Capabilities.Provider == host.ProviderKVM {
		add("KVM", string(rep.KVM))
	} else {
		add("虚拟化", string(rep.Capabilities.Provider))
	}
	if rep.FreeDiskGB > 0 {
		add("可用磁盘", fmt.Sprintf("%.0f GB", rep.FreeDiskGB))
	}
	if snap.ActiveRuntime != nil {
		add("活动运行时", snap.ActiveRuntime.Commit)
	}
	add("数据目录", root.Dir)
	if root.ReadOnly {
		add("目录状态", "只读")
	}
	var gpus []string
	for _, g := range rep.GPUs {
		gpus = append(gpus, g.Name)
	}
	if len(gpus) > 0 {
		add("GPU", strings.Join(gpus, ", "))
	}
	if len(lines) == 0 {
		lines = append(lines, "  （未获取到诊断信息）")
	}
	return lines, nil
}

func (m *tuiModel) viewDoctor() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("宿主诊断"))
	b.WriteString("\n\n")
	for _, line := range m.doctorLines {
		b.WriteString(line + "\n")
	}
	b.WriteString("\n")
	b.WriteString(dimStyle.Render("r 重新检测"))
	return b.String()
}
