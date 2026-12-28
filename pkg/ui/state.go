package ui

import (
	"encoding/json"
	"os"

	"github.com/VolodyaKraplych/tiven/pkg/widgets"
)

// stateStore holds serializable UI state persisted across tiven dev restarts.
type stateStore struct {
	Ints    map[string]int     `json:"ints,omitempty"`
	Floats  map[string]float32 `json:"floats,omitempty"`
	Bools   map[string]bool    `json:"bools,omitempty"`
	Strings map[string]string  `json:"strings,omitempty"`
}

func newStateStore() *stateStore {
	return &stateStore{
		Ints:    make(map[string]int),
		Floats:  make(map[string]float32),
		Bools:   make(map[string]bool),
		Strings: make(map[string]string),
	}
}

// loadStateFile reads a stateStore JSON file, returning an empty store if missing.
func loadStateFile(path string) (*stateStore, error) {
	if path == "" {
		return newStateStore(), nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return newStateStore(), nil
		}
		return newStateStore(), err
	}
	st := newStateStore()
	if err := json.Unmarshal(data, st); err != nil {
		return newStateStore(), err
	}
	if st.Ints == nil {
		st.Ints = make(map[string]int)
	}
	if st.Floats == nil {
		st.Floats = make(map[string]float32)
	}
	if st.Bools == nil {
		st.Bools = make(map[string]bool)
	}
	if st.Strings == nil {
		st.Strings = make(map[string]string)
	}
	return st, nil
}

// saveStateFile writes st atomically as JSON to path.
func saveStateFile(path string, st *stateStore) error {
	if path == "" || st == nil {
		return nil
	}
	data, err := json.Marshal(st)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

type stateKind uint8

const (
	stateInt stateKind = iota + 1
	stateBool
	stateFloat
	stateScroll
	stateTextInput
)

type stateBinding struct {
	key    string
	kind   stateKind
	iPtr   *int
	bPtr   *bool
	fPtr   *float32
	svPtr  *widgets.ScrollView
	tiPtr  *widgets.TextInput
	restor bool
}

func (c *Context) findBinding(key string, kind stateKind) bool {
	for i := range c.stateBindings {
		if c.stateBindings[i].kind == kind && c.stateBindings[i].key == key {
			return true
		}
	}
	return false
}

// PersistInt restores *ptr from TIVEN_STATE_FILE on first call and saves it on shutdown.
func (c *Context) PersistInt(key string, ptr *int) {
	if c == nil || ptr == nil || key == "" || c.findBinding(key, stateInt) {
		return
	}
	if c.stateStore != nil {
		if v, ok := c.stateStore.Ints[key]; ok {
			*ptr = v
		}
	}
	c.stateBindings = append(c.stateBindings, stateBinding{key: key, kind: stateInt, iPtr: ptr, restor: true})
}

// PersistBool restores *ptr from TIVEN_STATE_FILE on first call and saves it on shutdown.
func (c *Context) PersistBool(key string, ptr *bool) {
	if c == nil || ptr == nil || key == "" || c.findBinding(key, stateBool) {
		return
	}
	if c.stateStore != nil {
		if v, ok := c.stateStore.Bools[key]; ok {
			*ptr = v
		}
	}
	c.stateBindings = append(c.stateBindings, stateBinding{key: key, kind: stateBool, bPtr: ptr, restor: true})
}

// PersistFloat restores *ptr from TIVEN_STATE_FILE on first call and saves it on shutdown.
func (c *Context) PersistFloat(key string, ptr *float32) {
	if c == nil || ptr == nil || key == "" || c.findBinding(key, stateFloat) {
		return
	}
	if c.stateStore != nil {
		if v, ok := c.stateStore.Floats[key]; ok {
			*ptr = v
		}
	}
	c.stateBindings = append(c.stateBindings, stateBinding{key: key, kind: stateFloat, fPtr: ptr, restor: true})
}

// PersistScroll restores sv.OffsetY/TargetY from TIVEN_STATE_FILE on first call.
func (c *Context) PersistScroll(key string, sv *widgets.ScrollView) {
	if c == nil || sv == nil || key == "" || c.findBinding(key, stateScroll) {
		return
	}
	if c.stateStore != nil {
		if v, ok := c.stateStore.Floats[key]; ok && v >= 0 {
			sv.OffsetY = v
			sv.TargetY = v
		}
	}
	c.stateBindings = append(c.stateBindings, stateBinding{key: key, kind: stateScroll, svPtr: sv, restor: true})
}

// PersistTextInput restores ti value from TIVEN_STATE_FILE on first call.
func (c *Context) PersistTextInput(key string, ti *widgets.TextInput) {
	if c == nil || ti == nil || key == "" || c.findBinding(key, stateTextInput) {
		return
	}
	if c.stateStore != nil {
		if v, ok := c.stateStore.Strings[key]; ok {
			ti.SetValue(v)
		}
	}
	c.stateBindings = append(c.stateBindings, stateBinding{key: key, kind: stateTextInput, tiPtr: ti, restor: true})
}

// SaveState snapshots all registered Persist* bindings into stateFile (no-op if unset).
func (c *Context) SaveState() {
	if c == nil || c.stateFile == "" {
		return
	}
	if c.stateStore == nil {
		c.stateStore = newStateStore()
	}
	for i := range c.stateBindings {
		b := &c.stateBindings[i]
		switch b.kind {
		case stateInt:
			if b.iPtr != nil {
				c.stateStore.Ints[b.key] = *b.iPtr
			}
		case stateBool:
			if b.bPtr != nil {
				c.stateStore.Bools[b.key] = *b.bPtr
			}
		case stateFloat:
			if b.fPtr != nil {
				c.stateStore.Floats[b.key] = *b.fPtr
			}
		case stateScroll:
			if b.svPtr != nil {
				c.stateStore.Floats[b.key] = b.svPtr.OffsetY
			}
		case stateTextInput:
			if b.tiPtr != nil {
				c.stateStore.Strings[b.key] = b.tiPtr.Value()
			}
		}
	}
	_ = saveStateFile(c.stateFile, c.stateStore)
}
