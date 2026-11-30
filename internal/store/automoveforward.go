package store

import (
	"fmt"

	"github.com/BurntSushi/toml"
)

// AutoMoveForwardSource tells which file decided the effective
// auto_move_forward.
type AutoMoveForwardSource string

const (
	AutoMoveForwardProject AutoMoveForwardSource = "project" // .kanban/config.toml
	AutoMoveForwardGlobal  AutoMoveForwardSource = "global"  // the user config file
	AutoMoveForwardDefault AutoMoveForwardSource = "default" // no file sets it: true
)

// ResolveAutoMoveForward returns the effective auto_move_forward and where it
// comes from: the project config wins, then the user config, then the default
// true. A key missing in a file defers to the next level. Unlike the other
// user preferences, a non-boolean auto_move_forward in the user config is an
// error. The user file is read and validated on every call, even when the
// project wins.
func ResolveAutoMoveForward(project Config) (bool, AutoMoveForwardSource, error) {
	v, ok, err := loadUserAutoMoveForward() // always validated, even when the project wins
	if err != nil {
		return true, AutoMoveForwardDefault, err
	}
	if project.AutoMoveForwardSet {
		return project.AutoMoveForward, AutoMoveForwardProject, nil
	}
	if ok {
		return v, AutoMoveForwardGlobal, nil
	}
	return true, AutoMoveForwardDefault, nil
}

// loadUserAutoMoveForward reads auto_move_forward from the user config. A
// missing or unparsable file, or a missing key, reports not set, as for the
// other preferences; only a non-boolean value is an error.
func loadUserAutoMoveForward() (value, set bool, err error) {
	path, perr := userConfigPath()
	if perr != nil {
		return false, false, nil
	}
	var raw map[string]any
	if _, derr := toml.DecodeFile(path, &raw); derr != nil {
		return false, false, nil
	}
	v, present := raw["auto_move_forward"]
	if !present {
		return false, false, nil
	}
	b, ok := v.(bool)
	if !ok {
		return false, false, fmt.Errorf("%s: invalid auto_move_forward %#v: use true or false", path, v)
	}
	return b, true, nil
}
