// Package toolgateway lists and calls the MCP tools LangSmith Tool Gateway
// gives the caller, using the CLI's own LangSmith credentials. The gateway
// holds each server's credential, so none reaches this machine.
package toolgateway

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/langchain-ai/langsmith-go/cli/internal/client"
)

const (
	// meKit is the tool kit Tool Gateway builds for each caller from every
	// server they can use.
	meKit = "me"
	// requestTimeout bounds one REST request. Listing checks the caller's
	// credential for every server on the page.
	requestTimeout = time.Minute
	serverPageSize = 100

	// selfHostedRoot is where a self-hosted deployment serves Tool Gateway.
	// LangSmith Cloud serves it without the /api prefix.
	selfHostedRoot = "/api/v1/managed-tools"
)

// Credential statuses of a server. Tool Gateway can add others.
const (
	StatusConnected      = "connected"
	StatusNeedsConnect   = "needs_connect"
	StatusNeedsReconnect = "needs_reconnect"
)

// OwnerLangSmith is the owner of a built-in server.
const OwnerLangSmith = "langsmith"

// Server is an MCP server or built-in integration the caller can use.
type Server struct {
	// ID is a registered server's UUID, or a built-in's key.
	ID               string `json:"id"`
	Key              string `json:"key"`
	Name             string `json:"name"`
	Description      string `json:"description"`
	Owner            string `json:"owner"`
	Scope            string `json:"scope"`
	CredentialStatus string `json:"credential_status"`
	Connection       struct {
		Type string `json:"type"`
	} `json:"connection"`
}

// Client calls Tool Gateway with a LangSmith client's credentials.
type Client struct {
	api *client.Client
	// basePath is the path a self-hosted deployment is installed under, or "".
	basePath string
	// root is the path Tool Gateway is served at, or "" until path finds it.
	root string
}

// New returns a Client that authenticates as api does. cloud says that api is
// LangSmith Cloud, whose Tool Gateway path is known without asking.
func New(api *client.Client, cloud bool) *Client {
	c := &Client{api: api}
	if endpoint, err := url.Parse(api.APIURL()); err == nil {
		c.basePath = strings.TrimSuffix(endpoint.EscapedPath(), "/api")
	}
	if cloud {
		c.root = strings.TrimPrefix(selfHostedRoot, "/api")
	}
	return c
}

// path returns the path of a Tool Gateway resource. Off Cloud it first checks
// which root the deployment serves: neither the endpoint as people save it nor
// the server's version tells, and a self-hosted deployment answers the other
// root with its web app.
func (c *Client) path(ctx context.Context, elem ...string) (string, error) {
	if c.root == "" {
		status, _, _, _, err := c.api.RawDo(client.WithRawTimeout(ctx, requestTimeout), http.MethodGet, c.basePath+selfHostedRoot+"/kits?page_size=1", nil, nil)
		if err != nil {
			return "", err
		}
		c.root = c.basePath + selfHostedRoot
		if status == http.StatusNotFound {
			c.root = c.basePath + strings.TrimPrefix(selfHostedRoot, "/api")
		}
	}
	path := c.root
	for _, e := range elem {
		path += "/" + url.PathEscape(e)
	}
	return path, nil
}

// Servers returns every server the caller can use, in Tool Gateway's order.
func (c *Client) Servers(ctx context.Context) ([]Server, error) {
	var servers []Server
	err := c.eachPage(ctx, func(page []Server) bool {
		servers = append(servers, page...)
		return true
	})
	return servers, err
}

// eachPage calls visit with each page of servers until it returns false.
func (c *Client) eachPage(ctx context.Context, visit func([]Server) bool) error {
	ctx = client.WithRawTimeout(ctx, requestTimeout)
	path, err := c.path(ctx, "kits", meKit, "connections")
	if err != nil {
		return err
	}
	cursor := ""
	for {
		query := url.Values{"page_size": {fmt.Sprint(serverPageSize)}}
		if cursor != "" {
			query.Set("cursor", cursor)
		}
		var page struct {
			Items      []Server `json:"items"`
			NextCursor *string  `json:"next_cursor"`
		}
		if err := c.api.RawGet(ctx, path+"?"+query.Encode(), &page); err != nil {
			return fmt.Errorf("listing Tool Gateway servers: %w", err)
		}
		if !visit(page.Items) || page.NextCursor == nil || *page.NextCursor == "" || *page.NextCursor == cursor {
			return nil
		}
		cursor = *page.NextCursor
	}
}

// Resolve returns the server a <server> or <server>.<tool> selector names, and
// its tool, or "" for a server alone. A server is named by its ID or key, else
// by its name. Either half can contain dots, so the longest server wins.
func (c *Client) Resolve(ctx context.Context, selector string) (Server, string, error) {
	refs := []string{selector}
	for i := len(selector) - 2; i > 0; i-- {
		if selector[i] == '.' {
			refs = append(refs, selector[:i])
		}
	}
	server, ref, err := c.find(ctx, refs)
	if err != nil {
		return Server{}, "", err
	}
	return server, strings.TrimPrefix(selector[len(ref):], "."), nil
}

