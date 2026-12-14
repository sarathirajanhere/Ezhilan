package main

import "testing"

func TestReverseString(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"a", "a"},
		{"ab", "ba"},
		{"hello", "olleh"},
		{"racecar", "racecar"},
		{"Hello, World!", "!dlroW ,olleH"},
	}
	for _, tt := range tests {
		if got := ReverseString(tt.in); got != tt.want {
			t.Errorf("ReverseString(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}