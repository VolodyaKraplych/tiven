package widgets

import (
	"time"

	"github.com/VolodyaKraplych/tiven/pkg/core"
	"github.com/VolodyaKraplych/tiven/pkg/i18n"
	"github.com/VolodyaKraplych/tiven/pkg/render"
)

// Calendar date picker widget.

var dpMonthKeys = [12]string{
	"datepicker.month.1", "datepicker.month.2", "datepicker.month.3",
	"datepicker.month.4", "datepicker.month.5", "datepicker.month.6",
	"datepicker.month.7", "datepicker.month.8", "datepicker.month.9",
	"datepicker.month.10", "datepicker.month.11", "datepicker.month.12",
}

var dpWeekdayKeys = [7]string{
	"datepicker.weekday.0", "datepicker.weekday.1", "datepicker.weekday.2",
	"datepicker.weekday.3", "datepicker.weekday.4", "datepicker.weekday.5",
	"datepicker.weekday.6",
}

var dayStrTable = [32]string{
	"", "1", "2", "3", "4", "5", "6", "7", "8", "9", "10",
	"11", "12", "13", "14", "15", "16", "17", "18", "19", "20",
	"21", "22", "23", "24", "25", "26", "27", "28", "29", "30", "31",
}

type DatePicker struct {
	ViewYear  int
	ViewMonth int // 1..12
	SelYear   int
	SelMonth  int
	SelDay    int
	TodayY    int
	TodayM    int
	TodayD    int
	I18n      *i18n.Bundle
	sb        core.StrBuf
}

func NewDatePicker() *DatePicker {
	now := time.Now()
	y, m, d := now.Year(), int(now.Month()), now.Day()
	return &DatePicker{
		ViewYear: y, ViewMonth: m,
		SelYear: y, SelMonth: m, SelDay: d,
		TodayY: y, TodayM: m, TodayD: d,
	}
}

func (dp *DatePicker) FormattedDate() string {
	dp.sb.Reset()
	if dp.SelDay < 10 {
		dp.sb.Byte('0')
	}
	dp.sb.Int(dp.SelDay)
	dp.sb.Byte('.')
	if dp.SelMonth < 10 {
		dp.sb.Byte('0')
	}
	dp.sb.Int(dp.SelMonth)
	dp.sb.Byte('.')
	dp.sb.Int(dp.SelYear)
	return dp.sb.StringUnsafe()
}

