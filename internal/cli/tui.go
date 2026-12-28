package cli

// Full-screen terminal UI for reims-go. Entered with `reims-go tui`.
// It reuses the same internal packages as the CLI commands (no GUI/WebKit),
// so VM state, runtimes, plugins and hosts all come from one source of truth.

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/Nwflower/reims-go/internal/config"
	"github.com/Nwflower/reims-go/internal/dataroot"
	"github.com/Nwflower/reims-go/internal/driver"
	"github.com/Nwflower/reims-go/internal/i18n"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

var textinputBlink = textinput.Blink

type tuiTab int

const (
	tabVM tuiTab = iota
	tabImage
	tabRuntime
	tabPlugin
	tabDoctor
)

var tuiTabNames = []string{"虚拟机", "镜像", "运行时", "插件", "诊断"}

// tuiModel is the single bubbletea model. Each tab owns a slice of rows plus
// its own cursor; operations run as tea.Cmd so the UI never blocks.
type tuiModel struct {
	ctx  context.Context
	cfg  *config.Config
	loc  i18n.Locale
	root dataroot.Status

	ready   bool
	width   int
	height  int
	program *tea.Program

	tab      tuiTab
	showHelp bool

	spinner  spinner.Model
	input    textinput.Model
	inputFor string // "" | "create-vm" | "set" | "create-plugin"
	active   bool   // an operation is running
	status   string
	errMsg   string

	// vm tab
	vms        []driver.VMInfo
	vmCursor   int
	vmSelected map[string]bool

	// image tab
	images    []TUIImage
	imgCursor int
	dlPct     int
	dlMsg     string

	// runtime tab
	runtimes []tuiRuntimeRow
	rtCursor int

	// plugin tab
	plugins    []tuiPluginRow
	plugCursor int

	// doctor tab
	doctorLines []string
}

type tuiRuntimeRow struct {
	commit  string
	kind    string
	active  bool
	version string
	dir     string
}

type tuiPluginRow struct {
	id      string
	name    string
	version string
	state   string
	enabled bool
	tier    string
}

// ---- messages -------------------------------------------------------------

type tuiRefreshMsg struct {
	err      error
	vms      []driver.VMInfo
	images   []TUIImage
	runtimes []tuiRuntimeRow
	plugins  []tuiPluginRow
	doctor   []string
}
type tuiDoneMsg struct {
	err    error
	notice string
}
type tuiProgressMsg struct {
	pct int
	msg string
}
type tuiInputDoneMsg struct{ value string }

// ---- entry ----------------------------------------------------------------

func runTUI(cfg *config.Config, loc i18n.Locale, root dataroot.Status) error {
	m := newTUIModel(context.Background(), cfg, loc, root)
	p := tea.NewProgram(m, tea.WithAltScreen(), tea.WithMouseCellMotion())
	m.program = p
	_, err := p.Run()
	return err
}

func newTUIModel(ctx context.Context, cfg *config.Config, loc i18n.Locale, root dataroot.Status) *tuiModel {
	sp := spinner.New()
	sp.Spinner = spinner.Dot
	in := textinput.New()
	in.CharLimit = 120
	return &tuiModel{ctx: ctx, cfg: cfg, loc: loc, root: root, spinner: sp, input: in}
}

func (m *tuiModel) Init() tea.Cmd {
	return tea.Batch(m.spinner.Tick, m.refreshCmd())
}

// ---- update ---------------------------------------------------------------

