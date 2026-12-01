package store

import (
	"fmt"

	"github.com/BurntSushi/toml"
)

// AutoMoveToDoneSource tells which file decided the effective
// auto-move-to-done option.
type AutoMoveToDoneSource string

const (
	AutoMoveToDoneProject AutoMoveToDoneSource = "project" // .kanban/config.toml
	AutoMoveToDoneGlobal  AutoMoveToDoneSource = "global"  // the user config file
	AutoMoveToDoneDefault AutoMoveToDoneSource = "default" // no file sets it: true
)

// ResolveAutoMoveToDone returns the effective auto-move-to-done value and where it
// comes from: the project config wins, then the user config, then the default
// true. A key missing in a file defers to the next level. Unlike the other
// user preferences, a non-boolean value in the user config is an
// error. The user file is read and validated on every call, even when the
// project wins.
func ResolveAutoMoveToDone(project Config) (bool, AutoMoveToDoneSource, error) {
	v, ok, err := loadUserAutoMoveToDone() // always validated, even when the project wins
	if err != nil {
		return true, AutoMoveToDoneDefault, err
	}
	if project.AutoMoveToDoneSet {
		return project.AutoMoveToDone, AutoMoveToDoneProject, nil
	}
	if ok {
		return v, AutoMoveToDoneGlobal, nil
	}
	return true, AutoMoveToDoneDefault, nil
}

// loadUserAutoMoveToDone reads the option from the user config. A
// missing or unparsable file, or a missing key, reports not set, as for the
// other preferences; only a non-boolean value is an error.
func loadUserAutoMoveToDone() (value, set bool, err error) {
	path, perr := userConfigPath()
	if perr != nil {
		return false, false, nil
	}
	var raw map[string]any
	if _, derr := toml.DecodeFile(path, &raw); derr != nil {
		return false, false, nil
	}
	if _, old := raw["auto_move_forward"]; old {
		return false, false, legacyKeyError(path)
	}
	v, present := raw["auto_move_to_done"]
	if !present {
		return false, false, nil
	}
	b, ok := v.(bool)
	if !ok {
		return false, false, fmt.Errorf("%s: invalid auto_move_to_done %#v: use true or false", path, v)
	}
	return b, true, nil
}
