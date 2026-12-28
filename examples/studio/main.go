//go:build !android

package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/VolodyaKraplych/tiven/internal/lsp"
	"github.com/VolodyaKraplych/tiven/pkg/render"
	"github.com/VolodyaKraplych/tiven/pkg/ui"
	"github.com/VolodyaKraplych/tiven/pkg/widgets"
)

type metricCard struct {
	Title string
	Desc  string
	Ratio float32
}

type studioCopy struct {
	tabs            []string
	namePlaceholder string
	filterPlacehold string
	settingsTitle   string
	nameLabel       string
	vsyncLabel      string
	devToolsLabel   string
	backendLabel    string
	openDialogBtn   string
	dialogTitle     string
	dialogCardTitle string
	closeBtn        string
	scrollTitle     string
	cards           []metricCard
	rowsLabel       string
	selectedLabel   string
	treeInspector   string
	treeEmpty       string
	childrenLabel   string
	kbHeading       string
	kbLine1         string
	kbLine2         string
	kbLine3         string
	glassCardTitle  string
	animateCurves   string
	iconLabel       string
	canvasHudTitle  string
	savedPrefix     string
	lspDemoToast    string
	lspLiveToast    string
	menuTheme       string
	menuDevTools    string
	menuCanvas      string
	menuCode        string
	menuDialog      string
	defaultCode     string
	diagWarnMsg     string
	diagErrMsg      string
}

const sampleDocsMDEn = `# tiven Guide

A lightweight immediate-mode UI library written in Go and C.

## Highlights
- **Layout helpers**: split rectangles with ` + "`CutTop`" + `, ` + "`CutLeft`" + `, and ` + "`Inset`" + `.
- **Widgets**: buttons, inputs, tables, trees, dialogs, and editors.
- **Themes**: switch between Dark and Light palettes at runtime.

> Right-click anywhere in the window to open the context menu.

---

### Minimal Example
` + "```" + `
cfg := ui.Config{
    Title:  "My App",
    Width:  800,
    Height: 500,
}
ui.Run(cfg, func(c *ui.Context) {
    area := c.ContentRect(16)
    body := c.Card(area, "Hello")
    c.RichText("docs", body, view)
})
` + "```" + `
Press **F12** or toggle DevTools in the first tab to inspect layout boxes.
`

const sampleDocsMDUk = `# Довідка tiven

Компактна бібліотека інтерфейсу на Go і C.

## Основне
- **Розкладка**: діліть прямокутники через ` + "`CutTop`" + `, ` + "`CutLeft`" + ` та ` + "`Inset`" + `.
- **Віджети**: кнопки, поля, таблиці, дерево, діалоги й редактор.
- **Теми**: перемикайте темну та світлу палітри під час роботи.

> Натисніть **ПКМ** у будь-якому місці вікна, щоб відкрити меню.

---

### Мінімальний приклад
` + "```" + `
cfg := ui.Config{
    Title:  "My App",
    Width:  800,
    Height: 500,
}
ui.Run(cfg, func(c *ui.Context) {
    area := c.ContentRect(16)
    body := c.Card(area, "Hello")
    c.RichText("docs", body, view)
})
` + "```" + `
Натисніть **F12**, щоб оглянути рамки розкладки.
`

const sampleGoCodeEn = `package main

import (
	"github.com/VolodyaKraplych/tiven/pkg/ui"
)

func main() {
	clicks := 0
	docs := ui.NewRichText("# Hello, **tiven**")

	cfg := ui.Config{
		Title:  "tiven Demo",
		Width:  800,
		Height: 500,
	}
	ui.Run(cfg, func(c *ui.Context) {
		body := c.Card(c.ContentRect(16), "Overview")
		row, rest := body.CutTop(36, 12)
		btn, row := row.CutLeft(120, 8)
		if c.PrimaryButton(btn, "Count") {
			clicks++
		}
		theme, _ := row.CutLeft(130, 0)
		if c.Button(theme, "Toggle theme") {
			c.ToggleTheme()
		}
		c.RichText("docs", rest, docs)
	})
}
`

const sampleGoCodeUk = `package main

import (
	"github.com/VolodyaKraplych/tiven/pkg/ui"
)

func main() {
	clicks := 0
	docs := ui.NewRichText("# Привіт, **tiven**")

	cfg := ui.Config{
		Title:  "tiven Demo",
		Width:  800,
		Height: 500,
	}
	ui.Run(cfg, func(c *ui.Context) {
		body := c.Card(c.ContentRect(16), "Огляд")
		row, rest := body.CutTop(36, 12)
		btn, row := row.CutLeft(120, 8)
		if c.PrimaryButton(btn, "Клік") {
			clicks++
		}
		theme, _ := row.CutLeft(130, 0)
		if c.Button(theme, "Змінити тему") {
			c.ToggleTheme()
		}
		c.RichText("docs", rest, docs)
	})
}
`

