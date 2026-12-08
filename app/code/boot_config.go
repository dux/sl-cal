package code

import "github.com/dux/sl-cal/lux"

// appName is the product name in page titles and the header.
const appName = "SL Cal"

// AppConfig is config/config.yaml: the lux config, no keys of the app's own yet.
type AppConfig struct {
	lux.Config `yaml:",inline"`
}

// LoadConfig reads config/config.yaml for LUX_ENV and applies the env overrides.
func LoadConfig() (*AppConfig, error) {
	var cfg AppConfig
	if err := lux.LoadConfig(&cfg, "config/config.yaml"); err != nil {
		return nil, err
	}
	return &cfg, nil
}
