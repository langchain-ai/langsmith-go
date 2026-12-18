package langsmith_test

import (
	"encoding/json"
	"testing"

	"github.com/langchain-ai/langsmith-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSandboxBoxNewParamsOmitEmptySnapshotID(t *testing.T) {
	params := langsmith.SandboxBoxNewParams{
		Name: langsmith.F("my-vm"),
	}

	raw, err := json.Marshal(params)
	require.NoError(t, err)

	var body map[string]any
	require.NoError(t, json.Unmarshal(raw, &body))
	assert.Equal(t, "my-vm", body["name"])
	assert.NotContains(t, body, "snapshot_id")
}
