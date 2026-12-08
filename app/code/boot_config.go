package code

import "github.com/dux/lux-go/lux"

// appName is the product name in page titles and the header.
const appName = "SL Cal"

// AppConfig is config/config.yaml: the lux config plus the Firebird database.
type AppConfig struct {
	lux.Config `yaml:",inline"`
	Firebird   struct {
		URL string `yaml:"url"` // firebirdsql DSN; empty leaves Firebird off
	} `yaml:"firebird"`
}

// LoadConfig reads config/config.yaml for LUX_ENV and applies the env overrides.
func LoadConfig() (*AppConfig, error) {
	var cfg AppConfig
	if err := lux.LoadConfig(&cfg, "config/config.yaml"); err != nil {
		return nil, err
	}
	return &cfg, nil
}
