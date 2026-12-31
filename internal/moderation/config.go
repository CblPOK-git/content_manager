package moderation

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
)

// Config is the moderation config file.
type Config struct {
	Labels []Label `json:"labels"` // in the order of the buttons
	// For how many days a label can be changed; 0 is without a limit.
	EditDays int `json:"edit_days"`
}

// Label is one of the marks a moderator can give to a post. What they are is up to
// the config file: the code does not know any of them.
type Label struct {
	Key   string `json:"key"`   // stored in the database, so it should not change
	Title string `json:"title"` // what the button says
}

// keyRe keeps a key short: a button carries two of them in 64 bytes.
var keyRe = regexp.MustCompile(`^[a-z0-9_]{1,16}$`)

// LoadConfig reads and checks the config file, JSON.
func LoadConfig(path string) (Config, error) {
	f, err := os.Open(path)
	if err != nil {
		return Config{}, fmt.Errorf("open moderation config: %w", err)
	}
	defer f.Close()

	var c Config
	dec := json.NewDecoder(f)
	dec.DisallowUnknownFields() // a misspelled edit_days would mean no limit
	if err := dec.Decode(&c); err != nil {
		return Config{}, fmt.Errorf("moderation config %s: %w", path, err)
	}
	if err := checkLabels(c.Labels); err != nil {
		return Config{}, fmt.Errorf("moderation config %s: %w", path, err)
	}
	if c.EditDays < 0 {
		return Config{}, fmt.Errorf("moderation config %s: edit_days is negative", path)
	}
	return c, nil
}

func checkLabels(labels []Label) error {
	if len(labels) == 0 {
		return errors.New("no labels")
	}
	for i, l := range labels {
		if !keyRe.MatchString(l.Key) {
			return fmt.Errorf("key %q: want 1-16 of a-z, 0-9 and _", l.Key)
		}
		if l.Title == "" {
			return fmt.Errorf("label %q has no title", l.Key)
		}
		if slices.ContainsFunc(labels[:i], func(o Label) bool { return o.Key == l.Key }) {
			return fmt.Errorf("label %q is listed twice", l.Key)
		}
	}
	return nil
}
