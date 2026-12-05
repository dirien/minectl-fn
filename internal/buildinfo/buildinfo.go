// Package buildinfo reports the version and VCS revision that the Go
// toolchain stamps into a binary at build time.
package buildinfo

import "runtime/debug"

// Unknown is the value for a version or commit that the build info does not contain.
const Unknown = "unknown"

const (
	revisionKey = "vcs.revision"
	modifiedKey = "vcs.modified"
	dirtySuffix = "-dirty"
)

// Info holds the version and commit of the running binary.
type Info struct {
	Version string
	Commit  string
}

// Read returns the version and commit of the running binary.
func Read() Info {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return Info{Version: Unknown, Commit: Unknown}
	}

	return FromBuildInfo(info)
}

// FromBuildInfo extracts the version and commit from build info. The version
// comes from the main module. The commit comes from the VCS revision and gets
// a "-dirty" suffix when the working tree had local changes. A missing value
// is reported as Unknown.
func FromBuildInfo(info *debug.BuildInfo) Info {
	result := Info{Version: Unknown, Commit: Unknown}
	if info == nil {
		return result
	}

	if info.Main.Version != "" {
		result.Version = info.Main.Version
	}

	modified := false

	for _, setting := range info.Settings {
		switch setting.Key {
		case revisionKey:
			if setting.Value != "" {
				result.Commit = setting.Value
			}
		case modifiedKey:
			modified = setting.Value == "true"
		}
	}

	if modified && result.Commit != Unknown {
		result.Commit += dirtySuffix
	}

	return result
}
