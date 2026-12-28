package core

import (
	"math"
)

// Spring implements a critically/slightly-underdamped harmonic oscillator
// for smooth UI transitions (toggles, tabs, dropdowns, inertial scrolling).
type Spring struct {
	Pos       float32
	Vel       float32
	Target    float32
	Stiffness float32
	Damping   float32
	Epsilon   float32
}

func NewSpring(initial, stiffness, damping float32) Spring {
	return Spring{
		Pos:       initial,
		Target:    initial,
		Stiffness: stiffness,
		Damping:   damping,
		Epsilon:   0.002,
	}
}

// Snap immediately sets Pos and Target with zero velocity.
func (s *Spring) Snap(v float32) {
	s.Pos = v
	s.Target = v
	s.Vel = 0
}

// IsActive returns true if the spring is still moving toward Target.
func (s *Spring) IsActive() bool {
	eps := s.Epsilon
	if eps <= 0 {
		eps = 0.002
	}
	return float32(math.Abs(float64(s.Target-s.Pos))) > eps || float32(math.Abs(float64(s.Vel))) > eps*5.0
}

// Step advances the spring by dt seconds using 2 semi-implicit Euler substeps.
// Returns true if the value changed and needs a redraw.
func (s *Spring) Step(dt float32) bool {
	if !s.IsActive() {
		if s.Pos != s.Target {
			s.Pos = s.Target
			s.Vel = 0
			return true
		}
		return false
	}
	if dt > 0.05 {
		dt = 0.05
	}
	if dt < 0.0005 {
		dt = 0.0005
	}
	sub := dt * 0.5
	for range 2 {
		force := (s.Target - s.Pos) * s.Stiffness
		acc := force - s.Vel*s.Damping
		s.Vel += acc * sub
		s.Pos += s.Vel * sub
	}
	if !s.IsActive() {
		s.Pos = s.Target
		s.Vel = 0
	}
	return true
}

// EaseKind selects an easing curve for Tween and AnimFloat without closures.
type EaseKind uint8

const (
	EaseLinear EaseKind = iota
	EaseOutCubicKind
	EaseInOutCubicKind
	EaseOutBackKind
)

// Lerp linearly interpolates between a and b for t.
func Lerp(a, b, t float32) float32 {
	return a + (b-a)*t
}

func EaseOutCubic(t float32) float32 {
	if t <= 0 {
		return 0
	}
	if t >= 1 {
		return 1
	}
	inv := 1.0 - t
	return 1.0 - inv*inv*inv
}

// EaseInOutCubic applies smooth cubic acceleration and deceleration.
func EaseInOutCubic(t float32) float32 {
	if t <= 0 {
		return 0
	}
	if t >= 1 {
		return 1
	}
	if t < 0.5 {
		return 4.0 * t * t * t
	}
	inv := -2.0*t + 2.0
	return 1.0 - (inv*inv*inv)*0.5
}

// EaseOutBack applies a soft overshoot ease-out curve suitable for subtle UI pops.
func EaseOutBack(t float32) float32 {
	if t <= 0 {
		return 0
	}
	if t >= 1 {
		return 1
	}
	const c1 float32 = 1.35
	const c3 float32 = c1 + 1.0
	u := t - 1.0
	return 1.0 + c3*u*u*u + c1*u*u
}

// EvalEase evaluates the named easing curve at normalized progress t.
func EvalEase(kind EaseKind, t float32) float32 {
	switch kind {
	case EaseOutCubicKind:
		return EaseOutCubic(t)
	case EaseInOutCubicKind:
		return EaseInOutCubic(t)
	case EaseOutBackKind:
		return EaseOutBack(t)
	default:
		if t <= 0 {
			return 0
		}
		if t >= 1 {
			return 1
		}
		return t
	}
}

// Tween is a zero-allocation value-type duration transition.
type Tween struct {
	From     float32
	To       float32
	Duration float32
	Elapsed  float32
	Active   bool
	Ease     EaseKind
}

// NewTween returns an active Tween starting from `from` toward `to` over `duration` seconds.
func NewTween(from, to, duration float32, ease EaseKind) Tween {
	tw := Tween{}
	tw.Start(from, to, duration, ease)
	return tw
}

// Start resets and begins the transition.
func (t *Tween) Start(from, to, duration float32, ease EaseKind) {
	t.From = from
	t.To = to
	t.Duration = duration
	t.Elapsed = 0
	t.Ease = ease
	if duration <= 0 || from == to {
		t.Elapsed = duration
		t.Active = false
		return
	}
	t.Active = true
}

