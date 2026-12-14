package newpkg

// Farewell says goodbye to a person.
type Farewell struct{}

// Say returns a goodbye message.
func (f *Farewell) Say(name string) string {
	return "Goodbye, " + name
}