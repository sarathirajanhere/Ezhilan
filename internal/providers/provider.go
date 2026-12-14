package providers

// Provider is the LLM abstraction: any model, any endpoint.
type Provider interface {
	// Name returns a human-readable provider name.
	Name() string
	// Chat sends a conversation and returns the model's text response.
	Chat(messages []Message, opts ChatOptions) (ChatResult, error)
}

// Registry holds available providers by name.
type Registry struct {
	providers map[string]Provider
}

func NewRegistry() *Registry {
	return &Registry{providers: make(map[string]Provider)}
}

func (r *Registry) Register(p Provider) {
	r.providers[p.Name()] = p
}

func (r *Registry) Get(name string) (Provider, bool) {
	p, ok := r.providers[name]
	return p, ok
}

func (r *Registry) Names() []string {
	names := make([]string, 0, len(r.providers))
	for n := range r.providers {
		names = append(names, n)
	}
	return names
}