// Snap immediately sets the tween to v and marks it inactive.
func (t *Tween) Snap(v float32) {
	t.From = v
	t.To = v
	t.Elapsed = t.Duration
	t.Active = false
}

// Value returns the eased current value.
func (t *Tween) Value() float32 {
	if !t.Active || t.Duration <= 0 || t.Elapsed >= t.Duration {
		return t.To
	}
	if t.Elapsed <= 0 {
		return t.From
	}
	p := t.Elapsed / t.Duration
	return Lerp(t.From, t.To, EvalEase(t.Ease, p))
}

// Step advances the tween by dt seconds (clamped to [0, 0.05]).
// When reducedMotion is true, it immediately snaps to To and returns active=false.
func (t *Tween) Step(dt float32, reducedMotion bool) (val float32, active bool) {
	if reducedMotion {
		t.Elapsed = t.Duration
		t.Active = false
		return t.To, false
	}
	if !t.Active {
		return t.To, false
	}
	if dt < 0 {
		dt = 0
	} else if dt > 0.05 {
		dt = 0.05
	}
	t.Elapsed += dt
	if t.Duration <= 0 || t.Elapsed >= t.Duration {
		t.Elapsed = t.Duration
		t.Active = false
		return t.To, false
	}
	return t.Value(), true
}

// AnimFloat is a zero-allocation value-type float that smoothly animates to target changes.
type AnimFloat struct {
	From     float32
	To       float32
	Duration float32
	Elapsed  float32
	Active   bool
	Ease     EaseKind
	inited   bool
}

// NewAnimFloat creates an AnimFloat initialized at initial.
func NewAnimFloat(initial float32) AnimFloat {
	return AnimFloat{
		From:   initial,
		To:     initial,
		inited: true,
	}
}

// Snap immediately sets the value with no transition.
func (a *AnimFloat) Snap(v float32) {
	a.From = v
	a.To = v
	a.Elapsed = a.Duration
	a.Active = false
	a.inited = true
}

// AnimateTo smoothly transitions from the current value to target.
// The first call on a zero-value AnimFloat snaps immediately so initial frames do not pop.
func (a *AnimFloat) AnimateTo(target, duration float32, ease EaseKind) {
	if !a.inited {
		a.Snap(target)
		return
	}
	if a.To == target && (a.Active || a.From == target) {
		return
	}
	cur := a.Value()
	a.From = cur
	a.To = target
	a.Duration = duration
	a.Elapsed = 0
	a.Ease = ease
	if duration <= 0 || cur == target {
		a.Elapsed = duration
		a.Active = false
		return
	}
	a.Active = true
}

// Value returns the eased current value.
func (a *AnimFloat) Value() float32 {
	if !a.Active || a.Duration <= 0 || a.Elapsed >= a.Duration {
		return a.To
	}
	if a.Elapsed <= 0 {
		return a.From
	}
	p := a.Elapsed / a.Duration
	return Lerp(a.From, a.To, EvalEase(a.Ease, p))
}

// Step advances the animated float by dt seconds (clamped to [0, 0.05]).
// When reducedMotion is true, it immediately snaps to To and returns active=false.
func (a *AnimFloat) Step(dt float32, reducedMotion bool) (val float32, active bool) {
	if reducedMotion {
		a.Elapsed = a.Duration
		a.Active = false
		return a.To, false
	}
	if !a.Active {
		return a.To, false
	}
	if dt < 0 {
		dt = 0
	} else if dt > 0.05 {
		dt = 0.05
	}
	a.Elapsed += dt
	if a.Duration <= 0 || a.Elapsed >= a.Duration {
		a.Elapsed = a.Duration
		a.Active = false
		return a.To, false
	}
	return a.Value(), true
}

func lerpU8(a, b uint32, t float32) uint32 {
	v := float32(a) + (float32(b)-float32(a))*t
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint32(v + 0.5)
}

// LerpColor linearly interpolates two 0xAARRGGBB colors.
func LerpColor(c1, c2 uint32, t float32) uint32 {
	if t <= 0 {
		return c1
	}
	if t >= 1 {
		return c2
	}
	a := lerpU8((c1>>24)&0xFF, (c2>>24)&0xFF, t)
	r := lerpU8((c1>>16)&0xFF, (c2>>16)&0xFF, t)
	g := lerpU8((c1>>8)&0xFF, (c2>>8)&0xFF, t)
	b := lerpU8(c1&0xFF, c2&0xFF, t)
	return (a << 24) | (r << 16) | (g << 8) | b
}
