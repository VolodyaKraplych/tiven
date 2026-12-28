//go:build !android

package main

import (
	"fmt"

	"github.com/VolodyaKraplych/tiven/pkg/core"
	"github.com/VolodyaKraplych/tiven/pkg/ui"
)

func buildDemoTableData(uk bool) ([]ui.TableColumn, []ui.TableRow) {
	var cols []ui.TableColumn
	if uk {
		cols = []ui.TableColumn{
			{Title: "ID", Width: 56, MinWidth: 48, Align: ui.AlignRight, Sortable: true, Monospace: true},
			{Title: "Компонент", Width: 210, MinWidth: 110, Align: ui.AlignLeft, Sortable: true},
			{Title: "Пакет", Width: 116, MinWidth: 80, Align: ui.AlignLeft, Sortable: true, IsBadge: true},
			{Title: "Пам'ять", Width: 96, MinWidth: 72, Align: ui.AlignRight, Sortable: true, Monospace: true},
			{Title: "Час (ms)", Width: 96, MinWidth: 72, Align: ui.AlignRight, Sortable: true, Monospace: true},
			{Title: "Статус", Width: 116, MinWidth: 76, Align: ui.AlignLeft, Sortable: true},
		}
	} else {
		cols = []ui.TableColumn{
			{Title: "ID", Width: 56, MinWidth: 48, Align: ui.AlignRight, Sortable: true, Monospace: true},
			{Title: "Component", Width: 210, MinWidth: 110, Align: ui.AlignLeft, Sortable: true},
			{Title: "Package", Width: 116, MinWidth: 80, Align: ui.AlignLeft, Sortable: true, IsBadge: true},
			{Title: "Memory", Width: 96, MinWidth: 72, Align: ui.AlignRight, Sortable: true, Monospace: true},
			{Title: "Time (ms)", Width: 96, MinWidth: 72, Align: ui.AlignRight, Sortable: true, Monospace: true},
			{Title: "Status", Width: 116, MinWidth: 76, Align: ui.AlignLeft, Sortable: true},
		}
	}

	th := core.ResolveTheme(nil)
	type modSpec struct {
		name  string
		cat   string
		col   uint32
		memMB float64
		ms    float64
		stat  string
	}
	var mods []modSpec
	if uk {
		mods = []modSpec{
			{"ui-context", "pkg/ui", th.Info, 4.2, 0.08, "Активний"},
			{"flex-layout", "pkg/core", th.Success, 1.4, 0.04, "Активний"},
			{"theme-palette", "pkg/core", th.Warning, 0.6, 0.01, "Готовий"},
			{"text-input", "pkg/widgets", th.Accent, 1.8, 0.03, "Активний"},
			{"code-editor", "pkg/widgets", th.Info, 6.4, 0.12, "Активний"},
			{"data-table", "pkg/widgets", th.Success, 5.1, 0.09, "Активний"},
			{"tree-view", "pkg/widgets", th.Warning, 2.3, 0.05, "Готовий"},
			{"scroll-view", "pkg/widgets", th.Info, 0.8, 0.02, "Активний"},
			{"markdown-view", "pkg/widgets", th.Danger, 3.2, 0.06, "Кешовано"},
			{"i18n-bundle", "pkg/i18n", th.Success, 1.1, 0.02, "Готовий"},
		}
	} else {
		mods = []modSpec{
			{"ui-context", "pkg/ui", th.Info, 4.2, 0.08, "Active"},
			{"flex-layout", "pkg/core", th.Success, 1.4, 0.04, "Active"},
			{"theme-palette", "pkg/core", th.Warning, 0.6, 0.01, "Ready"},
			{"text-input", "pkg/widgets", th.Accent, 1.8, 0.03, "Active"},
			{"code-editor", "pkg/widgets", th.Info, 6.4, 0.12, "Active"},
			{"data-table", "pkg/widgets", th.Success, 5.1, 0.09, "Active"},
			{"tree-view", "pkg/widgets", th.Warning, 2.3, 0.05, "Ready"},
			{"scroll-view", "pkg/widgets", th.Info, 0.8, 0.02, "Active"},
			{"markdown-view", "pkg/widgets", th.Danger, 3.2, 0.06, "Cached"},
			{"i18n-bundle", "pkg/i18n", th.Success, 1.1, 0.02, "Ready"},
		}
	}

	rows := make([]ui.TableRow, 250)
	for i := range 250 {
		m := mods[i%len(mods)]
		mem := m.memMB + float64((i*7)%31)*0.2
		ms := m.ms + float64((i*13)%19)*0.02
		rows[i] = ui.TableRow{
			ID:         i + 1,
			Cells:      []string{fmt.Sprintf("#%03d", i+1), fmt.Sprintf("%s-%02d", m.name, i/len(mods)+1), m.cat, fmt.Sprintf("%.1f MB", mem), fmt.Sprintf("%.2f ms", ms), m.stat},
			Numeric:    []float64{float64(i + 1), 0, 0, mem, ms, 0},
			HasNumeric: []bool{true, false, false, true, true, false},
			BadgeColor: m.col,
		}
	}
	return cols, rows
}

