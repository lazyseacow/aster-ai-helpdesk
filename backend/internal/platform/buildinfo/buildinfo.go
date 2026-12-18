package buildinfo

import "runtime"

// Version/Commit/BuildDate are overridden at image build time with -ldflags -X.
var (
	Version   = "1.1.2"
	Commit    = "dev"
	BuildDate = "unknown"
)

type Info struct {
	Version   string `json:"version"`
	Commit    string `json:"commit"`
	BuildDate string `json:"build_date"`
	GoVersion string `json:"go_version"`
}

func Get() Info {
	return Info{Version: Version, Commit: Commit, BuildDate: BuildDate, GoVersion: runtime.Version()}
}