var studioCopyEN = studioCopy{
	tabs:            []string{"Controls", "Table", "Tree", "Canvas", "Code & Docs"},
	namePlaceholder: "Enter project name...",
	filterPlacehold: "Filter table (e.g. widgets, core, Ready)...",
	settingsTitle:   "Settings (Right-click: menu)",
	nameLabel:       "Project name",
	vsyncLabel:      "VSync (frame pacing)",
	devToolsLabel:   "DevTools & layout boxes",
	backendLabel:    "Preferred backend",
	openDialogBtn:   "Open dialog",
	dialogTitle:     "Configuration summary",
	dialogCardTitle: "Current settings",
	closeBtn:        "Close",
	scrollTitle:     "Widget overview (scroll to browse)",
	cards: []metricCard{
		{"Layout helpers", "CutTop, CutLeft, CutRight, SplitX, and Inset for clean positioning", 1.00},
		{"Form controls", "Buttons, toggles, checkboxes, text inputs, and select menus", 0.96},
		{"Data table", "Sortable columns, live filtering, resizing, and row selection", 0.94},
		{"Tree view", "Expandable hierarchy with keyboard navigation", 0.90},
		{"Code editor", "Line numbers, syntax highlighting, undo/redo, and clipboard", 0.92},
		{"Markdown view", "Headings, lists, callouts, and fenced code blocks", 0.88},
		{"Vector canvas", "Lines, curves, icons, and live telemetry charts", 0.95},
		{"Light & Dark themes", "Switch palettes at runtime with consistent contrast", 1.00},
		{"Localization", "Fluent, JSON, YAML, and TOML message bundles", 0.90},
		{"Multi-window support", "Open secondary OS windows and dialogs from the same loop", 0.86},
	},
	rowsLabel:      "Rows: ",
	selectedLabel:  "  •  Selected: ",
	treeInspector:  "Node details",
	treeEmpty:      "Select a node in the tree on the left",
	childrenLabel:  "  •  Children: ",
	kbHeading:      "Keyboard navigation",
	kbLine1:        "Tab: focus TreeView or DataTable",
	kbLine2:        "Up / Down: move between rows and nodes",
	kbLine3:        "Enter / Space: expand or collapse folder",
	glassCardTitle: "Vector & Glass",
	animateCurves:  "Animate Bezier curves",
	iconLabel:      "Icons (click to select): ",
	canvasHudTitle: "Canvas HUD",
	savedPrefix:    "Saved ",
	lspDemoToast:   "Sample diagnostics active (Ctrl+Space)",
	lspLiveToast:   "gopls / sample LSP active (Ctrl+Space)",
	menuTheme:      "Toggle Light / Dark theme",
	menuDevTools:   "DevTools & layout boxes",
	menuCanvas:     "Tab: Canvas",
	menuCode:       "Tab: Code & Docs",
	menuDialog:     "Open summary dialog",
	defaultCode:    sampleGoCodeEn,
	diagWarnMsg:    "sample warning: clicks is incremented but not shown",
	diagErrMsg:     "sample note: docs stays constant across frames",
}

var studioCopyUK = studioCopy{
	tabs:            []string{"Елементи", "Таблиця", "Дерево", "Графіка", "Код і довідка"},
	namePlaceholder: "Введіть назву проєкту...",
	filterPlacehold: "Фільтр таблиці (напр. widgets, core, Готовий)...",
	settingsTitle:   "Параметри (ПКМ: меню)",
	nameLabel:       "Назва проєкту",
	vsyncLabel:      "VSync (синхронізація кадрів)",
	devToolsLabel:   "DevTools і рамки розкладки",
	backendLabel:    "Обраний бекенд",
	openDialogBtn:   "Відкрити діалог",
	dialogTitle:     "Підсумок параметрів",
	dialogCardTitle: "Поточні налаштування",
	closeBtn:        "Закрити",
	scrollTitle:     "Огляд віджетів (прокрутіть список)",
	cards: []metricCard{
		{"Розкладка", "CutTop, CutLeft, CutRight, SplitX та Inset для акуратного позиціонування", 1.00},
		{"Елементи форм", "Кнопки, перемикачі, чекбокси, текстові поля та випадаючі списки", 0.96},
		{"Таблиця даних", "Сортування, живий фільтр, зміна ширини колонок і вибір рядків", 0.94},
		{"Дерево проєкту", "Ієрархічні списки з навігацією з клавіатури", 0.90},
		{"Редактор коду", "Номери рядків, підсвітка синтаксису, undo/redo та буфер обміну", 0.92},
		{"Перегляд Markdown", "Заголовки, списки, примітки та блоки коду", 0.88},
		{"Векторне полотно", "Лінії, криві, іконки та живі графіки", 0.95},
		{"Темна і світла теми", "Перемикання палітри під час роботи зі збереженням контрасту", 1.00},
		{"Локалізація", "Підтримка форматів Fluent, JSON, YAML і TOML", 0.90},
		{"Кілька вікон", "Окремі вікна та діалоги ОС у межах одного циклу", 0.86},
	},
	rowsLabel:      "Рядків: ",
	selectedLabel:  "  •  Обрано: ",
	treeInspector:  "Деталі вузла",
	treeEmpty:      "Оберіть вузол у дереві зліва",
	childrenLabel:  "  •  Дочірніх: ",
	kbHeading:      "Керування з клавіатури",
	kbLine1:        "Tab: фокус на TreeView або DataTable",
	kbLine2:        "Up / Down: перехід між рядками й вузлами",
	kbLine3:        "Enter / Space: розгорнути або згорнути папку",
	glassCardTitle: "Вектор і скло",
	animateCurves:  "Анімувати криві Безьє",
	iconLabel:      "Іконки (натисніть): ",
	canvasHudTitle: "Оверлей",
	savedPrefix:    "Збережено ",
	lspDemoToast:   "Тестові підказки увімкнено (Ctrl+Space)",
	lspLiveToast:   "gopls / тестовий LSP активний (Ctrl+Space)",
	menuTheme:      "Перемкнути тему Light / Dark",
	menuDevTools:   "DevTools і рамки розкладки",
	menuCanvas:     "Вкладка: Графіка",
	menuCode:       "Вкладка: Код і довідка",
	menuDialog:     "Відкрити діалог підсумку",
	defaultCode:    sampleGoCodeUk,
	diagWarnMsg:    "приклад попередження: clicks збільшується, але не виводиться",
	diagErrMsg:     "приклад примітки: docs не змінюється між кадрами",
}