func buildDemoEngineTree(uk bool) []*ui.TreeNode {
	if uk {
		return []*ui.TreeNode{
			{
				ID: "tiven", Label: "tiven/", Meta: "Бібліотека інтерфейсу на Go і C", Icon: "folder", Expanded: true,
				Children: []*ui.TreeNode{
					{
						ID: "pkg", Label: "pkg/", Meta: "Публічні пакети Go", Icon: "folder", Expanded: true,
						Children: []*ui.TreeNode{
							{ID: "ui", Label: "ui/", Meta: "ui.Run, Context, обгортки віджетів", Icon: "layers"},
							{ID: "widgets", Label: "widgets/", Meta: "Кнопки, поля, таблиці, дерево, редактор", Icon: "list"},
							{ID: "core", Label: "core/", Meta: "Геометрія, flex-розкладка, теми, фокус", Icon: "sliders"},
							{ID: "render", Label: "render/", Meta: "Командний буфер і графічні бекенди", Icon: "zap"},
							{ID: "i18n", Label: "i18n/", Meta: "Локалізація (.ftl, .json, .yaml, .toml)", Icon: "file"},
							{ID: "platform", Label: "platform/", Meta: "Сповіщення, портали, системний трей", Icon: "folder"},
						},
					},
					{
						ID: "include", Label: "include/", Meta: "Заголовок C ABI", Icon: "folder", Expanded: false,
						Children: []*ui.TreeNode{
							{ID: "tiven_h", Label: "tiven.h", Meta: "Публічний інтерфейс для C, C++, Rust і Zig", Icon: "code"},
						},
					},
					{
						ID: "examples", Label: "examples/", Meta: "Приклади програм", Icon: "folder", Expanded: false,
						Children: []*ui.TreeNode{
							{ID: "ex_hello", Label: "hello/", Meta: "Мінімальний лічильник", Icon: "file"},
							{ID: "ex_studio", Label: "studio/", Meta: "Огляд віджетів і тем", Icon: "sparkles"},
							{ID: "ex_wizard", Label: "wizard/", Meta: "Багатокроковий майстер", Icon: "file"},
						},
					},
				},
			},
		}
	}

	return []*ui.TreeNode{
		{
			ID: "tiven", Label: "tiven/", Meta: "Go and C UI library", Icon: "folder", Expanded: true,
			Children: []*ui.TreeNode{
				{
					ID: "pkg", Label: "pkg/", Meta: "Public Go packages", Icon: "folder", Expanded: true,
					Children: []*ui.TreeNode{
						{ID: "ui", Label: "ui/", Meta: "ui.Run, Context, widget helpers", Icon: "layers"},
						{ID: "widgets", Label: "widgets/", Meta: "Buttons, inputs, tables, tree, editor", Icon: "list"},
						{ID: "core", Label: "core/", Meta: "Geometry, flex layout, themes, focus", Icon: "sliders"},
						{ID: "render", Label: "render/", Meta: "Draw commands and platform backends", Icon: "zap"},
						{ID: "i18n", Label: "i18n/", Meta: "Localization (.ftl, .json, .yaml, .toml)", Icon: "file"},
						{ID: "platform", Label: "platform/", Meta: "Notifications, portals, system tray", Icon: "folder"},
					},
				},
				{
					ID: "include", Label: "include/", Meta: "C ABI header", Icon: "folder", Expanded: false,
					Children: []*ui.TreeNode{
						{ID: "tiven_h", Label: "tiven.h", Meta: "Public header for C, C++, Rust, and Zig", Icon: "code"},
					},
				},
				{
					ID: "examples", Label: "examples/", Meta: "Sample apps", Icon: "folder", Expanded: false,
					Children: []*ui.TreeNode{
						{ID: "ex_hello", Label: "hello/", Meta: "Minimal counter app", Icon: "file"},
						{ID: "ex_studio", Label: "studio/", Meta: "Widget and theme showcase", Icon: "sparkles"},
						{ID: "ex_wizard", Label: "wizard/", Meta: "Multi-step setup wizard", Icon: "file"},
					},
				},
			},
		},
	}
}
