// File generated from our OpenAPI spec by Stainless. See CONTRIBUTING.md for details.

package requestconfig

import (
	"fmt"
	"net/url"
	"strings"
)

// PathParam escapes value as one segment of a request path. A "/" or "?" in
// value is escaped, and "." and ".." are refused because HTTP clients and
// proxies resolve them to a different path.
func PathParam(name string, value string) (string, error) {
	if value == "." || value == ".." {
		return "", fmt.Errorf("the %s parameter can't be . or ..", name)
	}
	return url.PathEscape(value), nil
}

// PathParamWithSlashes escapes value for a path parameter whose values may
// contain "/": each "/"-separated part is escaped and the "/" between parts is
// kept. A leading "/", an empty part between two "/", and a "." or ".." part
// are refused because HTTP clients and proxies resolve them to a different
// path.
func PathParamWithSlashes(name string, value string) (string, error) {
	parts := strings.Split(value, "/")
	for i, part := range parts {
		if part == "." || part == ".." || (part == "" && i < len(parts)-1) {
			return "", fmt.Errorf("the %s parameter can't have a . or .. part, // or a leading /", name)
		}
		parts[i] = url.PathEscape(part)
	}
	return strings.Join(parts, "/"), nil
}