type studioApp struct {
	splitRatio float32
	treeSplit  float32
	codeSplit  float32
	activeTab  int
	backends   []string
	selBackend int
	selOpen    bool

	initLocale       string
	isUK             bool
	localeInitDone   bool
	copy             *studioCopy
	nameInput        *ui.TextInput
	projectName      string
	vsyncOn          bool
	devOn            bool
	animBezier       bool
	bezierPhase      float32
	feedScroll       *ui.ScrollView
	dataTableEN      *ui.DataTable
	dataTableUK      *ui.DataTable
	dataTable        *ui.DataTable
	filterInput      *ui.TextInput
	treeViewEN       *ui.TreeView
	treeViewUK       *ui.TreeView
	treeView         *ui.TreeView
	treeDetailScroll *ui.ScrollView
	richDocsEN       *ui.RichText
	richDocsUK       *ui.RichText
	richDocs         *ui.RichText
	codeEd           *ui.CodeEditor

	useLSP         bool
	dumpPNG        string
	dumpFrames     int
	lspEnabled     bool
	lspMu          sync.Mutex
	lspCli         *lsp.Client
	lspDir         string
	lspURI         string
	lspVer         int
	lspPendingDiag []widgets.EditorDiagnostic
	lspDiagDirty   bool
	lspPendingComp []widgets.EditorCompletion
	lspCompDirty   bool
	lspPendingHov  string
	lspHovLine     int
	lspHovCol      int
	lspHovDirty    bool

	wavePath         *render.Path2D
	svgGallery       []string
	selectedIcon     int
	liveChart        *ui.LiveChart
	chartSampleAccum float32
	memSampleTick    int
	cachedStatusMs   float32
	cachedStatusFPS  int
	statusAccum      float32
	memStats         runtime.MemStats
	cachedHeapMB     float32

	ctxMenu        *ui.ContextMenu
	menuItemsEN    []ui.ContextMenuItem
	menuItemsUK    []ui.ContextMenuItem
	menuItems      []ui.ContextMenuItem
	toggleThemeReq bool
	toggleDevReq   bool
	openDlgReq     bool
}

func newStudioApp(initialTab int, useLSP bool, dumpPNG, initLocale string) *studioApp {
	startUK := strings.HasPrefix(strings.ToLower(initLocale), "uk")
	cp := &studioCopyEN
	if startUK {
		cp = &studioCopyUK
	}

	nameInput := ui.NewTextInput(cp.namePlaceholder, 13)
	nameInput.SetValue("tiven")

	dtColsEN, dtRowsEN := buildDemoTableData(false)
	dtColsUK, dtRowsUK := buildDemoTableData(true)
	dtEN := ui.NewDataTable(dtColsEN, dtRowsEN)
	dtUK := ui.NewDataTable(dtColsUK, dtRowsUK)
	tvEN := ui.NewTreeView(buildDemoEngineTree(false))
	tvUK := ui.NewTreeView(buildDemoEngineTree(true))
	rdEN := ui.NewRichText(sampleDocsMDEn)
	rdUK := ui.NewRichText(sampleDocsMDUk)

	liveChart := ui.NewLiveChart(90)
	liveChart.Push(0.62, 1.50)
	liveChart.Push(0.58, 1.52)
	liveChart.Push(0.64, 1.54)

	a := &studioApp{
		splitRatio:       0.42,
		treeSplit:        0.36,
		codeSplit:        0.54,
		activeTab:        min(max(initialTab, 0), 4),
		backends:         []string{"Auto", "wayland-vk", "wayland-egl", "wayland-shm", "x11-shm", "headless"},
		initLocale:       initLocale,
		isUK:             startUK,
		copy:             cp,
		nameInput:        nameInput,
		projectName:      nameInput.Value(),
		vsyncOn:          true,
		animBezier:       true,
		feedScroll:       ui.NewScrollView(),
		dataTableEN:      dtEN,
		dataTableUK:      dtUK,
		dataTable:        dtEN,
		filterInput:      ui.NewTextInput(cp.filterPlacehold, 13),
		treeViewEN:       tvEN,
		treeViewUK:       tvUK,
		treeView:         tvEN,
		treeDetailScroll: ui.NewScrollView(),
		richDocsEN:       rdEN,
		richDocsUK:       rdUK,
		richDocs:         rdEN,
		codeEd:           ui.NewCodeEditor("go", cp.defaultCode),
		useLSP:           useLSP,
		dumpPNG:          dumpPNG,
		wavePath:         ui.NewPath2D(),
		svgGallery:       []string{"camera", "code", "sparkles", "layers", "cpu", "rocket", "shield", "terminal"},
		liveChart:        liveChart,
		memSampleTick:    2,
		ctxMenu:          ui.NewContextMenu(),
	}

	if startUK {
		a.dataTable = dtUK
		a.treeView = tvUK
		a.richDocs = rdUK
	}

	runtime.ReadMemStats(&a.memStats)
	a.cachedHeapMB = float32(a.memStats.HeapAlloc) / (1024.0 * 1024.0)

	a.menuItemsEN = []ui.ContextMenuItem{
		{Label: studioCopyEN.menuTheme, Shortcut: "T", Action: func() { a.toggleThemeReq = true }},
		{Label: studioCopyEN.menuDevTools, Shortcut: "F12", Action: func() { a.toggleDevReq = true }},
		{Separator: true},
		{Label: studioCopyEN.menuCanvas, Shortcut: "4", Action: func() { a.activeTab = 3 }},
		{Label: studioCopyEN.menuCode, Shortcut: "5", Action: func() { a.activeTab = 4 }},
		{Separator: true},
		{Label: studioCopyEN.menuDialog, Shortcut: "Ctrl+E", Action: func() { a.openDlgReq = true }},
	}
	a.menuItemsUK = []ui.ContextMenuItem{
		{Label: studioCopyUK.menuTheme, Shortcut: "T", Action: func() { a.toggleThemeReq = true }},
		{Label: studioCopyUK.menuDevTools, Shortcut: "F12", Action: func() { a.toggleDevReq = true }},
		{Separator: true},
		{Label: studioCopyUK.menuCanvas, Shortcut: "4", Action: func() { a.activeTab = 3 }},
		{Label: studioCopyUK.menuCode, Shortcut: "5", Action: func() { a.activeTab = 4 }},
		{Separator: true},
		{Label: studioCopyUK.menuDialog, Shortcut: "Ctrl+E", Action: func() { a.openDlgReq = true }},
	}
	if startUK {
		a.menuItems = a.menuItemsUK
	} else {
		a.menuItems = a.menuItemsEN
	}
	return a
}

