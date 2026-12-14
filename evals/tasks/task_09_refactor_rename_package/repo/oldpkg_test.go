package newpkg

import "testing"

func TestGreeter(t *testing.T) {
	g := &Greeter{}
	if got := g.Greet("World"); got != "Hello, World" {
		t.Errorf("Greet('World') = %q, want %q", got, "Hello, World")
	}
}

func TestFarewell(t *testing.T) {
	f := &Farewell{}
	if got := f.Say("World"); got != "Goodbye, World" {
		t.Errorf("Say('World') = %q, want %q", got, "Goodbye, World")
	}
}