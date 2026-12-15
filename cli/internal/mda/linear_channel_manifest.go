package mda

// Port of crates/mda/src/deploy/linear_channel/manifest.rs: reads the Linear
// channel manifest the runtime emits into channel-manifests.json.
//
// channels.linear(...) works out what its app needs, from the events it
// handles and its options, and puts it in providerConfig: the handled events,
// whether it answers agent sessions, the webhook resource types, the OAuth
// scopes, how the app looks and, when the channel opts in, the Channel Service
// transport. The CLI uses it as given, and checks only the icon file, which
// only it can see in the build.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const (
	// linearAppNameMaxChars is Linear's limit on an app's name.
	linearAppNameMaxChars = 80
	// linearIconMaxBytes is the largest icon the deployment serves.
	linearIconMaxBytes = 1024 * 1024
	linearIconLabel    = "Linear channel app.icon"
	linearPNGMagic     = "\x89PNG\r\n\x1a\n"
	linearJPEGMagic    = "\xff\xd8\xff"

	linearDefaultAppDescription = "A Managed Deep Agent that works on issues in this workspace."
)

// linearChannel is a validated Linear channel, ready for app setup.
type linearChannel struct {
	// name is the channel's name (file stem), also the manifest key.
	name string
	// eventsPath is the events route on the Agent Server, e.g.
	// /channels/linear/events.
	eventsPath string
	// handled is the handled event keys, e.g. Issue.create, sorted.
	handled []string
	// sessions is whether the channel answers agent sessions.
	sessions bool
	// resourceTypes is the webhook resource types the app subscribes to,
	// sorted.
	resourceTypes []string
	// scopes is the OAuth scopes the install asks for.
	scopes []string
	// allowedScopes is the most the install may be granted: the scopes, and
	// those Linear adds.
	allowedScopes []string
	// appName is the name of a new app: the configured one, or the agent's
	// within Linear's rules.
	appName string
	// appDescription is the description of a new app.
	appDescription string
	// appIcon is a PNG or JPEG under channels/ the deployment serves as the
	// app's icon, at /channels/{name}/icon; empty when the channel has none.
	appIcon string
	// transport is where Linear sends the app's webhooks.
	transport linearTransport
}

// linearTransport is where Linear sends a channel's webhooks, from its
// transport option.
type linearTransport int

const (
	// linearTransportWebhook: straight to the Agent Server, which checks
	// Linear's signature. A channel without a transport uses it.
	linearTransportWebhook linearTransport = iota
	// linearTransportChannelService: to LangSmith's Channel Service, which
	// delivers them to the Agent Server.
	linearTransportChannelService
)

func (t *linearTransport) UnmarshalJSON(data []byte) error {
	var name string
	if err := json.Unmarshal(data, &name); err != nil {
		return errors.New("invalid type: expected `webhook` or `channel_service`")
	}
	switch name {
	case "webhook":
		*t = linearTransportWebhook
	case "channel_service":
		*t = linearTransportChannelService
	default:
		return fmt.Errorf("unknown variant `%s`, expected `webhook` or `channel_service`", name)
	}
	return nil
}

// linearProviderConfig is the providerConfig channels.linear(...) emits.
type linearProviderConfig struct {
	events               []string
	sessions             bool
	webhookResourceTypes []string
	scopes               []string
	allowedScopes        []string
	app                  linearAppOptions
	// transport is channel_service when the channel opts in to the Channel
	// Service; absent, or webhook, otherwise.
	transport linearTransport
}

// linearAppOptions is how a new app looks. An unset option is nil.
type linearAppOptions struct {
	Name        *string `json:"name"`
	Description *string `json:"description"`
	Icon        *string `json:"icon"`
}

// UnmarshalJSON reads the config strictly: every field but app and transport
// must be there, and any other field is an error.
func (c *linearProviderConfig) UnmarshalJSON(data []byte) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil || fields == nil {
		return errors.New("invalid type: expected a Linear provider config object")
	}
	targets := []struct {
		name     string
		required bool
		target   any
	}{
		{"events", true, &c.events},
		{"sessions", true, &c.sessions},
		{"webhookResourceTypes", true, &c.webhookResourceTypes},
		{"scopes", true, &c.scopes},
		{"allowedScopes", true, &c.allowedScopes},
		{"app", false, &c.app},
		{"transport", false, &c.transport},
	}
	known := map[string]bool{}
	for _, field := range targets {
		known[field.name] = true
	}
	for name := range fields {
		if !known[name] {
			return fmt.Errorf("unknown field `%s`", name)
		}
	}
	for _, field := range targets {
		encoded, present := fields[field.name]
		if !present {
			if field.required {
				return errMissingField(field.name)
			}
			continue
		}
		decoder := json.NewDecoder(bytes.NewReader(encoded))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(field.target); err != nil {
			return fmt.Errorf("%s: %w", field.name, err)
		}
	}
	return nil
}

