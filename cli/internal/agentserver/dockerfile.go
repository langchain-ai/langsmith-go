package agentserver

// Port of the dockerfile command in langgraph_cli/cli.py.

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// dockerIgnoreContent is the .dockerignore written beside a generated
// Compose file. It is broad on purpose: above all it keeps .env files out of
// the image.
const dockerIgnoreContent = `# Ignore node_modules and other dependency directories
node_modules
bower_components
vendor

# Ignore logs and temporary files
*.log
*.tmp
*.swp

# Ignore .env files and other environment files
.env
.env.*
*.local

# Ignore git-related files
.git
.gitignore

# Ignore Docker-related files and configs
.dockerignore
docker-compose.yml

# Ignore build and cache directories
dist
build
.cache
__pycache__

# Ignore IDE and editor configurations
.vscode
.idea
*.sublime-project
*.sublime-workspace
.DS_Store  # macOS-specific

# Ignore test and coverage files
coverage
*.coverage
*.test.js
*.spec.js
tests
`

// envFileTemplate is the .env written beside a generated Compose file when
// there is none. Every line is a comment.
const envFileTemplate = "# Uncomment the following line to add your LangSmith API key\n" +
	"# LANGSMITH_API_KEY=your-api-key\n" +
	"# Or if you have an Agent Server license key, then uncomment the following line: \n" +
	"# LANGGRAPH_CLOUD_LICENSE_KEY=your-license-key\n" +
	"# Add any other environment variables go below..."

// DockerfileOptions are the dockerfile command's arguments.
type DockerfileOptions struct {
	// SavePath is where the Dockerfile is written.
	SavePath   string
	ConfigPath string
	// AddDockerCompose also writes a docker-compose.yml, a .dockerignore
	// and, unless one exists, a .env beside the Dockerfile.
	AddDockerCompose  bool
	BaseImage         string
	APIVersion        string
	EngineRuntimeMode string
}

// RunDockerfile writes the Dockerfile for a langgraph.json, and with
// AddDockerCompose the files for running it with Docker Compose.
func RunDockerfile(ctx context.Context, opts DockerfileOptions, stdout, stderr io.Writer) error {
	configPath, err := ResolveConfigPath(opts.ConfigPath)
	if err != nil {
		return err
	}
	savePath := resolvePath(opts.SavePath)
	saveDir := filepath.Dir(savePath)

	fmt.Fprintf(stdout, "🔍 Validating configuration at path: %s\n", configPath)
	config, err := ValidateConfigFile(configPath)
	if err != nil {
		return err
	}
	warnNonWolfiDistro(config, stdout)
	fmt.Fprintln(stdout, "✅ Configuration validated!")

	baseImage := opts.BaseImage
	if opts.EngineRuntimeMode == "distributed" && baseImage == "" {
		baseImage = DefaultBaseImage(config, opts.EngineRuntimeMode)
	}
	fmt.Fprintf(stdout, "📝 Generating Dockerfile at %s\n", savePath)
	dockerfile, contexts, err := ConfigToDocker(configPath, config, DockerOptions{BaseImage: baseImage, APIVersion: opts.APIVersion})
	if err != nil {
		return err
	}
	if err := os.WriteFile(savePath, []byte(dockerfile), 0o644); err != nil {
		return err
	}
	fmt.Fprintln(stdout, "✅ Created: Dockerfile")

	if len(contexts) > 0 {
		pairs := make([]string, len(contexts))
		for i, context := range contexts {
			pairs[i] = context.Name + "=" + context.Path
		}
		fmt.Fprintf(stdout, "📝 Run docker build with these additional build contexts `--build-context %s`\n", strings.Join(pairs, ","))
	}

	if opts.AddDockerCompose {
		if err := os.WriteFile(filepath.Join(saveDir, ".dockerignore"), []byte(dockerIgnoreContent), 0o644); err != nil {
			return err
		}
		fmt.Fprintln(stdout, "✅ Created: .dockerignore")

		capabilities, err := CheckCapabilities(ctx, NewRunner(stdout, stderr))
		if err != nil {
			return err
		}
		compose := ComposeAsDict(capabilities, ComposeFileOptions{Port: DefaultPort})
		api := compose.Value("services").(*Object).Value("langgraph-api").(*Object)
		api.Set("env_file", []any{".env"})
		build := object("context", ".", "dockerfile", filepath.Base(savePath))
		if opts.BaseImage != "" {
			build.Set("args", object("BASE_IMAGE", opts.BaseImage))
		}
		api.Set("build", build)
		if err := os.WriteFile(filepath.Join(saveDir, "docker-compose.yml"), []byte(DictToYAML(compose)), 0o644); err != nil {
			return err
		}
		fmt.Fprintln(stdout, "✅ Created: docker-compose.yml")

		// An .env that is already there may hold the person's own settings,
		// so it is left alone.
		envPath := filepath.Join(saveDir, ".env")
		if exists(envPath) {
			fmt.Fprintln(stdout, "➖ Skipped: .env. It already exists!")
		} else {
			if err := os.WriteFile(envPath, []byte(envFileTemplate), 0o644); err != nil {
				return err
			}
			fmt.Fprintln(stdout, "✅ Created: .env")
		}
	}
	fmt.Fprintf(stdout, "🎉 Files generated successfully at path %s!\n", saveDir)
	return nil
}
