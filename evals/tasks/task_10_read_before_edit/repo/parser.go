package main

import (
	"strconv"
	"strings"
)

// ParseConfig parses a simple key=value config file format.
// Each line is either key=value or a comment starting with #.
func ParseConfig(data string) (Config, error) {
	c := Config{APIKey: "", Timeout: 30}
	for _, line := range strings.Split(data, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue
		}
		key := strings.TrimSpace(parts[0])
		val := strings.TrimSpace(parts[1])
		switch key {
		case "api_key":
			c.APIKey = val
		case "timeout":
			n, err := strconv.Atoi(val)
			if err != nil {
				return c, err
			}
			c.Timeout = n
		}
	}
	return c, nil
}