func (a *studioApp) syncLocale(c *ui.Context) {
	if !a.localeInitDone {
		a.localeInitDone = true
		if a.initLocale != "" {
			c.SetLocale(a.initLocale)
		}
	}
	uk := false
	if c.I18n != nil {
		uk = strings.HasPrefix(strings.ToLower(c.I18n.Locale()), "uk")
	}
	if uk == a.isUK {
		return
	}
	prevDefault := a.copy.defaultCode
	a.isUK = uk
	if uk {
		a.copy = &studioCopyUK
		a.dataTable = a.dataTableUK
		a.treeView = a.treeViewUK
		a.richDocs = a.richDocsUK
		a.menuItems = a.menuItemsUK
	} else {
		a.copy = &studioCopyEN
		a.dataTable = a.dataTableEN
		a.treeView = a.treeViewEN
		a.richDocs = a.richDocsEN
		a.menuItems = a.menuItemsEN
	}
	a.nameInput.Placeholder = a.copy.namePlaceholder
	a.filterInput.Placeholder = a.copy.filterPlacehold
	a.dataTable.FilterQuery = a.filterInput.Value()
	a.dataTable.Rebuild()
	if a.codeEd.Text() == prevDefault {
		a.codeEd.SetText(a.copy.defaultCode)
	}
	if a.lspEnabled && a.lspCli == nil {
		a.applyDemoLSP()
	}
}

func (a *studioApp) stopLSP() {
	if a.lspCli != nil {
		_ = a.lspCli.Close()
		a.lspCli = nil
	}
	if a.lspDir != "" {
		_ = os.RemoveAll(a.lspDir)
		a.lspDir = ""
	}
	a.codeEd.SetDiagnostics(nil)
	a.codeEd.ClearHover()
	a.codeEd.ClearCompletions()
	a.codeEd.OnChange = nil
	a.codeEd.OnCompletionRequest = nil
	a.codeEd.OnHoverRequest = nil
}

func (a *studioApp) applyDemoLSP() {
	a.codeEd.SetDiagnostics([]widgets.EditorDiagnostic{
		{Line: 7, StartCol: 1, EndCol: 7, Severity: widgets.DiagWarning, Message: a.copy.diagWarnMsg},
		{Line: 8, StartCol: 1, EndCol: 5, Severity: widgets.DiagError, Message: a.copy.diagErrMsg},
	})
	a.codeEd.SetHover("func Run(cfg ui.Config, frame func(*ui.Context)) error", 15, 4)
	a.codeEd.SetCompletions([]widgets.EditorCompletion{
		{Label: "NewRichText", Detail: "func(md string) *RichText", InsertText: "NewRichText"},
		{Label: "Run", Detail: "func(Config, func(*Context)) error", InsertText: "Run"},
		{Label: "ContentRect", Detail: "func(pad float32) Rect", InsertText: "ContentRect"},
		{Label: "Card", Detail: "func(r Rect, title string) Rect", InsertText: "Card"},
		{Label: "PrimaryButton", Detail: "func(r Rect, label string) bool", InsertText: "PrimaryButton"},
		{Label: "RichText", Detail: "func(id string, r Rect, rt *RichText)", InsertText: "RichText"},
	}, false)
	a.codeEd.OnCompletionRequest = func(_, _ int) {
		a.codeEd.CompletionIdx = 0
		a.codeEd.CompletionOpen = len(a.codeEd.Completions) > 0
	}
}

