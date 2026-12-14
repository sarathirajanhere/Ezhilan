package main

import "testing"

func TestSumInts(t *testing.T) {
	tests := []struct {
		nums []int
		want int
	}{
		{[]int{1, 2, 3, 4, 5}, 15},
		{[]int{10, 20, 30}, 60},
		{[]int{0}, 0},
		{[]int{5, 5, 5, 5}, 20},
		{[]int{}, 0},
	}
	for _, tt := range tests {
		if got := SumInts(tt.nums); got != tt.want {
			t.Errorf("SumInts(%v) = %d, want %d", tt.nums, got, tt.want)
		}
	}
}