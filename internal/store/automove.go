package store

import (
	"fmt"

	"github.com/BurntSushi/toml"
)

// AutoMoveSource tells which file decided the effective auto_move.
type AutoMoveSource string

const (
	AutoMoveProject AutoMoveSource = "project" // .kanban/config.toml
	AutoMoveGlobal  AutoMoveSource = "global"  // the user config file
	AutoMoveDefault AutoMoveSource = "default" // no file sets it: true
)

// ResolveAutoMove returns the effective auto_move and where it comes from:
// the project config wins, then the user config, then the default true. A key
// missing in a file defers to the next level. Unlike the other user
// preferences, a non-boolean auto_move in the user config is an error. The
// user file is read and validated on every call, even when the project wins.
func ResolveAutoMove(project Config) (bool, AutoMoveSource, error) {
	v, ok, err := loadUserAutoMove() // always validated, even when the project wins
	if err != nil {
		return true, AutoMoveDefault, err
	}
	if project.AutoMoveSet {
		return project.AutoMove, AutoMoveProject, nil
	}
	if ok {
		return v, AutoMoveGlobal, nil
	}
	return true, AutoMoveDefault, nil
}

// loadUserAutoMove reads auto_move from the user config. A missing or
// unparsable file, or a missing key, reports not set, as for the other
// preferences; only a non-boolean value is an error.
func loadUserAutoMove() (value, set bool, err error) {
	path, perr := userConfigPath()
	if perr != nil {
		return false, false, nil
	}
	var raw map[string]any
	if _, derr := toml.DecodeFile(path, &raw); derr != nil {
		return false, false, nil
	}
	v, present := raw["auto_move"]
	if !present {
		return false, false, nil
	}
	b, ok := v.(bool)
	if !ok {
		return false, false, fmt.Errorf("%s: invalid auto_move %#v: use true or false", path, v)
	}
	return b, true, nil
}