func (a *studioApp) startLSP() {
	a.stopLSP()
	if !a.useLSP {
		a.applyDemoLSP()
		return
	}
	goplsPath, lerr := exec.LookPath("gopls")
	if lerr != nil {
		a.applyDemoLSP()
		return
	}
	tmpDir, derr := os.MkdirTemp("", "tiven-lsp-*")
	if derr != nil {
		a.applyDemoLSP()
		return
	}
	a.lspDir = tmpDir
	filePath := filepath.Join(tmpDir, "main.go")
	_ = os.WriteFile(filepath.Join(tmpDir, "go.mod"), []byte("module example.com/tivenstudio\n\ngo 1.27\n"), 0o644)
	src := a.codeEd.Text()
	_ = os.WriteFile(filePath, []byte(src), 0o644)
	a.lspURI = "file://" + filePath
	a.lspVer = 1

	cli, serr := lsp.Start(goplsPath)
	if serr != nil {
		a.applyDemoLSP()
		return
	}
	a.lspCli = cli
	cli.SetDiagnosticsHandler(func(uri string, diags []lsp.Diagnostic) {
		if uri != a.lspURI {
			return
		}
		out := make([]widgets.EditorDiagnostic, 0, len(diags))
		for _, d := range diags {
			out = append(out, widgets.EditorDiagnostic{
				Line:     d.Range.Start.Line,
				StartCol: d.Range.Start.Character,
				EndCol:   d.Range.End.Character,
				Severity: widgets.EditorDiagSeverity(d.Severity),
				Message:  d.Message,
			})
		}
		a.lspMu.Lock()
		a.lspPendingDiag = out
		a.lspDiagDirty = true
		a.lspMu.Unlock()
	})
	go func(c *lsp.Client, root, uri, text string) {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		if _, err := c.Initialize(ctx, "file://"+root); err != nil {
			return
		}
		_ = c.Initialized()
		_ = c.DidOpen(uri, "go", 1, text)
	}(cli, tmpDir, a.lspURI, src)

	a.codeEd.OnChange = func(text string) {
		if a.lspCli == nil {
			return
		}
		a.lspVer++
		_ = a.lspCli.DidChange(a.lspURI, a.lspVer, text)
	}
	a.codeEd.OnCompletionRequest = func(line, col int) {
		c := a.lspCli
		uri := a.lspURI
		if c == nil {
			return
		}
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			items, err := c.Completion(ctx, uri, line, col)
			if err != nil {
				return
			}
			out := make([]widgets.EditorCompletion, 0, len(items))
			for _, it := range items {
				out = append(out, widgets.EditorCompletion{
					Label:      it.Label,
					Detail:     it.Detail,
					InsertText: it.InsertText,
				})
			}
			a.lspMu.Lock()
			a.lspPendingComp = out
			a.lspCompDirty = true
			a.lspMu.Unlock()
		}()
	}
	a.codeEd.OnHoverRequest = func(line, col int) {
		c := a.lspCli
		uri := a.lspURI
		if c == nil {
			return
		}
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			h, err := c.Hover(ctx, uri, line, col)
			if err != nil || h == nil {
				return
			}
			a.lspMu.Lock()
			a.lspPendingHov = h.Contents.Value
			a.lspHovLine = line
			a.lspHovCol = col
			a.lspHovDirty = true
			a.lspMu.Unlock()
		}()
	}
}

func (a *studioApp) frame(c *ui.Context) {
	a.syncLocale(c)

	c.PersistInt("studio.tab", &a.activeTab)
	c.PersistBool("studio.vsync", &a.vsyncOn)
	c.PersistScroll("studio.feed", a.feedScroll)
	c.PersistTextInput("studio.name", a.nameInput)

	if a.toggleThemeReq {
		a.toggleThemeReq = false
		c.ToggleTheme()
	}
	if a.toggleDevReq {
		a.toggleDevReq = false
		a.devOn = !a.devOn
		c.DevTools.Open = a.devOn
		c.DevTools.ShowFlex = a.devOn
	}
	if a.openDlgReq {
		a.openDlgReq = false
		c.OpenWindow("studio_dlg", a.copy.dialogTitle, 420, 230, func(w *ui.Context) {
			wb := w.Card(w.ContentRect(16), a.copy.dialogCardTitle)
			t1, rest := wb.CutTop(24, 4)
			w.Text(t1.X, t1.Y, 13, w.Theme.TextPrimary, a.projectName)
			t2, rest := rest.CutTop(24, 18)
			w.Text(t2.X, t2.Y, 12, w.Theme.TextSecondary, a.backends[a.selBackend])
			btnR, _ := rest.CutTop(32, 0)
			btnR, _ = btnR.CutLeft(120, 0)
			if w.PrimaryButton(btnR, a.copy.closeBtn) {
				w.Close()
			}
		})
	}

	if a.activeTab == 3 {
		a.sampleTelemetry(c)
	}

	area := c.ContentRect(18)
	if c.RightClickedIn(area) {
		a.ctxMenu.Show(float32(c.Input.MouseX), float32(c.Input.MouseY), a.menuItems)
		c.RequestFrame()
	}

	topBar, bodyArea := area.CutTop(32, 12)
	a.drawTopBar(c, topBar)

	switch a.activeTab {
	case 0:
		a.drawStudioTab(c, bodyArea)
	case 1:
		a.drawTableTab(c, bodyArea)
	case 2:
		a.drawTreeTab(c, bodyArea)
	case 3:
		a.drawGraphicsTab(c, bodyArea)
	case 4:
		a.drawCodeTab(c, bodyArea)
	}

	c.ContextMenu(a.ctxMenu)

	if a.dumpPNG != "" {
		a.dumpFrames++
		c.RequestFrame()
		if a.dumpFrames >= 2 {
			if serr := render.SaveBuilderPNG(c.Builder, int(c.Width), int(c.Height), a.dumpPNG); serr != nil {
				log.Fatal(serr)
			}
			c.Close()
		}
	}
}

func (a *studioApp) sampleTelemetry(c *ui.Context) {
	a.chartSampleAccum += c.DT()
	if a.chartSampleAccum < 0.12 {
		return
	}
	a.chartSampleAccum = 0
	frameMs := float32(c.LastStats.RenderMs + c.LastStats.PresentMs)
	if frameMs < 0.05 {
		frameMs = 0.25
	}
	a.memSampleTick++
	if a.memSampleTick >= 3 {
		a.memSampleTick = 0
		runtime.ReadMemStats(&a.memStats)
		a.cachedHeapMB = float32(a.memStats.HeapAlloc) / (1024.0 * 1024.0)
	}
	a.liveChart.Push(frameMs, a.cachedHeapMB)
}

