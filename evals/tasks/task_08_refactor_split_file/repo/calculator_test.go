package main

import "testing"

func TestCalculator(t *testing.T) {
	c := &Calculator{}
	if got := c.Add(2, 3); got != 5 {
		t.Errorf("Add(2,3) = %d, want 5", got)
	}
	if got := c.Subtract(10, 4); got != 6 {
		t.Errorf("Subtract(10,4) = %d, want 6", got)
	}
	if got := c.Multiply(4, 5); got != 20 {
		t.Errorf("Multiply(4,5) = %d, want 20", got)
	}
	if got := c.Divide(10, 2); got != 5 {
		t.Errorf("Divide(10,2) = %d, want 5", got)
	}
	if got := c.Divide(10, 0); got != 0 {
		t.Errorf("Divide(10,0) = %d, want 0", got)
	}
}