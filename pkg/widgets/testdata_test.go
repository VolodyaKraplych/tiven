package widgets

import (
	"fmt"

	"github.com/VolodyaKraplych/tiven/pkg/core"
)

// buildDemoTableData provides deterministic test fixture rows for widget tests and benchmarks.
func buildDemoTableData() ([]TableColumn, []TableRow) {
	cols := []TableColumn{
		{Title: "ID", Width: 56, MinWidth: 48, Align: AlignRight, Sortable: true, Monospace: true},
		{Title: "Module", Width: 230, MinWidth: 110, Align: AlignLeft, Sortable: true},
		{Title: "Category", Width: 112, MinWidth: 80, Align: AlignLeft, Sortable: true, IsBadge: true},
		{Title: "Memory", Width: 96, MinWidth: 72, Align: AlignRight, Sortable: true, Monospace: true},
		{Title: "Frame", Width: 96, MinWidth: 72, Align: AlignRight, Sortable: true, Monospace: true},
		{Title: "Status", Width: 110, MinWidth: 76, Align: AlignLeft, Sortable: true},
	}
	mods := []struct {
		name  string
		cat   string
		col   uint32
		memMB float64
		ms    float64
		stat  string
	}{
		{"wayland-shm-tiles", "CPU Core", core.ResolveTheme(nil).Info, 18.4, 0.12, "Active"},
		{"wayland-egl-sdf", "GPU Core", core.ResolveTheme(nil).Success, 83.2, 0.91, "Active"},
		{"freetype-harfbuzz", "Fonts", core.ResolveTheme(nil).Warning, 4.1, 0.04, "Cached"},
		{"svg-sdf-paths", "Vector", core.ResolveTheme(nil).Danger, 1.8, 0.03, "Cached"},
		{"wl-data-device", "Wayland", core.ResolveTheme(nil).Accent, 0.6, 0.01, "Idle"},
	}
	rows := make([]TableRow, 250)
	for i := range 250 {
		m := mods[i%len(mods)]
		mem := m.memMB + float64((i*7)%31)*0.3
		ms := m.ms + float64((i*13)%19)*0.03
		rows[i] = TableRow{
			ID:         i + 1,
			Cells:      []string{fmt.Sprintf("#%03d", i+1), fmt.Sprintf("%s-%02d", m.name, i/len(mods)+1), m.cat, fmt.Sprintf("%.1f MB", mem), fmt.Sprintf("%.2f ms", ms), m.stat},
			Numeric:    []float64{float64(i + 1), 0, 0, mem, ms, 0},
			HasNumeric: []bool{true, false, false, true, true, false},
			BadgeColor: m.col,
		}
	}
	return cols, rows
}

// buildDemoEngineTree provides a deterministic TreeView fixture for widget tests.
func buildDemoEngineTree() []*TreeNode {
	return []*TreeNode{
		{
			ID: "root", Label: "tiven/", Meta: "Go 1.27 + Turbo-C", Icon: "folder", Expanded: true,
			Children: []*TreeNode{
				{
					ID: "render", Label: "render/", Meta: "Backends", Icon: "folder", Expanded: true,
					Children: []*TreeNode{
						{ID: "vk", Label: "backend_vulkan_linux.c", Meta: "Vulkan 1.0", Icon: "zap"},
						{ID: "cpu", Label: "renderer_cpu.c", Meta: "SIMD CPU", Icon: "zap"},
					},
				},
				{ID: "widgets", Label: "widgets/", Meta: "Modular controls", Icon: "folder", Expanded: false,
					Children: []*TreeNode{
						{ID: "ce", Label: "codeeditor.go", Meta: "Code editor", Icon: "edit"},
					},
				},
			},
		},
	}
}