func (a *studioApp) drawTopBar(c *ui.Context, bar ui.Rect) {
	themeBtn, rest := bar.CutRight(148, 8)
	menuBtn, rest := rest.CutRight(96, 8)
	pngBtn, rest := rest.CutRight(84, 8)
	langBtn, tabsR := rest.CutRight(70, 12)
	if tabsR.W > 560 {
		tabsR.W = 560
	}

	c.Tabs(tabsR, a.copy.tabs, &a.activeTab)
	if c.Button(langBtn, c.T("studio.lang_button")) {
		if a.isUK {
			c.SetLocale("en")
		} else {
			c.SetLocale("uk")
		}
	}
	if c.ButtonOpt(pngBtn, "PNG", ui.ButtonOptions{LeadingIcon: "camera"}) {
		c.SaveScreenshot("tiven_studio.png")
		c.Toast(ui.ToastSuccess, "PNG", a.copy.savedPrefix+"tiven_studio.png")
	}
	if c.ButtonOpt(menuBtn, c.T("studio.menu_button"), ui.ButtonOptions{TrailingIcon: "chevron-down"}) {
		a.ctxMenu.Show(menuBtn.X, menuBtn.Y+menuBtn.H+4, a.menuItems)
		c.RequestFrame()
	}
	if c.Button(themeBtn, c.T("studio.theme_button")) {
		c.ToggleTheme()
	}
}

func (a *studioApp) drawStudioTab(c *ui.Context, body ui.Rect) {
	leftPane, rightPane := c.HSplit("studio_split", body, &a.splitRatio)

	c.PushClip(leftPane)
	lc := c.Card(leftPane, a.copy.settingsTitle)
	lblR, lRest := lc.CutTop(18, 4)
	c.Text(lblR.X, lblR.Y, 12, c.Theme.TextSecondary, a.copy.nameLabel)
	inR, lRest := lRest.CutTop(32, 18)
	if c.TextInput(inR, a.nameInput) {
		a.projectName = a.nameInput.Value()
	}
	vsR, lRest := lRest.CutTop(30, 8)
	if c.Toggle(vsR, a.copy.vsyncLabel, &a.vsyncOn) {
		c.SetVSync(a.vsyncOn)
	}
	devR, lRest := lRest.CutTop(30, 14)
	if c.Toggle(devR, a.copy.devToolsLabel, &a.devOn) {
		c.DevTools.Open = a.devOn
		c.DevTools.ShowFlex = a.devOn
	}
	bkLblR, lRest := lRest.CutTop(18, 2)
	c.Text(bkLblR.X, bkLblR.Y, 12, c.Theme.TextSecondary, a.copy.backendLabel)
	bkR, lRest := lRest.CutTop(32, 18)
	c.Select(bkR, "BackendSelect", a.backends, &a.selBackend, &a.selOpen)

	if !a.selOpen {
		dlgR, lRest := lRest.CutTop(32, 0)
		dlgR, _ = dlgR.CutLeft(186, 0)
		if c.PrimaryButton(dlgR, a.copy.openDialogBtn) {
			a.openDlgReq = true
		}
		a.statusAccum += c.DT()
		if c.LastStats.DirtyTiles > 0 && (a.cachedStatusMs == 0 || a.statusAccum >= 0.25) {
			a.statusAccum = 0
			a.cachedStatusMs = float32(c.LastStats.RenderMs)
			totalMs := c.LastStats.RenderMs + c.LastStats.PresentMs
			if totalMs > 0.01 {
				a.cachedStatusFPS = int(1000.0/totalMs + 0.5)
			} else {
				a.cachedStatusFPS = 0
			}
		}
		foot := c.SB.Reset().Str(c.BackendName).
			Str(" • ").Float32(a.cachedStatusMs, 2).Str(" ms")
		if a.cachedStatusFPS > 0 {
			foot.Str(" (").Int(a.cachedStatusFPS).Str(" FPS)")
		}
		footR, _ := lRest.CutBottom(18, 0)
		c.MonoText(footR.X, footR.Y, 11, c.Theme.TextMuted, foot.StringUnsafe())
	}
	c.PopClip()

	c.PushClip(rightPane)
	rc := c.Card(rightPane, a.copy.scrollTitle)
	const itemH = float32(74)
	const itemGap = float32(10)
	cards := a.copy.cards
	totalH := float32(len(cards))*(itemH+itemGap) + 8
	c.ScrollArea("metrics_scroll", rc, a.feedScroll, totalH, func(content ui.Rect, _ float32) {
		for i := range cards {
			y := content.Y + float32(i)*(itemH+itemGap)
			if y+itemH < rc.Y-8 || y > rc.Y+rc.H+8 {
				continue
			}
			mc := &cards[i]
			cardR := ui.Rect{X: content.X, Y: y, W: content.W, H: itemH}
			c.Box(cardR, c.Theme.SurfaceSub, c.Theme.Border, 8)
			inner := cardR.InsetXY(12, 10)
			titleR, inner := inner.CutTop(18, 2)
			c.BoldText(titleR.X, titleR.Y, 13, c.Theme.TextPrimary, mc.Title)
			descR, inner := inner.CutTop(18, 6)
			desc := ui.TruncateText(mc.Desc, ui.FontSans, 11, descR.W, c.Scale)
			c.Text(descR.X, descR.Y, 11, c.Theme.TextSecondary, desc)
			barR, _ := inner.CutBottom(8, 0)
			c.ProgressBar(barR, mc.Ratio, c.Accent)
		}
	})
	c.PopClip()
}