func (m *tuiModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.ready = true
		return m, nil

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd

	case tuiRefreshMsg:
		m.active = false
		if msg.err != nil {
			m.errMsg = msg.err.Error()
		} else {
			m.errMsg = ""
			m.vms = msg.vms
			m.images = msg.images
			m.runtimes = msg.runtimes
			m.plugins = msg.plugins
			m.doctorLines = msg.doctor
			// keep cursors in range after data changed
			if m.vmCursor >= len(m.vms) {
				m.vmCursor = maxInt(0, len(m.vms)-1)
			}
			if m.imgCursor >= len(m.images) {
				m.imgCursor = maxInt(0, len(m.images)-1)
			}
			if m.rtCursor >= len(m.runtimes) {
				m.rtCursor = maxInt(0, len(m.runtimes)-1)
			}
			if m.plugCursor >= len(m.plugins) {
				m.plugCursor = maxInt(0, len(m.plugins)-1)
			}
		}
		return m, nil

	case tuiDoneMsg:
		m.active = false
		if msg.err != nil {
			m.errMsg = msg.err.Error()
		} else {
			m.errMsg = ""
			if msg.notice != "" {
				m.status = msg.notice
			}
		}
		return m, m.refreshCmd()

	case tuiProgressMsg:
		m.dlPct, m.dlMsg = msg.pct, msg.msg
		return m, nil

	case tuiInputDoneMsg:
		v := strings.TrimSpace(msg.value)
		kind := m.inputFor
		m.inputFor = ""
		m.input.Blur()
		m.input.SetValue("")
		if v == "" {
			return m, nil
		}
		return m, m.applyInput(kind, v)

	case tea.KeyMsg:
		if m.inputFor != "" {
			switch msg.String() {
			case "enter":
				return m, func() tea.Msg { return tuiInputDoneMsg{m.input.Value()} }
			case "esc":
				m.inputFor, m.input = "", textinput.New()
				m.input.Blur()
				return m, nil
			}
			var cmd tea.Cmd
			m.input, cmd = m.input.Update(msg)
			return m, cmd
		}
		return m.handleKey(msg)
	}
	return m, nil
}

func (m *tuiModel) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	k := msg.String()
	switch k {
	case "q", "ctrl+c":
		return m, tea.Quit
	case "?":
		m.showHelp = !m.showHelp
		return m, nil
	case "esc":
		if m.showHelp {
			m.showHelp = false
		}
		return m, nil
	}
	if m.showHelp {
		return m, nil
	}
	if m.active {
		return m, nil
	}

	// tab switching: number keys and Ctrl+left/right
	if v, err := strconv.Atoi(k); err == nil && v >= 1 && v <= len(tuiTabNames) {
		m.tab = tuiTab(v - 1)
		return m, m.refreshCmd()
	}
	switch k {
	case "tab", "ctrl+right":
		m.tab = (m.tab + 1) % tuiTab(len(tuiTabNames))
		return m, m.refreshCmd()
	case "shift+tab", "ctrl+left":
		m.tab = (m.tab + tuiTab(len(tuiTabNames)) - 1) % tuiTab(len(tuiTabNames))
		return m, m.refreshCmd()
	}
	switch m.tab {
	case tabVM:
		return m.handleVMKey(k)
	case tabImage:
		return m.handleImageKey(k)
	case tabRuntime:
		return m.handleRuntimeKey(k)
	case tabPlugin:
		return m.handlePluginKey(k)
	case tabDoctor:
		if k == "r" {
			return m, m.refreshCmd()
		}
	}
	return m, nil
}

// ---- async helpers --------------------------------------------------------

func (m *tuiModel) run(op string, fn func() error) tea.Cmd {
	m.active = true
	m.status = op
	return func() tea.Msg { return tuiDoneMsg{err: fn(), notice: op + " 完成"} }
}

// ---- refresh --------------------------------------------------------------

