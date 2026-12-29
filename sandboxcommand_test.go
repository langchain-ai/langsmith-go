// File generated from our OpenAPI spec by Stainless. See CONTRIBUTING.md for details.

package langsmith_test

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/langchain-ai/langsmith-go"
	"github.com/langchain-ai/langsmith-go/internal/testutil"
	"github.com/langchain-ai/langsmith-go/option"
	"github.com/langchain-ai/langsmith-go/shared"
)

func TestSandboxCommandNewWithOptionalParams(t *testing.T) {
	t.Skip("Mock server tests are disabled")
	baseURL := "http://localhost:4010"
	if envURL, ok := os.LookupEnv("TEST_API_BASE_URL"); ok {
		baseURL = envURL
	}
	if !testutil.CheckTestServer(t, baseURL) {
		return
	}
	client := langsmith.NewClient(
		option.WithBaseURL(baseURL),
		option.WithAPIKey("My API Key"),
		option.WithTenantID("My Tenant ID"),
	)
	_, err := client.Sandboxes.Commands.New(
		context.TODO(),
		"sandbox_id",
		langsmith.SandboxCommandNewParams{
			Command:   langsmith.F[langsmith.SandboxCommandNewParamsCommandUnion](shared.UnionString("string")),
			CommandID: langsmith.F("command_id"),
			KeepAlive: langsmith.F(true),
			OnExit: langsmith.F(langsmith.SandboxCommandNewParamsOnExit{
				URL: langsmith.F("url"),
				Headers: langsmith.F(map[string]string{
					"foo": "string",
				}),
				Metadata: langsmith.F(map[string]interface{}{
					"foo": "bar",
				}),
			}),
			RunConfig: langsmith.F(langsmith.SandboxCommandNewParamsRunConfig{
				EnvVars: langsmith.F(map[string]string{
					"foo": "string",
				}),
				User:    langsmith.F("user"),
				WorkDir: langsmith.F("work_dir"),
			}),
			Shell:          langsmith.F("shell"),
			Stdin:          langsmith.F("U3RhaW5sZXNzIHJvY2tz"),
			TimeoutSeconds: langsmith.F(int64(0)),
		},
	)
	if err != nil {
		var apierr *langsmith.Error
		if errors.As(err, &apierr) {
			t.Log(string(apierr.DumpRequest(true)))
		}
		t.Fatalf("err should be nil: %s", err.Error())
	}
}