// prepareLinearChannel finds the Linear channel, if the project declares one.
// projectFiles are the files the build carries, relative to projectRoot. It
// returns nil when the project has no Linear channel.
func prepareLinearChannel(requirements ChannelRequirements, assistantID, projectRoot string, projectFiles []string) (*linearChannel, error) {
	manifest, err := appChannelManifest[linearProviderConfig](requirements, linearAppProvider, "Linear")
	if err != nil || manifest == nil {
		return nil, err
	}
	config := manifest.providerConfig
	appIcon := ""
	if config.app.Icon != nil {
		if appIcon, err = validateLinearIconFile(projectRoot, projectFiles, *config.app.Icon); err != nil {
			return nil, err
		}
	}
	appName := linearDefaultAppName(assistantID)
	if config.app.Name != nil {
		appName = *config.app.Name
	}
	appDescription := linearDefaultAppDescription
	if config.app.Description != nil {
		appDescription = *config.app.Description
	}
	return &linearChannel{
		name:           manifest.name,
		eventsPath:     manifest.eventsPath,
		handled:        config.events,
		sessions:       config.sessions,
		resourceTypes:  config.webhookResourceTypes,
		scopes:         config.scopes,
		allowedScopes:  config.allowedScopes,
		appName:        appName,
		appDescription: appDescription,
		appIcon:        appIcon,
		transport:      config.transport,
	}, nil
}

// linearIconExtension is the file's extension, lowercased, without its dot;
// empty when it has none, as for a dotfile.
func linearIconExtension(path string) string {
	base := path[strings.LastIndex(path, "/")+1:]
	dot := strings.LastIndex(base, ".")
	if dot <= 0 {
		return ""
	}
	return asciiLower(base[dot+1:])
}

// validateLinearIconFile is the icon the deployment serves: a PNG or JPEG file
// inside channels/, as for the Slack channel's icon, of at most
// linearIconMaxBytes, whose content matches its extension. It must be one of
// projectFiles, the files the build carries, since the deployment reads it
// from the build.
func validateLinearIconFile(projectRoot string, projectFiles []string, icon string) (string, error) {
	relative := strings.TrimSpace(icon)
	path, err := relativeIconPath(relative, linearIconLabel)
	if err != nil {
		return "", err
	}
	var magic string
	switch linearIconExtension(path) {
	case "png":
		magic = linearPNGMagic
	case "jpg", "jpeg":
		magic = linearJPEGMagic
	default:
		return "", fmt.Errorf("%s must be a PNG or JPEG image, such as assets/icon.png.", linearIconLabel)
	}
	// A link, or a file in a folder the build leaves out (such as build/ or
	// dist/), never reaches the deployment, which would then serve nothing.
	built := filepath.Join("channels", filepath.FromSlash(path))
	carried := false
	for _, file := range projectFiles {
		if filepath.Clean(filepath.FromSlash(file)) == built {
			carried = true
			break
		}
	}
	if !carried {
		if _, err := os.Lstat(filepath.Join(projectRoot, built)); err == nil {
			return "", fmt.Errorf("%s %s isn't part of the build: use a regular file, not a link, outside folders the build leaves out such as build/ or dist/.", linearIconLabel, relative)
		}
		return "", fmt.Errorf("%s %s does not exist.", linearIconLabel, relative)
	}
	file, err := channelIconFile(projectRoot, relative, linearIconLabel, linearIconMaxBytes)
	if err != nil {
		return "", err
	}
	head, err := readLinearIconHead(file)
	if err != nil {
		return "", fmt.Errorf("failed to read %s %s: %w", linearIconLabel, relative, pathErrorCause(err))
	}
	if !strings.HasPrefix(head, magic) {
		return "", fmt.Errorf("%s %s is not the image its extension names.", linearIconLabel, relative)
	}
	return relative, nil
}

// readLinearIconHead is the file's first bytes, as many as the longest magic.
func readLinearIconHead(file string) (string, error) {
	opened, err := os.Open(file)
	if err != nil {
		return "", err
	}
	defer opened.Close()
	head, err := io.ReadAll(io.LimitReader(opened, int64(len(linearPNGMagic))))
	return string(head), err
}

// linearDefaultAppName names a new app after the agent. Linear refuses names
// that mention Linear, so those get a generic one.
func linearDefaultAppName(assistantID string) string {
	name := []rune(strings.TrimSpace(assistantID))
	if len(name) > linearAppNameMaxChars {
		name = name[:linearAppNameMaxChars]
	}
	if len(name) < 2 || strings.Contains(asciiLower(string(name)), "linear") {
		return "Deep Agent"
	}
	return string(name)
}
