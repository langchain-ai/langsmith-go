package mda

// Port of crates/mda/src/deploy/channel_icon.rs: the icon file a channel
// names in its options, as a path relative to the project's channels/
// directory: the Slack app's and the Linear app's. Each channel checks the
// image itself; this checks where the file is.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// relativeIconPath is the icon as a plain relative path: no root, leading
// `.`, `..`, `\`, or empty segment. Linear's icon must be one, since the
// deployment serves it by the same path and checks it the same way. label
// names the option in errors.
func relativeIconPath(icon, label string) (string, error) {
	plain := icon != "" && !strings.Contains(icon, `\`) && filepath.VolumeName(icon) == ""
	for index, segment := range strings.Split(icon, "/") {
		if segment == "" || segment == ".." || (segment == "." && index == 0) {
			plain = false
		}
	}
	if !plain {
		return "", fmt.Errorf("%s must be a path relative to channels/", label)
	}
	return icon, nil
}

// iconPathSegments splits a path on the host's separators.
func iconPathSegments(path string) []string {
	return strings.FieldsFunc(path, func(char rune) bool {
		return char == '/' || (char < 0x80 && os.IsPathSeparator(uint8(char)))
	})
}

// channelIconFile is the icon's file inside a regular channels/ directory,
// reached without links, as a regular file of at most maxBytes. Any relative
// path without `..` names it, as Slack's icon always could, such as
// `./assets/icon.png`; a channel that needs a plain path checks
// relativeIconPath first.
func channelIconFile(projectRoot, icon, label string, maxBytes int64) (string, error) {
	segments := iconPathSegments(icon)
	relative := icon != "" && !filepath.IsAbs(icon) && filepath.VolumeName(icon) == "" && !os.IsPathSeparator(icon[0])
	for _, segment := range segments {
		if segment == ".." {
			relative = false
		}
	}
	if !relative {
		return "", fmt.Errorf("%s must be a path relative to channels/", label)
	}
	root, err := canonicalPath(projectRoot)
	if err != nil {
		return "", fmt.Errorf("failed to resolve project root for %s: %w", label, pathErrorCause(err))
	}
	channelsPath := filepath.Join(root, "channels")
	channelsInfo, err := os.Lstat(channelsPath)
	if err != nil {
		return "", fmt.Errorf("failed to inspect %s: %w", channelsPath, pathErrorCause(err))
	}
	if channelsInfo.Mode()&os.ModeSymlink != 0 || !channelsInfo.IsDir() {
		return "", fmt.Errorf("%s directory must be a regular channels/ directory", label)
	}
	channels, err := canonicalPath(channelsPath)
	if err != nil {
		return "", fmt.Errorf("failed to resolve channels/ for %s: %w", label, pathErrorCause(err))
	}

	// No link on the way may lead out of channels/, or anywhere else.
	candidate := channels
	for _, segment := range segments {
		if segment == "." {
			continue
		}
		candidate = filepath.Join(candidate, segment)
		info, err := os.Lstat(candidate)
		if err != nil {
			return "", fmt.Errorf("failed to inspect %s %s: %w", label, icon, pathErrorCause(err))
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("%s path must not contain symlinks", label)
		}
	}
	resolved, err := canonicalPath(candidate)
	if err != nil {
		return "", fmt.Errorf("failed to resolve %s %s: %w", label, icon, pathErrorCause(err))
	}
	if resolved != channels && !strings.HasPrefix(resolved, channels+string(filepath.Separator)) {
		return "", fmt.Errorf("%s must remain within channels/", label)
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return "", fmt.Errorf("failed to inspect %s %s: %w", label, icon, pathErrorCause(err))
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("%s must be a regular file", label)
	}
	if info.Size() > maxBytes {
		return "", fmt.Errorf("%s must be at most 1 MB", label)
	}
	return resolved, nil
}

// canonicalPath is the absolute path with every link resolved.
func canonicalPath(path string) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(absolute)
}
