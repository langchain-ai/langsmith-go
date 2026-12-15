//go:build !darwin

package mda

// sameWatchVolume is always true off macOS, where the Rust CLI makes no
// volume check before letting one watch root cover another.
func sameWatchVolume(_, _ string) bool { return true }
