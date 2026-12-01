package server

import (
	"runtime/debug"
	"time"
)

// buildVersion describes the running build. Lilith ships no self-updater; the
// panel only displays what the binary was built from.
type buildVersion struct {
	CommitHash string
	CommitDate time.Time
	CommitMsg  string
	Branch     string
}

func currentVersion() (*buildVersion, error) {
	v := &buildVersion{CommitMsg: "Lilith", Branch: "main"}
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, kv := range info.Settings {
			switch kv.Key {
			case "vcs.revision":
				v.CommitHash = kv.Value
			case "vcs.time":
				v.CommitDate, _ = time.Parse(time.RFC3339, kv.Value)
			}
		}
	}
	return v, nil
}
