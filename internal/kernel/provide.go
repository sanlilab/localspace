package kernel

import "github.com/samber/do/v2"

// ProvideOption adds something to a module that [Provide] or [ProvideLazy] builds.
type ProvideOption func(*Registrar)

// WithCheck adds a check that `lo doctor` runs.
func WithCheck(name string, run CheckFunc) ProvideOption {
	return func(r *Registrar) { r.Check(name, run) }
}

// Provide is the module of a package that offers one ready value under its own name, which is also the module's.
func Provide[T any](name string, value T, opts ...ProvideOption) Module {
	return provider{name: name, opts: opts, provide: func(r *Registrar) {
		do.ProvideNamedValue(r.Injector(), name, value)
	}}
}

// ProvideLazy is like [Provide] for a value that is built, and may fail, the first time a command invokes it.
func ProvideLazy[T any](name string, build func(do.Injector) (T, error), opts ...ProvideOption) Module {
	return provider{name: name, opts: opts, provide: func(r *Registrar) {
		do.ProvideNamed(r.Injector(), name, build)
	}}
}

type provider struct {
	name    string
	opts    []ProvideOption
	provide func(*Registrar)
}

// Name implements [Module].
func (p provider) Name() string { return p.name }

// Register implements [Module].
func (p provider) Register(r *Registrar) error {
	p.provide(r)

	for _, opt := range p.opts {
		opt(r)
	}

	return nil
}
