package main

import "fmt"

// Calculator provides basic arithmetic operations.
type Calculator struct{}

// Add returns the sum of a and b.
func (c *Calculator) Add(a, b int) int {
	return a + b
}

// Subtract returns the difference of a and b.
func (c *Calculator) Subtract(a, b int) int {
	return a - b
}

// Multiply returns the product of a and b.
func (c *Calculator) Multiply(a, b int) int {
	return a * b
}

// Divide returns the quotient of a and b.
func (c *Calculator) Divide(a, b int) int {
	if b == 0 {
		return 0
	}
	return a / b
}

func main() {
	c := &Calculator{}
	fmt.Println(c.Add(2, 3))
	fmt.Println(c.Multiply(4, 5))
}