package main

import (
	"testing"
)

func TestIsAdmin(t *testing.T) {
	tests := []struct {
		name  string
		want  bool
	}{
		{"admin", true},
		{"ADMIN", true},
		{"Admin", true},
		{"AdMiN", true},
		{"user", false},
		{"", false},
	}
	for _, tt := range tests {
		if got := IsAdmin(tt.name); got != tt.want {
			t.Errorf("IsAdmin(%q) = %v, want %v", tt.name, got, tt.want)
		}
	}
}