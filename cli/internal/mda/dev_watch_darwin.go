package mda

import (
	"os"
	"syscall"
)

// sameWatchVolume reports whether two existing paths are on the same volume,
// as the Rust CLI checks on macOS before letting one watch root cover
// another.
func sameWatchVolume(left, right string) bool {
	leftInfo, err := os.Stat(left)
	if err != nil {
		return false
	}
	rightInfo, err := os.Stat(right)
	if err != nil {
		return false
	}
	leftStat, ok := leftInfo.Sys().(*syscall.Stat_t)
	if !ok {
		return false
	}
	rightStat, ok := rightInfo.Sys().(*syscall.Stat_t)
	return ok && leftStat.Dev == rightStat.Dev
}
