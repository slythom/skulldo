// Package version exposes build metadata injected at link time.
package version

var (
	Version = "dev"
	Commit  = "none"
)

// Info is the build metadata exposed by the admin endpoint.
type Info struct {
	Version string `json:"version"`
	Commit  string `json:"commit"`
}

// Current returns the build metadata of the running binary.
func Current() Info {
	return Info{Version: Version, Commit: Commit}
}
