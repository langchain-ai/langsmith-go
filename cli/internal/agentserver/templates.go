package agentserver

// Port of langgraph_cli/templates.py.

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// projectTemplate is one starter project and where each language's copy is
// downloaded from.
type projectTemplate struct {
	Name        string
	Description string
	// URLs is keyed by language, "python" then "js".
	URLs [][2]string
}

func (t projectTemplate) url(lang string) (string, bool) {
	for _, entry := range t.URLs {
		if entry[0] == lang {
			return entry[1], true
		}
	}
	return "", false
}

var projectTemplates = []projectTemplate{
	{
		Name:        "Deep Agent",
		Description: "An opinionated deployment template for a Deep Agent.",
		URLs: [][2]string{
			{"python", "https://github.com/langchain-ai/deep-agent-template/archive/refs/heads/main.zip"},
			{"js", "https://github.com/langchain-ai/deep-agent-template-js/archive/refs/heads/main.zip"},
		},
	},
	{
		Name:        "Agent",
		Description: "A simple agent that can be flexibly extended to many tools.",
		URLs: [][2]string{
			{"python", "https://github.com/langchain-ai/simple-agent-template/archive/refs/heads/main.zip"},
		},
	},
	{
		Name:        "New LangGraph Project",
		Description: "A simple, minimal chatbot with memory.",
		URLs: [][2]string{
			{"python", "https://github.com/langchain-ai/new-langgraph-project/archive/refs/heads/main.zip"},
			{"js", "https://github.com/langchain-ai/new-langgraphjs-project/archive/refs/heads/main.zip"},
		},
	},
}

// templateID is one --template value.
type templateID struct {
	ID, Description, URL string
}

// TemplateIDs lists the --template values, in the order the help shows them.
func TemplateIDs() []string {
	var ids []string
	for _, id := range templateIDs() {
		ids = append(ids, id.ID)
	}
	return ids
}

func templateIDs() []templateID {
	var ids []templateID
	for _, template := range projectTemplates {
		for _, entry := range template.URLs {
			ids = append(ids, templateID{
				ID:          strings.ReplaceAll(strings.ToLower(template.Name), " ", "-") + "-" + entry[0],
				Description: template.Description,
				URL:         entry[1],
			})
		}
	}
	return ids
}

// NewOptions is the `new` command line.
type NewOptions struct {
	// Path is where the project goes; asked for when empty.
	Path string
	// Template is a --template id; chosen interactively when empty.
	Template string
	In       io.Reader
	Stdout   io.Writer
	Stderr   io.Writer
	// Client downloads the template; http.DefaultClient when nil.
	Client *http.Client
}

// prompter asks questions on one input, as click.prompt does.
type prompter struct {
	in  *bufio.Reader
	out io.Writer
}

// ask prints text and reads a line. ok is false when the input ended.
func (p prompter) ask(text string) (string, bool) {
	fmt.Fprint(p.out, text+": ")
	line, err := p.in.ReadString('\n')
	if err != nil && line == "" {
		fmt.Fprintln(p.out)
		return "", false
	}
	return strings.TrimRight(line, "\r\n"), true
}

// askInt asks for an integer until it gets one. An empty answer gives
// fallback when there is one.
func (p prompter) askInt(text string, fallback *int) (int, error) {
	for {
		answer, ok := p.ask(text)
		if !ok {
			return 0, fmt.Errorf("Aborted!")
		}
		if answer == "" {
			if fallback != nil {
				return *fallback, nil
			}
			continue
		}
		value, err := strconv.Atoi(strings.TrimSpace(answer))
		if err != nil {
			fmt.Fprintf(p.out, "Error: '%s' is not a valid integer.\n", answer)
			continue
		}
		return value, nil
	}
}

// chooseTemplate lists the templates and asks which one, and which language
// when it has both. It returns the URL to download.
func chooseTemplate(p prompter) (string, error) {
	for {
		fmt.Fprintln(p.out, "🌟 Please select a template:")
		for i, template := range projectTemplates {
			fmt.Fprintf(p.out, "%d. %s - %s\n", i+1, template.Name, template.Description)
		}
		first := 1
		choice, err := p.askInt("Enter the number of your template choice (default is 1)", &first)
		if err != nil {
			return "", err
		}
		if choice < 1 || choice > len(projectTemplates) {
			fmt.Fprintln(p.out, "❌ Invalid choice. Please try again.")
			continue
		}
		template := projectTemplates[choice-1]
		fmt.Fprintf(p.out, "\nYou selected: %s - %s\n", template.Name, template.Description)
		if len(template.URLs) == 1 {
			return template.URLs[0][1], nil
		}
		version, err := p.askInt("Choose language (1 for Python 🐍, 2 for JS/TS 🌐)", nil)
		if err != nil {
			return "", err
		}
		lang := map[int]string{1: "python", 2: "js"}[version]
		if url, ok := template.url(lang); ok {
			return url, nil
		}
		fmt.Fprintln(p.out, "❌ Invalid choice. Please try again.")
	}
}

