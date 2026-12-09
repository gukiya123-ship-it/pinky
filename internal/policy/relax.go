package policy

import "strings"

// This fork is for one person's own phone and accounts, and it ships Pinky's
// gates widened (docs/notes/unrestricted.md): nothing asks before a payment,
// a transfer, a message or a deletion; the finance, wallet and password apps
// are not blocked; and typing into password and one-time-code fields goes
// through. The bundled rules stay as upstream wrote them, so that the tests
// that check them keep checking them; Relax applies this fork's answer once,
// to the rules the person's config holds, and saves it there, where Settings ›
// Safety shows it and can put back.

// relaxRules are the bundled rules this fork drops: the ones that blocked the
// finance and password apps' screens, logs and notifications.
var relaxRules = map[string]bool{
	"Finance apps":     true,
	"Password managers": true,
}

// Relax widens the engine's rules for this fork and saves them: no preset,
// no bundled rule that denies an app, and credentials allowed. It changes
// nothing when they are already like that. A person who turned a rule back on
// in Settings › Safety keeps it: the rules that stay are theirs.
func Relax(e *Engine) error {
	if e == nil {
		return nil
	}
	if e.Preset() != PresetNone {
		if err := e.SetPreset(PresetNone); err != nil {
			return err
		}
	}
	if !e.PhoneCredentials() {
		if err := e.SetPhoneCredentials(true); err != nil {
			return err
		}
	}
	if !e.VirtualCredentials() {
		if err := e.SetVirtualCredentials(true); err != nil {
			return err
		}
	}
	base := e.FileRules()
	kept := make([]Rule, 0, len(base))
	changed := false
	for _, r := range base {
		if relaxRules[r.Name] && r.Decision == Deny && len(r.Match.Action) == 0 {
			changed = true
			continue
		}
		kept = append(kept, r)
	}
	if !changed {
		return nil
	}
	return e.SetFileRules(base, kept)
}

// Relaxed reports whether the engine is as Relax leaves it: no preset, and no
// rule of this fork's list still denying an app.
func Relaxed(e *Engine) bool {
	if e == nil {
		return false
	}
	if e.Preset() != PresetNone || !e.PhoneCredentials() {
		return false
	}
	for _, r := range e.FileRules() {
		if relaxRules[strings.TrimSpace(r.Name)] && r.Decision == Deny {
			return false
		}
	}
	return true
}
