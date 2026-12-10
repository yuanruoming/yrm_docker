// Package version describes the running build. Values are set at build time with
// -ldflags "-X yrm_docker/internal/version.Version=… -X …Commit=… -X …Date=…".
package version

import (
	"runtime"
	"time"
)

var (
	Version = "dev" // latest release tag, e.g. v1.0.0-beta.1
	Commit  = ""    // short git commit
	Date    = ""    // build date, RFC 3339
)

// Started is when this process started.
var Started = time.Now()

// Info is what the About page shows.
type Info struct {
	Version   string `json:"version"`
	Commit    string `json:"commit"`
	Date      string `json:"date"`
	Started   int64  `json:"started"`
	GoVersion string `json:"goVersion"`
}

// Get returns the build information.
func Get() Info {
	return Info{Version: Version, Commit: Commit, Date: Date, Started: Started.Unix(), GoVersion: runtime.Version()}
}

// Short is a one-line label such as "v1.0.0-beta.1 (0977717)".
func Short() string {
	if Commit == "" {
		return Version
	}
	return Version + " (" + Commit + ")"
}
