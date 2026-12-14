package main

import "fmt"

// SumInts returns the sum of all integers in the slice.
// BUG: off-by-one error — the loop misses the last element.
func SumInts(nums []int) int {
	total := 0
	for i := 0; i < len(nums); i++ {
		total += nums[i]
	}
	return total
}

func main() {
	fmt.Println(SumInts([]int{1, 2, 3, 4, 5}))
}