// Package version provides build version information for all components.
//
// Version values are injected at build time via ldflags:
//
//	go build -ldflags "-X npc_service/internal/version.Version=1.0.0 \
//	                   -X npc_service/internal/version.GitCommit=$(git rev-parse --short HEAD) \
//	                   -X npc_service/internal/version.BuildTime=$(date -u +%Y-%m-%dT%H:%M:%SZ)"
package version

import (
	"fmt"
	"runtime"
)

// These variables are set at build time via ldflags
var (
	// Version is the semantic version (e.g., "0.1.0")
	Version = "dev"

	// GitCommit is the short git commit hash
	GitCommit = "unknown"

	// BuildTime is the UTC build timestamp
	BuildTime = "unknown"
)

// Component versions - update these when releasing
const (
	RouterVersion  = "0.2.0" // 0.2.0: Fish Speech TTS, voice library, per-NPC voice settings
	LorectlVersion = "0.5.1" // 0.5.1: Subject co-reference linking for graph assembly
	IDEVersion     = "0.2.0" // 0.2.0: Voice library management, audio playback, NPC voice controls
)

// Info holds version information for a component
type Info struct {
	Component string
	Version   string
	GitCommit string
	BuildTime string
	GoVersion string
	Platform  string
}

// GetRouterInfo returns version info for asterine-router
func GetRouterInfo() Info {
	return Info{
		Component: "asterine-router",
		Version:   RouterVersion,
		GitCommit: GitCommit,
		BuildTime: BuildTime,
		GoVersion: runtime.Version(),
		Platform:  fmt.Sprintf("%s/%s", runtime.GOOS, runtime.GOARCH),
	}
}

// GetLorectlInfo returns version info for lorectl
func GetLorectlInfo() Info {
	return Info{
		Component: "lorectl",
		Version:   LorectlVersion,
		GitCommit: GitCommit,
		BuildTime: BuildTime,
		GoVersion: runtime.Version(),
		Platform:  fmt.Sprintf("%s/%s", runtime.GOOS, runtime.GOARCH),
	}
}

// String returns a formatted version string
func (i Info) String() string {
	return fmt.Sprintf("%s %s (commit: %s, built: %s, %s, %s)",
		i.Component, i.Version, i.GitCommit, i.BuildTime, i.GoVersion, i.Platform)
}

// VersionOnly returns version info without the component name (for cobra)
func (i Info) VersionOnly() string {
	return fmt.Sprintf("%s (commit: %s, built: %s, %s, %s)",
		i.Version, i.GitCommit, i.BuildTime, i.GoVersion, i.Platform)
}

// Short returns a short version string
func (i Info) Short() string {
	if GitCommit == "unknown" {
		return fmt.Sprintf("%s %s", i.Component, i.Version)
	}
	return fmt.Sprintf("%s %s (%s)", i.Component, i.Version, i.GitCommit)
}

// LogLines returns version info as log-friendly lines
func (i Info) LogLines() []string {
	return []string{
		fmt.Sprintf("Version: %s", i.Version),
		fmt.Sprintf("Commit: %s", i.GitCommit),
		fmt.Sprintf("Built: %s", i.BuildTime),
		fmt.Sprintf("Go: %s", i.GoVersion),
		fmt.Sprintf("Platform: %s", i.Platform),
	}
}