// RunNew creates a project at opts.Path from a template.
func RunNew(ctx context.Context, opts NewOptions) error {
	p := prompter{in: bufio.NewReader(opts.In), out: opts.Stdout}
	path := opts.Path
	if path == "" {
		answer, ok := p.ask("📂 Please specify the path to create the application [.]")
		if !ok {
			return fmt.Errorf("Aborted!")
		}
		if path = answer; path == "" {
			path = "."
		}
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	if entries, err := os.ReadDir(path); err == nil && len(entries) > 0 {
		fmt.Fprintln(opts.Stdout, "❌ The specified directory already exists and is not empty. Aborting to prevent overwriting files.")
		return ErrReported
	}

	var url string
	if opts.Template != "" {
		ids := templateIDs()
		for _, id := range ids {
			if id.ID == opts.Template {
				url = id.URL
			}
		}
		if url == "" {
			fmt.Fprintf(opts.Stdout, "❌ Error: Template '%s' not found.\n", opts.Template)
			fmt.Fprint(opts.Stdout, "Please select from the available options:\n\n")
			for _, id := range ids {
				fmt.Fprintf(opts.Stdout, "- %s: %s\n", id.ID, id.Description)
			}
			fmt.Fprintln(opts.Stdout)
			return ErrReported
		}
	} else if url, err = chooseTemplate(p); err != nil {
		return err
	}

	if err := downloadTemplate(ctx, opts, url, path); err != nil {
		return err
	}
	fmt.Fprintf(opts.Stdout, "🎉 New project created at %s\n", path)
	return nil
}

// downloadTemplate downloads the ZIP archive at url and extracts it into
// path, lifting the contents of the archive's top `<repo>-main` directory
// into path itself.
func downloadTemplate(ctx context.Context, opts NewOptions, url, path string) error {
	fmt.Fprintln(opts.Stdout, "📥 Attempting to download repository as a ZIP archive...")
	fmt.Fprintf(opts.Stdout, "URL: %s\n", url)
	client := opts.Client
	if client == nil {
		client = http.DefaultClient
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	response, err := client.Do(request)
	if err != nil {
		return fmt.Errorf("failed to download %s: %w", url, err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		fmt.Fprintf(opts.Stderr, "❌ Error: Failed to download repository.\nDetails: HTTP Error %s\n\n", response.Status)
		return ErrReported
	}
	body, err := io.ReadAll(response.Body)
	if err != nil {
		return fmt.Errorf("failed to download %s: %w", url, err)
	}
	archive, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	if err != nil {
		return fmt.Errorf("%s is not a ZIP archive: %w", url, err)
	}
	if err := os.MkdirAll(path, 0o755); err != nil {
		return err
	}
	for _, file := range archive.File {
		if err := extractZipFile(file, path); err != nil {
			return err
		}
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), "-main") {
			continue
		}
		extracted := filepath.Join(path, entry.Name())
		inner, err := os.ReadDir(extracted)
		if err != nil {
			return err
		}
		for _, item := range inner {
			if err := os.Rename(filepath.Join(extracted, item.Name()), filepath.Join(path, item.Name())); err != nil {
				return err
			}
		}
		if err := os.RemoveAll(extracted); err != nil {
			return err
		}
	}
	fmt.Fprintf(opts.Stdout, "✅ Downloaded and extracted repository to %s\n", path)
	return nil
}

// extractZipFile writes one archive member under root. A member whose name
// would land outside root is refused.
func extractZipFile(file *zip.File, root string) error {
	if !filepath.IsLocal(filepath.FromSlash(file.Name)) {
		return fmt.Errorf("the archive holds a file outside the project: %s", file.Name)
	}
	target := filepath.Join(root, filepath.FromSlash(file.Name))
	if file.FileInfo().IsDir() {
		return os.MkdirAll(target, 0o755)
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	mode := os.FileMode(0o644)
	if file.Mode()&0o111 != 0 {
		mode = 0o755
	}
	if file.Mode()&os.ModeSymlink != 0 {
		// A link could point outside the project; write nothing for it.
		return nil
	}
	source, err := file.Open()
	if err != nil {
		return err
	}
	defer source.Close()
	out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, source); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
