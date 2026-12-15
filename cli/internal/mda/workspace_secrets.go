package mda

// Port of crates/mda/src/langsmith/secrets.rs: the workspace secret names the
// deploy pre-flight reads to confirm a model provider's API key is available
// to the deployment, either forwarded from the project's .env or already
// configured as a workspace secret (Settings > Workspaces > Secrets). The API
// returns only the names, never the values.

import (
	"context"
	"errors"
	"fmt"
	"net/http"
)

// WorkspaceSecretKeys fetches the names of the secrets configured for the
// current workspace. It fails when the request fails; the caller decides
// whether an inability to verify should block the deploy.
func (c *Client) WorkspaceSecretKeys(ctx context.Context) ([]string, error) {
	value, err := c.Request(ctx, c.platformAPIURL, http.MethodGet, pathWorkspaceSecrets, nil, nil)
	if err != nil {
		return nil, err
	}
	// An empty body and an empty list both mean "no secrets configured",
	// which is a valid state.
	if value == nil {
		return []string{}, nil
	}
	keys, err := decodeWorkspaceSecretKeys(value)
	if err != nil {
		return nil, fmt.Errorf("failed to decode the workspace secrets response: %w", err)
	}
	return keys, nil
}

func decodeWorkspaceSecretKeys(value any) ([]string, error) {
	secrets, ok := value.([]any)
	if !ok {
		return nil, errors.New("expected a list of secrets")
	}
	keys := make([]string, 0, len(secrets))
	for _, secret := range secrets {
		fields, _ := secret.(map[string]any)
		key, ok := fields["key"].(string)
		if !ok {
			return nil, errors.New("a secret has no string field `key`")
		}
		keys = append(keys, key)
	}
	return keys, nil
}
