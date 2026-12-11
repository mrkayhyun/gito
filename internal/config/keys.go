package config

import (
	"fmt"
	"sort"
	"strings"
)

// Screen names accepted in the "keys" config section.
const ScreenMenu = "menu"

// Keys maps a screen name to its action overrides, and each action to the
// keys that trigger it. Key names use Bubble Tea's spelling ("q", "ctrl+n",
// "enter", "up", "G"). An overridden action replaces its default keys.
//
//	"keys": {"menu": {"quit": ["q"], "down": ["j", "down"]}}
type Keys map[string]map[string][]string

// defaultKeys holds the built-in bindings for every configurable screen.
var defaultKeys = map[string]map[string][]string{
	ScreenMenu: {
		"quit":   {"q", "esc"},
		"up":     {"up", "k", "ctrl+p"},
		"down":   {"down", "j", "ctrl+n"},
		"top":    {"g"},
		"bottom": {"G"},
		"select": {"enter", "l", "right"},
	},
}

// reservedKeys cannot be bound on a screen because the screen handles them
// itself. ctrl+c always quits; the menu uses digits for quick selection.
var reservedKeys = map[string][]string{
	ScreenMenu: {"ctrl+c", "0", "1", "2", "3", "4", "5", "6", "7", "8", "9"},
}

// Keymap is a validated set of bindings: screen -> action -> keys.
type Keymap struct {
	bindings map[string]map[string][]string
}

// DefaultKeymap returns the built-in bindings.
func DefaultKeymap() *Keymap {
	km, _ := BuildKeymap(nil) // defaults are conflict-free (covered by tests)
	return km
}

// BuildKeymap applies overrides on top of the defaults and validates the
// result. It returns an error for an unknown screen or action, an empty or
// reserved key, or a key bound to two actions on the same screen. The same key
// on different screens is not a conflict.
func BuildKeymap(overrides Keys) (*Keymap, error) {
	for _, screen := range sortedKeys(overrides) {
		defs, ok := defaultKeys[screen]
		if !ok {
			return nil, fmt.Errorf("keys: unknown screen %q (want one of %s)", screen, strings.Join(sortedKeys(defaultKeys), ", "))
		}
		for _, action := range sortedKeys(overrides[screen]) {
			if _, ok := defs[action]; !ok {
				return nil, fmt.Errorf("keys.%s: unknown action %q (want one of %s)", screen, action, strings.Join(sortedKeys(defs), ", "))
			}
		}
	}

	km := &Keymap{bindings: map[string]map[string][]string{}}
	for _, screen := range sortedKeys(defaultKeys) {
		merged := map[string][]string{}
		for action, keys := range defaultKeys[screen] {
			merged[action] = keys
		}
		for action, keys := range overrides[screen] {
			merged[action] = keys
		}

		owner := map[string]string{} // key -> action
		for _, action := range sortedKeys(merged) {
			keys := merged[action]
			if len(keys) == 0 {
				return nil, fmt.Errorf("keys.%s.%s: at least one key is required", screen, action)
			}
			for i, k := range keys {
				k = strings.TrimSpace(k)
				if k == "" {
					return nil, fmt.Errorf("keys.%s.%s: empty key", screen, action)
				}
				if contains(reservedKeys[screen], k) {
					return nil, fmt.Errorf("keys.%s.%s: key %q is reserved", screen, action, k)
				}
				if prev, dup := owner[k]; dup {
					if prev == action {
						return nil, fmt.Errorf("keys.%s.%s: key %q listed twice", screen, action, k)
					}
					a, b := prev, action
					if a > b {
						a, b = b, a
					}
					return nil, fmt.Errorf("keys.%s: key %q is bound to both %q and %q", screen, k, a, b)
				}
				owner[k] = action
				keys = append([]string(nil), keys...)
				keys[i] = k
				merged[action] = keys
			}
		}
		km.bindings[screen] = merged
	}
	return km, nil
}

// Matches reports whether key triggers action on screen.
func (km *Keymap) Matches(screen, action, key string) bool {
	return contains(km.bindings[screen][action], key)
}

// Keys returns the keys bound to action on screen.
func (km *Keymap) Keys(screen, action string) []string {
	return append([]string(nil), km.bindings[screen][action]...)
}

// Keymap builds the key bindings from the config's "keys" section, returning
// an error when the section is invalid or has conflicting keys.
func (c Config) Keymap() (*Keymap, error) { return BuildKeymap(c.Keys) }

// LoadKeymap reads the config file gito uses (see Path) and builds its key
// bindings. Unlike Load, a malformed file or invalid keys are returned as an
// error instead of being ignored.
func LoadKeymap() (*Keymap, error) {
	path, err := Path()
	if err != nil {
		return DefaultKeymap(), nil // no config location: use the defaults
	}
	cfg, err := Read(path)
	if err != nil {
		return nil, err
	}
	km, err := cfg.Keymap()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return km, nil
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
