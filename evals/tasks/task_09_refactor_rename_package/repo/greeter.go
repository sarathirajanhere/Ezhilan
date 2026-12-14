package newpkg

// Greeter greets a person.
type Greeter struct{}

// Greet returns a greeting message.
func (g *Greeter) Greet(name string) string {
	return "Hello, " + name
}