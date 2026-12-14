package main

import "testing"

func TestGetValue(t *testing.T) {
	tests := []struct {
		cfg   *Config
		want  int
		wantP bool // whether panic is expected
	}{
		{&Config{Value: 42}, 42, false},
		{&Config{Value: 0}, 0, false},
		{nil, 0, false}, // should return 0, not panic
	}
	for _, tt := range tests {
		if tt.cfg == nil {
			// Should return 0, not panic
			got := GetValue(tt.cfg)
			if got != tt.want {
				t.Errorf("GetValue(nil) = %d, want %d", got, tt.want)
			}
		} else {
			if got := GetValue(tt.cfg); got != tt.want {
				t.Errorf("GetValue(%v) = %d, want %d", tt.cfg, got, tt.want)
			}
		}
	}
}