func (m *tuiModel) refreshCmd() tea.Cmd {
	m.active = true
	m.status = "刷新中…"
	tab := m.tab
	cfg := m.cfg
	ctx := m.ctx
	root := m.root
	return func() tea.Msg {
		msg := tuiRefreshMsg{}
		switch tab {
		case tabVM:
			svc, closeSvc, e := openCLILifecycle(cfg)
			if e != nil {
				msg.err = e
				break
			}
			msg.vms, msg.err = svc.List(ctx)
			closeSvc()
			sort.Slice(msg.vms, func(i, j int) bool { return msg.vms[i].Name < msg.vms[j].Name })
		case tabImage:
			h := hooks()
			if h.ListImages != nil {
				msg.images = h.ListImages(cfg.DataRoot)
			}
		case tabRuntime:
			msg.runtimes, msg.err = loadTuiRuntimes(cfg)
		case tabPlugin:
			msg.plugins, msg.err = loadTuiPlugins(cfg)
		case tabDoctor:
			msg.doctor, msg.err = loadTuiDoctor(ctx, cfg, root)
		}
		return msg
	}
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// ---- view -----------------------------------------------------------------

var (
	titleStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("205"))
	tabStyle   = lipgloss.NewStyle().Padding(0, 1)
	tabOn      = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("16")).Background(lipgloss.Color("205")).Padding(0, 1)
	headerBox  = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("238")).Padding(0, 1)
	statusBox  = lipgloss.NewStyle().Foreground(lipgloss.Color("245"))
	errStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("196"))
	okStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("42"))
	dimStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
	selStyle   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("205"))
)

func (m *tuiModel) View() string {
	if !m.ready {
		return "初始化中…\n"
	}
	var b strings.Builder
	b.WriteString(m.viewHeader())
	b.WriteString("\n")
	b.WriteString(m.viewBody())
	b.WriteString("\n")
	b.WriteString(m.viewFooter())
	return b.String()
}

func (m *tuiModel) viewHeader() string {
	var tabs []string
	for i, name := range tuiTabNames {
		label := fmt.Sprintf("%d %s", i+1, name)
		if tuiTab(i) == m.tab {
			tabs = append(tabs, tabOn.Render(label))
		} else {
			tabs = append(tabs, tabStyle.Render(dimStyle.Render(label)))
		}
	}
	line := strings.Join(tabs, " ")
	if m.active {
		line += "  " + m.spinner.View()
	}
	return headerBox.Width(maxInt(0, m.width-2)).Render(titleStyle.Render("Reims-Go") + "  " + line)
}

func (m *tuiModel) viewFooter() string {
	keys := "↑↓ 选择   Enter 操作   r 刷新   Tab 切换   ? 帮助   q 退出"
	if m.errMsg != "" {
		return errStyle.Render("错误: "+m.errMsg) + "\n" + statusBox.Render(keys)
	}
	if m.status != "" {
		return statusBox.Render(m.status) + "\n" + statusBox.Render(keys)
	}
	return statusBox.Render(keys)
}

func (m *tuiModel) viewBody() string {
	if m.showHelp {
		return m.viewHelp()
	}
	inner := m.tabView()
	// reserve the last two lines for footer
	h := maxInt(3, m.height-5)
	lines := strings.Split(inner, "\n")
	if len(lines) < h {
		lines = append(lines, make([]string, h-len(lines))...)
	}
	return strings.Join(lines[:h], "\n")
}

func (m *tuiModel) viewHelp() string {
	return strings.Join([]string{
		titleStyle.Render("快捷键"),
		"",
		"  1-5 / Tab / Shift+Tab   切换页面",
		"  ↑ / ↓ / j / k           移动光标",
		"  Enter                   对当前项执行操作",
		"  n                        新建（VM / 运行时安装）",
		"  d                        删除（VM / 镜像缓存 / 运行时 / 插件）",
		"  s                        启动 / 停止当前 VM",
		"  p                        挂起 / 恢复当前 VM",
		"  e                        设置当前 VM（CPU / 内存 / GPU / 挂载 ISO）",
		"  u                        启用 / 切换（运行时 / 插件）",
		"  r                        刷新当前页面",
		"  Esc                      取消输入 / 关闭帮助",
		"  q / Ctrl+C               退出 TUI",
		"",
		dimStyle.Render("按 ? 或 Esc 返回"),
	}, "\n")
}

func (m *tuiModel) tabView() string {
	switch m.tab {
	case tabVM:
		return m.viewVM()
	case tabImage:
		return m.viewImage()
	case tabRuntime:
		return m.viewRuntime()
	case tabPlugin:
		return m.viewPlugin()
	case tabDoctor:
		return m.viewDoctor()
	}
	return ""
}
