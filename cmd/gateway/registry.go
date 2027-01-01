package main

import "errors"


// Registry stores providers accessible by model alias
type Registry struct {
	providers map[string]Provider
}

// NewRegistry initializes an empty provider registry
func NewRegistry() *Registry{
	return &Registry{
	providers: make(map[string]Provider),
	}
}

// Register associates a model alias with a provider
func (r *Registry) Register(
	alias string,
	provider Provider,
) error{
	if alias == "" {
		return errors.New("Alias is empty")
	}
	if provider == nil {
		return errors.New("Provider not found")
	}
	if _, exists := r.providers[alias]; exists {
    return errors.New("alias already exists")
}	

	r.providers[alias] = provider
	return nil

}

// Get retrieves a provider by its model alias
func (r *Registry) Get(alias string) (Provider, error){
	provider, exists := r.providers[alias]

	if !exists {
		return nil, errors.New("alias does not exist")
	}

	return provider, nil

}