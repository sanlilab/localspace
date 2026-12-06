package config

import (
	"github.com/samber/do/v2"

	"github.com/sanlilab/localspace/internal/kernel"
)

// HomeService and SettingsService are the names the localspace home and the machine settings are provided under in
// the kernel's injector.
const (
	HomeService     = "home"
	SettingsService = "settings"
)

// Module plugs the localspace home and the machine settings into the kernel. Every other module reaches them there,
// so one lo has one answer to where its files are and what its settings say.
type Module struct{}

// Name implements [kernel.Module].
func (Module) Name() string { return "config" }

// Register provides the home and the settings.
func (Module) Register(r *kernel.Registrar) error {
	do.ProvideNamed(r.Injector(), HomeService, func(do.Injector) (string, error) { return Home() })
	do.ProvideNamed(r.Injector(), SettingsService, func(do.Injector) (*Live, error) {
		file, err := Path()
		if err != nil {
			return nil, err
		}

		return Open(file)
	})

	return nil
}

// HomeOf is the localspace home that i provides: where localspace keeps what it creates and manages. Nothing has
// made the directory yet on a machine that never ran lo; see [EnsureHomeOf].
func HomeOf(i do.Injector) (string, error) {
	return do.InvokeNamed[string](i, HomeService)
}

// EnsureHomeOf is [HomeOf] for a caller that writes there: it makes the directory, readable by the user only, when
// it is not there.
func EnsureHomeOf(i do.Injector) (string, error) {
	home, err := HomeOf(i)
	if err != nil {
		return "", err
	}

	return home, makeHome(home)
}

// LiveOf is the machine settings that i provides.
func LiveOf(i do.Injector) (*Live, error) {
	return do.InvokeNamed[*Live](i, SettingsService)
}
