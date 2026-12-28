package ui

import (
	"path/filepath"
	"testing"

	"github.com/VolodyaKraplych/tiven/pkg/widgets"
)

func TestStateStoreRoundTripAndZeroAllocPersist(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")

	tab := 3
	vsync := false
	ratio := float32(0.65)
	sv := widgets.NewScrollView()
	sv.OffsetY = 142.5
	ti := widgets.NewTextInput("Name", 13)
	ti.SetValue("tiven-hot")

	c1 := &Context{stateFile: path, stateStore: newStateStore()}
	c1.PersistInt("tab", &tab)
	c1.PersistBool("vsync", &vsync)
	c1.PersistFloat("ratio", &ratio)
	c1.PersistScroll("scroll", sv)
	c1.PersistTextInput("name", ti)

	// Steady-state Persist* calls must perform 0 heap allocations.
	allocs := testing.AllocsPerRun(200, func() {
		c1.PersistInt("tab", &tab)
		c1.PersistBool("vsync", &vsync)
		c1.PersistFloat("ratio", &ratio)
		c1.PersistScroll("scroll", sv)
		c1.PersistTextInput("name", ti)
	})
	if allocs != 0 {
		t.Fatalf("Persist* steady-state allocated %.2f times/run, expected 0", allocs)
	}

	c1.SaveState()

	st2, err := loadStateFile(path)
	if err != nil {
		t.Fatalf("loadStateFile: %v", err)
	}
	var tab2 int
	vsync2 := true
	var ratio2 float32
	sv2 := widgets.NewScrollView()
	ti2 := widgets.NewTextInput("Name", 13)

	c2 := &Context{stateFile: path, stateStore: st2}
	c2.PersistInt("tab", &tab2)
	c2.PersistBool("vsync", &vsync2)
	c2.PersistFloat("ratio", &ratio2)
	c2.PersistScroll("scroll", sv2)
	c2.PersistTextInput("name", ti2)

	if tab2 != 3 || vsync2 != false || ratio2 != 0.65 || sv2.OffsetY != 142.5 || ti2.Value() != "tiven-hot" {
		t.Fatalf("restored mismatch: tab=%d vsync=%v ratio=%v scroll=%v name=%q",
			tab2, vsync2, ratio2, sv2.OffsetY, ti2.Value())
	}
}
