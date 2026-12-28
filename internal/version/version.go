package version

// Version is overridden at build time with -ldflags when cutting releases.
var Version = "1.3.0"

// Commit is optionally injected at build time.
var Commit = "dev"

// BuildDate is optionally injected at build time.
var BuildDate = ""
