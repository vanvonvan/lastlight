package ui

import (
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

// action is something the player does that can be given a key.
type action int

const (
	actLeft action = iota
	actRight
	actBoost
	actBrake
	actLance
	actSlip
	numActions
)

// actionIDs are how actions are saved.
var actionIDs = [numActions]string{"left", "right", "boost", "brake", "lance", "slip"}

var actionLabels = [numActions]string{"Steer left", "Steer right", "Boost (hold)", "Brake (hold)", "Fire the lance", "Slip time"}

// Mouse buttons are named like keys, so either can do anything.
const (
	mouseLeft   = "MouseLeft"
	mouseRight  = "MouseRight"
	mouseMiddle = "MouseMiddle"
)

// binds holds two inputs for each action, by name; "" is none.
type binds [numActions][2]string

func defaultBinds() binds {
	return binds{
		actLeft:  {"A", "ArrowLeft"},
		actRight: {"D", "ArrowRight"},
		actBoost: {"W", "ArrowUp"},
		actBrake: {"S", "ArrowDown"},
		actLance: {"Space", "J"},
		actSlip:  {"ShiftLeft", "K"},
	}
}

// reserved inputs always do the same thing (Escape, full screen, Enter, M
// for mute and P for pause) and can't be given to an action.
func reserved(name string) bool {
	return name == "Escape" || name == "F11" || name == "Enter" || name == "NumpadEnter" || name == "M" || name == "P"
}

// validBind reports whether name is a key or mouse button the game knows.
func validBind(name string) bool {
	switch name {
	case mouseLeft, mouseRight, mouseMiddle:
		return true
	}
	var k ebiten.Key
	return k.UnmarshalText([]byte(name)) == nil && !reserved(name)
}

// loadBinds reads saved controls over the defaults, ignoring anything broken.
func loadBinds(saved map[string][]string) binds {
	b := defaultBinds()
	for a, id := range actionIDs {
		names, ok := saved[id]
		if !ok {
			continue
		}
		var got [2]string
		n := 0
		for _, name := range names {
			if n < 2 && validBind(name) {
				got[n] = name
				n++
			}
		}
		if n > 0 {
			b[a] = got
		}
	}
	// One input does one thing: later uses of a name lose it.
	seen := map[string]bool{}
	for a := range b {
		for s := range b[a] {
			if n := b[a][s]; n != "" {
				if seen[n] {
					b[a][s] = ""
				}
				seen[n] = true
			}
		}
	}
	return b
}

func (b binds) save() map[string][]string {
	out := map[string][]string{}
	for a, id := range actionIDs {
		var names []string
		for _, n := range b[a] {
			if n != "" {
				names = append(names, n)
			}
		}
		out[id] = names
	}
	return out
}

// set gives name to slot s of action a. If another slot had it, that slot
// gets what a's slot had, so nothing is left without the input it lost.
func (b *binds) set(a action, s int, name string) {
	old := b[a][s]
	for a2 := range b {
		for s2 := range b[a2] {
			if b[a2][s2] == name {
				b[a2][s2] = old
			}
		}
	}
	b[a][s] = name
}

// clear empties a slot, unless it is the action's only input.
func (b *binds) clear(a action, s int) bool {
	if b[a][1-s] == "" {
		return false
	}
	b[a][s] = ""
	return true
}

// uses reports whether any action has name.
func (b binds) uses(name string) bool {
	for a := range b {
		if b[a][0] == name || b[a][1] == name {
			return true
		}
	}
	return false
}

// bindLabel is how an input is written for people.
func bindLabel(name string) string {
	switch name {
	case "":
		return "—"
	case mouseLeft:
		return "Left click"
	case mouseRight:
		return "Right click"
	case mouseMiddle:
		return "Middle click"
	case "ArrowUp":
		return "↑"
	case "ArrowDown":
		return "↓"
	case "ArrowLeft":
		return "←"
	case "ArrowRight":
		return "→"
	case "ShiftLeft", "ShiftRight":
		return "Shift"
	case "ControlLeft", "ControlRight":
		return "Ctrl"
	case "AltLeft", "AltRight":
		return "Alt"
	case "MetaLeft", "MetaRight":
		return "⌘"
	case "Space":
		return "Space"
	}
	for _, p := range []string{"Digit", "Numpad"} {
		if strings.HasPrefix(name, p) && len(name) == len(p)+1 {
			return name[len(p):]
		}
	}
	return name
}

// label writes an action's inputs, such as "W or ↑".
func (b binds) label(a action) string {
	var parts []string
	for _, n := range b[a] {
		if n != "" {
			parts = append(parts, bindLabel(n))
		}
	}
	return strings.Join(parts, " or ")
}

// short is the first input of an action, for the HUD.
func (b binds) short(a action) string {
	for _, n := range b[a] {
		if n != "" {
			return bindLabel(n)
		}
	}
	return "—"
}

func mouseButton(name string) (ebiten.MouseButton, bool) {
	switch name {
	case mouseLeft:
		return ebiten.MouseButtonLeft, true
	case mouseRight:
		return ebiten.MouseButtonRight, true
	case mouseMiddle:
		return ebiten.MouseButtonMiddle, true
	}
	return 0, false
}

func keyNamed(name string) (ebiten.Key, bool) {
	var k ebiten.Key
	if name == "" || k.UnmarshalText([]byte(name)) != nil {
		return 0, false
	}
	return k, true
}

// held reports whether any input of a is down.
func (b binds) held(a action) bool {
	for _, n := range b[a] {
		if m, ok := mouseButton(n); ok && ebiten.IsMouseButtonPressed(m) {
			return true
		}
		if k, ok := keyNamed(n); ok && ebiten.IsKeyPressed(k) {
			return true
		}
	}
	return false
}

// hit reports whether an input of a went down this tick.
func (b binds) hit(a action) bool {
	for _, n := range b[a] {
		if m, ok := mouseButton(n); ok && inpututil.IsMouseButtonJustPressed(m) {
			return true
		}
		if k, ok := keyNamed(n); ok && inpututil.IsKeyJustPressed(k) {
			return true
		}
	}
	return false
}

// justPressedNames lists the keys and mouse buttons that went down this tick.
func justPressedNames() []string {
	var out []string
	for _, k := range inpututil.AppendJustPressedKeys(nil) {
		if t, err := k.MarshalText(); err == nil {
			out = append(out, string(t))
		}
	}
	for _, n := range []string{mouseLeft, mouseRight, mouseMiddle} {
		if m, _ := mouseButton(n); inpututil.IsMouseButtonJustPressed(m) {
			out = append(out, n)
		}
	}
	return out
}
