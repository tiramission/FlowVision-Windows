package app

import "github.com/egoist/mygo"

// devVersion is only the fallback for direct `go build` runs. Packaged builds
// take the version from mygo.json, which `mygo build` injects into
// mygo.App.Version().
const devVersion = "1.21.1"

func appVersion() string {
	if v := mygo.App.Version(); v != "" {
		return v
	}
	return devVersion
}
