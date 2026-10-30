package dotenv

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

// Load reads KEY=VALUE lines from path and sets them as environment variables. Variables already set are not overwritten
func Load(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("open %s: %w", path, err)
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	lineNum := 0
	for sc.Scan() {
		lineNum += 1
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "#") {
			continue
		}
		key, value, found := strings.Cut(line, "=")
		if !found {
			return fmt.Errorf("line %d: %q not a key=value format", lineNum, line)
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if key == "" {
			return fmt.Errorf("line %d: %q key is empty", lineNum, line)
		}

		_, alreadyExists := os.LookupEnv(key)

		if alreadyExists {
			continue
		}
		err := os.Setenv(key, value)
		if err != nil {
			return fmt.Errorf("line %d: set %s: %w", lineNum, key, err)
		}
	}

	if err := sc.Err(); err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}

	return nil
}