func daysInMonth(y, m int) int {
	return time.Date(y, time.Month(m)+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

func firstWeekdayMon0(y, m int) int {
	wd := int(time.Date(y, time.Month(m), 1, 0, 0, 0, 0, time.UTC).Weekday())
	// Go Sunday=0..Saturday=6 -> Mon=0..Sun=6
	return (wd + 6) % 7
}

// Draw renders the interactive Calendar DatePicker inside r and returns true if selection changed.
func (dp *DatePicker) Draw(u *render.UIBuilder, th *core.ThemePalette, in *core.InputSnapshot, r core.Rect, accent core.Color) bool {
	if dp == nil || u == nil || in == nil {
		return false
	}
	if dp.ViewYear <= 0 || dp.ViewMonth < 1 || dp.ViewMonth > 12 {
		now := time.Now()
		dp.ViewYear, dp.ViewMonth = now.Year(), int(now.Month())
		if dp.TodayY <= 0 {
			dp.TodayY, dp.TodayM, dp.TodayD = dp.ViewYear, dp.ViewMonth, now.Day()
		}
	}
	x, y, w, h := r.X, r.Y, r.W, r.H
	th = core.ResolveTheme(th)
	loc := i18n.Resolve(dp.I18n)
	changed := false
	mx, my := float32(in.MouseX), float32(in.MouseY)

	// Header row: [<]   Month YYYY   [>] [Today]
	prevR := core.Rect{X: x, Y: y, W: 28, H: 26}
	nextR := core.Rect{X: x + w - 98, Y: y, W: 28, H: 26}
	todayR := core.Rect{X: x + w - 64, Y: y, W: 64, H: 26}

	drawNavBtn := func(r core.Rect, lbl string) bool {
		hov := r.Contains(mx, my)
		bg := th.SecBg1
		bdr := th.Border
		if hov {
			bg = th.SecHover1
			bdr = accent
		}
		u.Rect(r.X, r.Y, r.W, r.H, bg, bg, bdr, 6, 1)
		tw, _ := render.MeasureText(lbl, core.FontBold, 11, u.Scale)
		u.Text(r.X+(r.W-tw)*0.5, r.Y+6, core.FontBold, 11, th.TextPrimary, lbl)
		return hov && in.Clicked
	}

	if drawNavBtn(prevR, "<") {
		dp.ViewMonth--
		if dp.ViewMonth < 1 {
			dp.ViewMonth = 12
			dp.ViewYear--
		}
	}
	if drawNavBtn(nextR, ">") {
		dp.ViewMonth++
		if dp.ViewMonth > 12 {
			dp.ViewMonth = 1
			dp.ViewYear++
		}
	}
	if drawNavBtn(todayR, loc.T("datepicker.today")) {
		dp.ViewYear, dp.ViewMonth = dp.TodayY, dp.TodayM
		dp.SelYear, dp.SelMonth, dp.SelDay = dp.TodayY, dp.TodayM, dp.TodayD
		changed = true
	}

	dp.sb.Reset()
	dp.sb.Str(loc.T(dpMonthKeys[dp.ViewMonth-1]))
	dp.sb.Byte(' ')
	dp.sb.Int(dp.ViewYear)
	u.Text(x+36, y+5, core.FontBold, 13, th.TextPrimary, dp.sb.StringUnsafe())

	// Weekday header
	cellW := w / 7.0
	wy := y + 34
	for i := range 7 {
		col := th.TextMuted
		if i >= 5 {
			col = accent
		}
		wdLbl := loc.T(dpWeekdayKeys[i])
		tw, _ := render.MeasureText(wdLbl, core.FontBold, 11, u.Scale)
		u.Text(x+float32(i)*cellW+(cellW-tw)*0.5, wy, core.FontBold, 11, col, wdLbl)
	}

	// Day grid (up to 6 rows)
	startCol := firstWeekdayMon0(dp.ViewYear, dp.ViewMonth)
	totalDays := daysInMonth(dp.ViewYear, dp.ViewMonth)
	gridY := wy + 22
	cellH := (h - 62) / 6.0
	if cellH < 24 {
		cellH = 24
	}
	if cellH > 32 {
		cellH = 32
	}

	for day := 1; day <= totalDays; day++ {
		idx := startCol + day - 1
		row := idx / 7
		col := idx % 7
		cr := core.Rect{
			X: x + float32(col)*cellW + 2,
			Y: gridY + float32(row)*cellH + 1,
			W: cellW - 4,
			H: cellH - 2,
		}
		isSel := dp.ViewYear == dp.SelYear && dp.ViewMonth == dp.SelMonth && day == dp.SelDay
		isToday := dp.ViewYear == dp.TodayY && dp.ViewMonth == dp.TodayM && day == dp.TodayD
		hov := cr.Contains(mx, my)

		if isSel {
			u.Rect(cr.X, cr.Y, cr.W, cr.H, accent, accent, accent, 6, 1)
		} else if hov {
			u.Rect(cr.X, cr.Y, cr.W, cr.H, th.RowHover1, th.RowHover2, accent, 6, 1)
		} else if isToday {
			u.Rect(cr.X, cr.Y, cr.W, cr.H, th.SurfaceSub, th.SurfaceSub, accent, 6, 1.2)
		}

		txtCol := th.TextPrimary
		if isSel {
			txtCol = th.AccentText
		} else if col >= 5 {
			txtCol = th.TextSecondary
		}
		lbl := dayStrTable[day]
		tw, _ := render.MeasureText(lbl, core.FontSans, 12, u.Scale)
		u.Text(cr.X+(cr.W-tw)*0.5, cr.Y+(cr.H-14)*0.5, core.FontSans, 12, txtCol, lbl)

		if hov && in.Clicked {
			dp.SelYear = dp.ViewYear
			dp.SelMonth = dp.ViewMonth
			dp.SelDay = day
			changed = true
		}
	}
	return changed
}