func (a *studioApp) drawTableTab(c *ui.Context, body ui.Rect) {
	topR, tblR := body.CutTop(32, 10)
	filterR, statusR := topR.CutLeft(360, 16)
	if c.TextInput(filterR, a.filterInput) {
		a.dataTable.FilterQuery = a.filterInput.Value()
		a.dataTable.Rebuild()
	}
	selRow := a.dataTable.SelectedRow()
	status := c.SB.Reset().Str(a.copy.rowsLabel).Int(a.dataTable.VisibleCount()).Str(" / ").Int(len(a.dataTable.Rows))
	if selRow != nil && len(selRow.Cells) > 1 {
		status.Str(a.copy.selectedLabel).Str(selRow.Cells[1])
	}
	c.MonoText(statusR.X, statusR.Y+9, 12, c.Theme.TextSecondary, status.StringUnsafe())
	c.DataTable("modules_table", tblR, a.dataTable)
}

func (a *studioApp) drawTreeTab(c *ui.Context, body ui.Rect) {
	tLeft, tRight := c.HSplit("tree_split", body, &a.treeSplit)
	c.TreeView("project_tree", tLeft, a.treeView)

	c.PushClip(tRight)
	dc := c.Card(tRight, a.copy.treeInspector)
	node := a.treeView.SelectedNode()
	c.ScrollArea("tree_detail_scroll", dc, a.treeDetailScroll, 320, func(content ui.Rect, _ float32) {
		if node == nil {
			c.Text(content.X, content.Y+4, 13, c.Theme.TextSecondary, a.copy.treeEmpty)
			return
		}
		tR, rest := content.CutTop(28, 4)
		c.BoldText(tR.X, tR.Y+4, 16, c.Theme.TextPrimary, node.Label)
		mR, rest := rest.CutTop(24, 8)
		c.Text(mR.X, mR.Y, 13, c.Theme.TextPrimary, node.Meta)
		idR, rest := rest.CutTop(22, 8)
		idLine := c.SB.Reset().Str("ID: ").Str(node.ID).Str(a.copy.childrenLabel).Int(len(node.Children)).StringUnsafe()
		c.MonoText(idR.X, idR.Y, 12, c.Theme.TextMuted, idLine)

		hintBox, _ := rest.CutTop(112, 0)
		c.Box(hintBox, c.Theme.SurfaceSub, c.Theme.Border, 8)
		hIn := hintBox.Inset(12)
		h1, hIn := hIn.CutTop(24, 0)
		c.BoldText(h1.X, h1.Y, 12, c.Theme.TextPrimary, a.copy.kbHeading)
		h2, hIn := hIn.CutTop(22, 0)
		c.Text(h2.X, h2.Y, 12, c.Theme.TextSecondary, a.copy.kbLine1)
		h3, hIn := hIn.CutTop(22, 0)
		c.Text(h3.X, h3.Y, 12, c.Theme.TextSecondary, a.copy.kbLine2)
		c.Text(hIn.X, hIn.Y, 12, c.Theme.TextSecondary, a.copy.kbLine3)
	})
	c.PopClip()
}

func (a *studioApp) drawGraphicsTab(c *ui.Context, body ui.Rect) {
	topRow, canvasR := body.CutTop(210, 14)
	leftW := max(topRow.W*0.58, 340)
	chartR, glassInfoR := topRow.CutLeft(leftW, 14)
	c.LiveChart("studio_live_chart", chartR, a.liveChart)

	gc := c.GlassCard(glassInfoR, a.copy.glassCardTitle)
	togR, gRest := gc.CutTop(28, 8)
	c.Toggle(togR, a.copy.animateCurves, &a.animBezier)
	icLblR, gRest := gRest.CutTop(18, 4)
	icTitle := c.SB.Reset().Str(a.copy.iconLabel).Str(a.svgGallery[a.selectedIcon]).StringUnsafe()
	c.Text(icLblR.X, icLblR.Y, 11, c.Theme.TextSecondary, icTitle)
	icRow, gRest := gRest.CutTop(28, 8)
	for idx, icName := range a.svgGallery {
		ix := icRow.X + float32(idx)*34
		if ix+28 > icRow.X+icRow.W {
			break
		}
		ir := ui.Rect{X: ix, Y: icRow.Y, W: 28, H: 28}
		hov := ir.Contains(float32(c.Input.MouseX), float32(c.Input.MouseY))
		if hov && c.Input.Clicked {
			a.selectedIcon = idx
		}
		bg, brd, col := c.Theme.SurfaceSub, c.Theme.Border, c.Theme.TextSecondary
		if idx == a.selectedIcon {
			bg, brd, col = c.Theme.AccentSubtle, c.Theme.Accent, c.Theme.Accent
		} else if hov {
			bg, brd, col = c.Theme.RowHover1, c.Theme.RowHoverB, c.Theme.TextPrimary
		}
		c.Box(ir, bg, brd, 6)
		c.SVGIcon(icName, ix+5, icRow.Y+5, 18, col)
	}
	statR, _ := gRest.CutBottom(18, 0)
	statLine := c.SB.Reset().Str("Heap: ").Float32(a.cachedHeapMB, 2).Str(" MB  •  ").Str(c.BackendName).StringUnsafe()
	c.MonoText(statR.X, statR.Y, 11, c.Theme.TextMuted, statLine)

	if a.animBezier {
		a.bezierPhase += c.DT() * 1.4
		c.RequestFrame()
	}
	c.Canvas("bezier_canvas", canvasR, func(u *render.UIBuilder, area ui.Rect) {
		drawBezierShowcase(u, c.Theme, area, c.Accent, a.bezierPhase)
		a.wavePath.Reset()
		a.wavePath.MoveTo(area.X+24, area.Y+area.H-26)
		a.wavePath.QuadTo(area.X+area.W*0.35, area.Y+area.H-64, area.X+area.W*0.65, area.Y+area.H-24)
		a.wavePath.QuadTo(area.X+area.W*0.82, area.Y+area.H-8, area.X+area.W-24, area.Y+area.H-38)
		a.wavePath.Stroke(u, c.Theme.Success, 2.2)
	})
	hudR, _ := canvasR.Inset(14).CutTop(84, 0)
	hudR, _ = hudR.CutRight(216, 0)
	hc := c.GlassCard(hudR, a.copy.canvasHudTitle)
	hudTxt := c.SB.Reset().Str("Phase: ").Float32(a.bezierPhase, 2).Str(" rad").StringUnsafe()
	c.MonoText(hc.X, hc.Y+2, 11, c.Theme.TextPrimary, hudTxt)
}

