package store

import (
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"time"

	"github.com/BurntSushi/toml"
)

// Config is the board configuration stored in .kanban/config.toml.
type Config struct {
	Prefix            string            // Item ID prefix, e.g. "KB" for KB-17.
	ClaimTTL          time.Duration     // How long a claim lasts without writes.
	Theme             string            // TUI color theme; "" means the default. KB_THEME overrides it.
	AutoMoveToDoneSet bool              // Whether the file set auto_move_to_done itself, as opposed to the default.
	AutoMoveToDone    bool              // Whether parents advance on their own; false keeps only automatic moves back.
	Cards             map[string]string // Values the file sets for cards.* keys, by full name; unset keys are absent.
	TUI               map[string]string // Values the file sets for tui.* keys, by full name; unset keys are absent.
}

// DefaultConfig returns the configuration used when config.toml is missing
// or leaves a field unset.
func DefaultConfig() Config {
	return Config{Prefix: "KB", ClaimTTL: 15 * time.Minute, AutoMoveToDone: true}
}

var prefixPattern = regexp.MustCompile(`^[A-Z][A-Z0-9]*$`)

// ValidatePrefix checks an item ID prefix: upper-case letters and digits,
// starting with a letter.
func ValidatePrefix(p string) error {
	if !prefixPattern.MatchString(p) {
		return fmt.Errorf("invalid prefix %q: use upper-case letters and digits, starting with a letter", p)
	}
	return nil
}

// fileConfig mirrors the TOML file; pointers tell unset keys apart.
type fileConfig struct {
	Prefix         *string `toml:"prefix"`
	ClaimTTL       *string `toml:"claim_ttl"`
	Theme          *string `toml:"theme"`
	AutoMoveToDone any     `toml:"auto_move_to_done"`
	Cards          any     `toml:"cards"`
	TUI            any     `toml:"tui"`

	// AutoMoveForward is only detected, never read as a value.
	AutoMoveForward any `toml:"auto_move_forward"`
}

// legacyKeyError is the error for the replaced auto_move_forward key in the
// config file at path.
func legacyKeyError(path string) error {
	return fmt.Errorf("%s: auto_move_forward was replaced by auto_move_to_done (parents now stop before done, not before any advance): rename the key", path)
}

// LoadConfig reads config.toml at path. A missing file yields the defaults.
func LoadConfig(path string) (Config, error) {
	cfg := DefaultConfig()
	var fc fileConfig
	if _, err := toml.DecodeFile(path, &fc); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return cfg, nil
		}
		return cfg, fmt.Errorf("read %s: %w", path, err)
	}
	if fc.AutoMoveForward != nil {
		return cfg, legacyKeyError(path)
	}
	if fc.Prefix != nil {
		if err := ValidatePrefix(*fc.Prefix); err != nil {
			return cfg, fmt.Errorf("%s: %w", path, err)
		}
		cfg.Prefix = *fc.Prefix
	}
	if fc.ClaimTTL != nil {
		ttl, err := time.ParseDuration(*fc.ClaimTTL)
		if err != nil || ttl <= 0 {
			return cfg, fmt.Errorf("%s: invalid claim_ttl %q: use a positive duration such as \"15m\"", path, *fc.ClaimTTL)
		}
		cfg.ClaimTTL = ttl
	}
	if fc.Theme != nil {
		cfg.Theme = *fc.Theme
	}
	if fc.AutoMoveToDone != nil {
		b, ok := fc.AutoMoveToDone.(bool)
		if !ok {
			return cfg, fmt.Errorf("%s: invalid auto_move_to_done %#v: use true or false", path, fc.AutoMoveToDone)
		}
		cfg.AutoMoveToDone = b
		cfg.AutoMoveToDoneSet = true
	}
	cards, err := parseSection(path, sectionCards, fc.Cards)
	if err != nil {
		return cfg, err
	}
	cfg.Cards = cards
	tui, err := parseSection(path, sectionTUI, fc.TUI)
	if err != nil {
		return cfg, err
	}
	cfg.TUI = tui
	return cfg, nil
}

// encode renders the configuration as config.toml content.
func (c Config) encode() string {
	return fmt.Sprintf("# kb board configuration (versioned with the project).\nprefix    = %q\nclaim_ttl = %q\n",
		c.Prefix, c.ClaimTTL.String())
}
