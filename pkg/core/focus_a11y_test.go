package core

import "testing"

func TestFocusManagerRolesAndZeroAlloc(t *testing.T) {
	var fm FocusManager
	var in InputSnapshot

	// Frame 1: register roles
	fm.BeginFrame(&in, false)
	fm.RegisterWithRole("save_btn", "push-button", "Save")
	fm.RegisterWithRole("name_in", "text", "Project Name")
	fm.EndFrame()

	// Frame 2: Tab focuses first widget
	in.KeyPressed = KeyTab
	fm.BeginFrame(&in, false)
	fm.RegisterWithRole("save_btn", "push-button", "Save")
	fm.RegisterWithRole("name_in", "text", "Project Name")
	fm.EndFrame()

	id, role, label, active := fm.FocusedInfo()
	if !active || id != "save_btn" || role != "push-button" || label != "Save" {
		t.Fatalf("unexpected FocusedInfo: id=%q role=%q label=%q active=%v", id, role, label, active)
	}

	// Frame 3: Shift+Tab wraps to last widget
	in.Mods = ModShift
	fm.BeginFrame(&in, false)
	fm.RegisterWithRole("save_btn", "push-button", "Save")
	fm.RegisterWithRole("name_in", "text", "Project Name")
	fm.EndFrame()

	id, role, label, active = fm.FocusedInfo()
	if !active || id != "name_in" || role != "text" || label != "Project Name" {
		t.Fatalf("unexpected FocusedInfo after Shift+Tab: id=%q role=%q label=%q active=%v", id, role, label, active)
	}

	// Steady-state frame must allocate 0 times
	in = InputSnapshot{}
	allocs := testing.AllocsPerRun(200, func() {
		fm.BeginFrame(&in, false)
		fm.RegisterWithRole("save_btn", "push-button", "Save")
		fm.RegisterWithRole("name_in", "text", "Project Name")
		fm.EndFrame()
		_, _, _, _ = fm.FocusedInfo()
	})
	if allocs != 0 {
		t.Fatalf("FocusManager steady-state allocated %.2f times/run, expected 0", allocs)
	}
}
