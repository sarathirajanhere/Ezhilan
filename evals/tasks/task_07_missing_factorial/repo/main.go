package main

// Factorial returns the factorial of n (n!).
func Factorial(n int) int {
	result := 1
	for i := 2; i <= n; i++ {
		result *= i
	}
	return result
}

func main() {
	println(Factorial(5))
}