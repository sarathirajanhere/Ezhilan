package main

import "strings"

// IsAdmin checks if the username is "admin" (case-insensitive).
func IsAdmin(username string) bool {
	return strings.EqualFold(username, "admin")
}

func main() {
	println(IsAdmin("ADMIN"))
}