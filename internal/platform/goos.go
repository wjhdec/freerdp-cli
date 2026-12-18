package platform

import "runtime"

// GOOS returns the current operating system identifier.
func GOOS() string { return runtime.GOOS }
