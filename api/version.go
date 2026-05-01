package api

// Version is set at build time via -ldflags "-X repoq/api.Version=<sha>".
// Defaults to "dev" for local builds.
var Version = "dev"