func (a *studioApp) drawCodeTab(c *ui.Context, body ui.Rect) {
	cLeft, cRight := c.HSplit("code_docs_split", body, &a.codeSplit)
	tbR, edR := cLeft.CutTop(28, 6)

	uBtn, tbRest := tbR.CutLeft(76, 6)
	if c.ButtonOpt(uBtn, "Undo", ui.ButtonOptions{LeadingIcon: "undo"}) {
		a.codeEd.Undo()
	}
	rBtn, tbRest := tbRest.CutLeft(76, 6)
	if c.ButtonOpt(rBtn, "Redo", ui.ButtonOptions{LeadingIcon: "redo"}) {
		a.codeEd.Redo()
	}
	cpBtn, tbRest := tbRest.CutLeft(76, 6)
	if c.ButtonOpt(cpBtn, "Copy", ui.ButtonOptions{LeadingIcon: "copy"}) {
		a.codeEd.Copy(c.Input)
	}
	psBtn, tbRest := tbRest.CutLeft(80, 6)
	if c.ButtonOpt(psBtn, "Paste", ui.ButtonOptions{LeadingIcon: "clipboard"}) {
		a.codeEd.Paste(c.Input)
	}
	lspBtn, curR := tbRest.CutLeft(62, 10)
	lspVariant := ui.ButtonSecondary
	if a.lspEnabled {
		lspVariant = ui.ButtonPrimary
	}
	if c.ButtonOpt(lspBtn, "LSP", ui.ButtonOptions{Variant: lspVariant}) {
		a.lspEnabled = !a.lspEnabled
		if a.lspEnabled {
			a.startLSP()
			if a.useLSP {
				c.Toast(ui.ToastInfo, "LSP", a.copy.lspLiveToast)
			} else {
				c.Toast(ui.ToastInfo, "LSP", a.copy.lspDemoToast)
			}
		} else {
			a.stopLSP()
		}
	}
	if a.lspEnabled {
		a.lspMu.Lock()
		if a.lspDiagDirty {
			a.codeEd.SetDiagnostics(a.lspPendingDiag)
			a.lspDiagDirty = false
		}
		if a.lspCompDirty {
			a.codeEd.SetCompletions(a.lspPendingComp, len(a.lspPendingComp) > 0)
			a.lspCompDirty = false
		}
		if a.lspHovDirty {
			a.codeEd.SetHover(a.lspPendingHov, a.lspHovLine, a.lspHovCol)
			a.lspHovDirty = false
		}
		a.lspMu.Unlock()
	}

	curInfo := c.SB.Reset().Str("Ln ").Int(a.codeEd.CursorLine + 1).Str(", Col ").Int(a.codeEd.CursorCol + 1)
	if a.codeEd.HasSel {
		curInfo.Str(" [SEL]")
	}
	c.MonoText(curR.X, curR.Y+8, 11, c.Theme.TextMuted, curInfo.StringUnsafe())

	c.CodeEditor("go_code_editor", edR, a.codeEd)
	c.RichText("sdk_markdown_docs", cRight, a.richDocs)
}

func main() {
	backendFlag := flag.String("backend", "auto", "Backend: auto, wayland-vk, wayland-egl, wayland-shm, x11-shm, headless")
	mirrorFlag := flag.String("mirror", "", "Optional TCP listen address for live mirror streaming (e.g. :7777)")
	lightFlag := flag.Bool("light", false, "Start in Light theme")
	tabFlag := flag.Int("tab", 0, "Initial tab index (0..4)")
	localeFlag := flag.String("locale", "en", "Initial locale: en or uk")
	useLSP := flag.Bool("lsp", false, "connect live gopls LSP server in CodeEditor")
	dumpPNG := flag.String("dump-png", "", "Render headless frame to PNG path and exit")
	flag.Parse()

	if *dumpPNG != "" {
		*backendFlag = "headless"
	}

	app := newStudioApp(*tabFlag, *useLSP, *dumpPNG, *localeFlag)
	defer app.stopLSP()

	err := ui.Run(ui.Config{
		Title:      "tiven Studio",
		Width:      1040,
		Height:     650,
		Backend:    *backendFlag,
		VSync:      true,
		Light:      *lightFlag,
		MirrorAddr: *mirrorFlag,
	}, app.frame)
	if err != nil {
		log.Fatal(err)
	}
}