// find returns the server the first matching ref names, and that ref. An ID or
// key names one server, so a match on it ends the listing early.
func (c *Client) find(ctx context.Context, refs []string) (Server, string, error) {
	for _, ref := range refs {
		// A server's UUID needs no lookup: its MCP endpoint is keyed by it.
		if id, err := uuid.Parse(ref); err == nil {
			return Server{ID: id.String(), Name: ref}, ref, nil
		}
	}
	var servers []Server
	var exact *Server
	var exactRef string
	err := c.eachPage(ctx, func(page []Server) bool {
		servers = append(servers, page...)
		for _, server := range page {
			if i := slices.IndexFunc(refs, server.hasID); i >= 0 {
				exact, exactRef = &server, refs[i]
				return false
			}
		}
		return true
	})
	if err != nil {
		return Server{}, "", err
	}
	if exact != nil {
		return *exact, exactRef, nil
	}
	for _, ref := range refs {
		switch matches := byName(servers, ref); len(matches) {
		case 0:
		case 1:
			return matches[0], ref, nil
		default:
			ids := make([]string, len(matches))
			for i, server := range matches {
				ids[i] = server.ID
			}
			return Server{}, "", fmt.Errorf("%d servers are named %q; use one of these IDs instead: %s", len(matches), ref, strings.Join(ids, ", "))
		}
	}
	ref := refs[len(refs)-1]
	hint := "run `langsmith tools list`"
	if suggestion := closest(ref, Selectors(servers)); suggestion != "" {
		hint = fmt.Sprintf("did you mean %s?", suggestion)
	}
	return Server{}, "", fmt.Errorf("Tool Gateway server %w: %s (%s)", client.ErrNotFound, ref, hint)
}

func (s Server) hasID(ref string) bool { return ref == s.ID || ref == s.Key }

// byName returns the servers named ref exactly, or else those whose names
// differ from it only in case and punctuation.
func byName(servers []Server, ref string) []Server {
	var exact, folded []Server
	for _, server := range servers {
		if server.Name == ref {
			exact = append(exact, server)
		}
		if slug := Slug(ref); slug != "" && Slug(server.Name) == slug {
			folded = append(folded, server)
		}
	}
	if len(exact) > 0 {
		return exact
	}
	return folded
}

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

// Slug is name in lower case with each run of other characters as one hyphen.
func Slug(name string) string {
	return strings.Trim(nonSlug.ReplaceAllString(strings.ToLower(name), "-"), "-")
}

// Selectors returns the selector to show for each server among servers, in the
// same order: a built-in's key, else the server's slug or name when it names
// only that server and needs no shell quoting, else its ID.
func Selectors(servers []Server) []string {
	selectors := make([]string, len(servers))
	for i, server := range servers {
		selectors[i] = server.ID
		if server.Owner == OwnerLangSmith {
			continue
		}
		for _, ref := range []string{Slug(server.Name), server.Name} {
			taken := slices.ContainsFunc(servers, func(s Server) bool { return s.hasID(ref) })
			// The match can be another server, whose exact name is this one's slug.
			matches := byName(servers, ref)
			if plainSelector.MatchString(ref) && !taken && len(matches) == 1 && matches[0].ID == server.ID {
				selectors[i] = ref
				break
			}
		}
	}
	return selectors
}

var plainSelector = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// ConnectSession is a page where the user connects their account to a server.
type ConnectSession struct {
	DisplayName     string `json:"display_name"`
	VerificationURL string `json:"verification_url"`
}

// Connect starts connecting the caller to a server. It returns nil when the
// caller is already connected or the server needs no credential.
func (c *Client) Connect(ctx context.Context, serverID string) (*ConnectSession, error) {
	path, err := c.path(ctx, "kits", meKit, "connections", serverID)
	if err != nil {
		return nil, err
	}
	status, _, _, body, err := c.api.RawDo(client.WithRawTimeout(ctx, requestTimeout), http.MethodPost, path, nil, nil)
	if err != nil {
		return nil, err
	}
	if err := client.StatusError(status, body); err != nil {
		return nil, err
	}
	if status == http.StatusNoContent {
		return nil, nil
	}
	var session ConnectSession
	if err := json.Unmarshal(body, &session); err != nil {
		return nil, fmt.Errorf("decoding connection link: %w", err)
	}
	return &session, nil
}

// Status returns the caller's credential status for a server.
func (c *Client) Status(ctx context.Context, serverID string) (string, error) {
	status := ""
	err := c.eachPage(ctx, func(page []Server) bool {
		i := slices.IndexFunc(page, func(s Server) bool { return s.ID == serverID })
		if i >= 0 {
			status = page[i].CredentialStatus
		}
		return i < 0
	})
	if err == nil && status == "" {
		err = fmt.Errorf("Tool Gateway server %w: %s", client.ErrNotFound, serverID)
	}
	return status, err
}
