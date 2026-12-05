package buildinfo_test

import (
	"runtime/debug"
	"testing"

	"github.com/minectl-fn/internal/buildinfo"
)

const (
	testVersion  = "v1.2.3"
	testRevision = "abc123"
	revisionKey  = "vcs.revision"
	modifiedKey  = "vcs.modified"
)

// newBuildInfo returns build info with a main module version and settings.
func newBuildInfo(version string, settings ...debug.BuildSetting) *debug.BuildInfo {
	var info debug.BuildInfo

	info.Main.Version = version
	info.Settings = settings

	return &info
}

func TestFromBuildInfo(t *testing.T) {
	t.Parallel()

	unknown := buildinfo.Info{Version: buildinfo.Unknown, Commit: buildinfo.Unknown}

	tests := []struct {
		name string
		info *debug.BuildInfo
		want buildinfo.Info
	}{
		{name: "nil build info", info: nil, want: unknown},
		{name: "missing settings", info: newBuildInfo(""), want: unknown},
		{
			name: "version without revision",
			info: newBuildInfo(testVersion),
			want: buildinfo.Info{Version: testVersion, Commit: buildinfo.Unknown},
		},
		{
			name: "clean revision",
			info: newBuildInfo(testVersion,
				debug.BuildSetting{Key: revisionKey, Value: testRevision},
				debug.BuildSetting{Key: modifiedKey, Value: "false"},
			),
			want: buildinfo.Info{Version: testVersion, Commit: testRevision},
		},
		{
			name: "modified revision",
			info: newBuildInfo(testVersion,
				debug.BuildSetting{Key: revisionKey, Value: testRevision},
				debug.BuildSetting{Key: modifiedKey, Value: "true"},
			),
			want: buildinfo.Info{Version: testVersion, Commit: testRevision + "-dirty"},
		},
		{
			name: "modified without revision",
			info: newBuildInfo("", debug.BuildSetting{Key: modifiedKey, Value: "true"}),
			want: unknown,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got := buildinfo.FromBuildInfo(test.info)
			if got != test.want {
				t.Errorf("FromBuildInfo() = %+v, want %+v", got, test.want)
			}
		})
	}
}

func TestReadReturnsValues(t *testing.T) {
	t.Parallel()

	got := buildinfo.Read()
	if got.Version == "" || got.Commit == "" {
		t.Errorf("Read() = %+v, want non-empty version and commit", got)
	}
}
