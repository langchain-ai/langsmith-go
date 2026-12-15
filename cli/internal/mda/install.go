package mda

// Port of crates/mda/src/install.rs: the installed-package contract shared by
// the npm and PyPI launchers.
//
// Deliberate difference: the Rust binary only ever runs under a launcher, so a
// missing MDA_INSTALL_CHANNEL is an error there. `langsmith mda` has no
// launcher, so with the variable unset the project's own entry file decides
// the language and no runtime is bundled. When the variables are set they are
// honoured exactly as the Rust binary honours them.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	// InstallChannelEnv is set by package launchers to identify their registry.
	InstallChannelEnv = "MDA_INSTALL_CHANNEL"
	// BundledRuntimePathEnv is set by package launchers to locate their
	// bundled runtime.
	BundledRuntimePathEnv = "MDA_BUNDLED_RUNTIME_PATH"
)

// InstallChannel is the registry package that launched the CLI.
type InstallChannel int

const (
	// ChannelNone means no launcher: `langsmith mda` run on its own.
	ChannelNone InstallChannel = iota
	// ChannelNpm is the TypeScript package published to npm.
	ChannelNpm
	// ChannelPyPI is the Python package published to PyPI.
	ChannelPyPI
)

func parseInstallChannel(value string) (InstallChannel, error) {
	switch value {
	case "npm":
		return ChannelNpm, nil
	case "pypi":
		return ChannelPyPI, nil
	}
	return ChannelNone, fmt.Errorf("invalid %s value %s (expected \"npm\" or \"pypi\")", InstallChannelEnv, rustDebug(value))
}

// language is the authoring language a launcher channel supports.
func (c InstallChannel) language() Language {
	if c == ChannelPyPI {
		return Python
	}
	return TypeScript
}

func (c InstallChannel) reinstallHint() string {
	if c == ChannelPyPI {
		return "reinstall it with `pip install managed-deepagents`"
	}
	return "reinstall it with `npm install -g managed-deepagents`"
}

// ensureLanguage rejects a project authored for the other install channel.
func (c InstallChannel) ensureLanguage(actual Language) error {
	if c == ChannelNone || actual == c.language() {
		return nil
	}
	// The mda CLI's wording, kept verbatim.
	if c == ChannelNpm {
		return errors.New("this mda CLI was installed from npm and supports TypeScript projects only; " +
			"install the Python CLI with `pip install managed-deepagents`")
	}
	return errors.New("this mda CLI was installed from PyPI and supports Python projects only; " +
		"install the TypeScript CLI with `npm install -g managed-deepagents`")
}

// Installation is the validated package installation used by
// language-dependent commands.
type Installation struct {
	channel       InstallChannel
	runtimeSource string
}

// InstallationFromEnv loads the install channel and bundled runtime path
// supplied by the launcher, when there is one.
func InstallationFromEnv() (*Installation, error) {
	raw, set := os.LookupEnv(InstallChannelEnv)
	if !set {
		return &Installation{}, nil
	}
	channel, err := parseInstallChannel(strings.TrimSpace(raw))
	if err != nil {
		return nil, err
	}
	runtimeSource, set := os.LookupEnv(BundledRuntimePathEnv)
	if !set {
		return nil, fmt.Errorf("%s is not set; %s", BundledRuntimePathEnv, channel.reinstallHint())
	}
	if err := validateRuntimeSource(channel, runtimeSource); err != nil {
		return nil, err
	}
	return &Installation{channel: channel, runtimeSource: runtimeSource}, nil
}

// Channel is the launcher channel, or ChannelNone without a launcher.
func (i *Installation) Channel() InstallChannel { return i.channel }

// ChannelName is the launcher channel name persisted for child CLI
// invocations, or "" without a launcher.
func (i *Installation) ChannelName() string {
	switch i.channel {
	case ChannelNpm:
		return "npm"
	case ChannelPyPI:
		return "pypi"
	}
	return ""
}

// RuntimeSource is the launcher-resolved path to the bundled runtime package,
// and whether there is one.
func (i *Installation) RuntimeSource() (string, bool) {
	return i.runtimeSource, i.channel != ChannelNone
}

// LoadProject loads a project and validates it against this installation: its
// language must be the launcher's, and an exact authoring-package pin must
// match the bundled runtime. Without a launcher neither check applies.
func (i *Installation) LoadProject(root string) (*Project, error) {
	project, err := LoadProject(root)
	if err != nil {
		return nil, err
	}
	if err := i.channel.ensureLanguage(project.Language); err != nil {
		return nil, err
	}
	if version, known := PackageVersion(); known {
		if err := ValidateAuthoringPackageVersion(project, version); err != nil {
			return nil, err
		}
	}
	return project, nil
}

func validateRuntimeSource(channel InstallChannel, source string) error {
	marker := filepath.Join(source, "runtime", "index.js")
	if channel == ChannelPyPI {
		marker = filepath.Join(source, "runtime.py")
	}
	if info, err := os.Stat(marker); err == nil && info.Mode().IsRegular() {
		return nil
	}
	return fmt.Errorf(
		"the managed-deepagents installation is incomplete: bundled runtime not found at %s (expected %s); %s",
		source, marker, channel.reinstallHint(),
	)
}
