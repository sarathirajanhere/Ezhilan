package main

import "fmt"

// GetValue returns the Value field of a Config pointer.
// BUG: nil pointer dereference when cfg is nil.
func GetValue(cfg *Config) int {
	if cfg == nil {
		return 0
	}
	return cfg.Value
}

type Config struct {
	Value int
}

func main() {
	var c *Config
	fmt.Println(GetValue(c))
}