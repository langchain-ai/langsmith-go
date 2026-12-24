package toolgateway

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

var imageExtensions = map[string]string{
	"image/gif":     ".gif",
	"image/jpeg":    ".jpg",
	"image/png":     ".png",
	"image/svg+xml": ".svg",
	"image/webp":    ".webp",
}

// SaveImages writes each image in result to a new file in dir, named after
// tool, and returns their paths. It never replaces a file.
func SaveImages(result *mcp.CallToolResult, dir, tool string) ([]string, error) {
	var paths []string
	next := 1
	for _, content := range result.Content {
		image, ok := content.(*mcp.ImageContent)
		if !ok {
			continue
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return paths, err
		}
		extension, ok := imageExtensions[image.MIMEType]
		if !ok {
			extension = ".bin"
		}
		for {
			path := filepath.Join(dir, fmt.Sprintf("%s-%d%s", Slug(tool), next, extension))
			next++
			file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
			if errors.Is(err, fs.ErrExist) {
				continue
			}
			if err != nil {
				return paths, err
			}
			_, err = file.Write(image.Data)
			if err := errors.Join(err, file.Close()); err != nil {
				return paths, err
			}
			paths = append(paths, path)
			break
		}
	}
	return paths, nil
}
