package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"

	langsmith "github.com/langchain-ai/langsmith-go"
	"github.com/langchain-ai/langsmith-go/cli/internal/client"
	"github.com/langchain-ai/langsmith-go/cli/internal/output"
	"github.com/langchain-ai/langsmith-go/option"
	"github.com/spf13/cobra"
)

func newDatasetCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "datasets",
		Aliases: []string{"dataset"},
		Short:   "Create, manage, and inspect evaluation datasets",
		Long: `Create, manage, and inspect evaluation datasets.

Datasets are collections of input/output examples used for evaluating
LLM applications. They can be created manually, uploaded from files,
or exported to local files.

List results are paginated and return at most 100 datasets by default
(use --limit to change).

Examples:
  langsmith datasets list
  langsmith datasets get my-dataset
  langsmith datasets create --name my-dataset
  langsmith datasets export my-dataset ./export.json
  langsmith datasets upload data.json --name new-dataset`,
	}

	cmd.AddCommand(newDatasetListCmd())
	cmd.AddCommand(newDatasetGetCmd())
	cmd.AddCommand(newDatasetCreateCmd())
	cmd.AddCommand(newDatasetDeleteCmd())
	cmd.AddCommand(newDatasetExportCmd())
	cmd.AddCommand(newDatasetUploadCmd())

	return cmd
}

func newDatasetListCmd() *cobra.Command {
	var (
		limit        int
		nameContains string
		outputFile   string
	)

	cmd := &cobra.Command{
		Use:   "list",
		Short: "List all datasets in the workspace (default: 100)",
		Run: func(cmd *cobra.Command, args []string) {
			c := MustGetClient()
			ctx := context.Background()

			pageSize := int64(100)
			if limit > 0 && int64(limit) < pageSize {
				pageSize = int64(limit)
			}
			params := langsmith.DatasetListV2Params{
				PageSize: langsmith.F(pageSize),
			}
			if nameContains != "" {
				params.NameContains = langsmith.F(nameContains)
			}

			datasets, err := listDatasets(ctx, c, params, limit)
			if err != nil {
				ExitErrorf("listing datasets: %v", err)
			}
			fmt_ := GetFormat()

			if fmt_ == "pretty" {
				columns := []string{"Name", "ID", "Description", "Examples", "Created"}
				var rows [][]string
				for _, ds := range datasets {
					id := ds.ID
					desc := ds.Description
					if len(desc) > 50 {
						desc = desc[:50]
					}
					created := "N/A"
					if !ds.CreatedAt.IsZero() {
						created = ds.CreatedAt.Format("2006-01-02")
					}
					rows = append(rows, []string{
						ds.Name, id, desc,
						fmt.Sprintf("%d", ds.ExampleCount),
						created,
					})
				}
				output.OutputTable(columns, rows, "Datasets")
			} else {
				var data []map[string]any
				for _, ds := range datasets {
					data = append(data, map[string]any{
						"id":            ds.ID,
						"name":          ds.Name,
						"description":   nilStr(ds.Description),
						"data_type":     nilStr(string(ds.DataType)),
						"example_count": ds.ExampleCount,
						"created_at":    formatTimeISO(ds.CreatedAt),
					})
				}
				if err := output.OutputJSON(data, outputFile); err != nil {
					ExitErrorf("%v", err)
				}
			}
		},
	}

	cmd.Flags().IntVarP(&limit, "limit", "n", 100, "Maximum number of datasets to return")
	cmd.Flags().StringVar(&nameContains, "name-contains", "", "Filter datasets by name substring")
	cmd.Flags().StringVarP(&outputFile, "output", "o", "", "Write JSON output to a file")

	return cmd
}

func newDatasetGetCmd() *cobra.Command {
	var outputFile string

	cmd := &cobra.Command{
		Use:   "get NAME_OR_ID",
		Short: "Get dataset details by name or UUID",
		Args:  cobra.ExactArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			c := MustGetClient()
			ctx := context.Background()

			ds, err := resolveDataset(ctx, c, args[0])
			if err != nil {
				ExitErrorf("%v", err)
			}

			data := map[string]any{
				"id":            ds.ID,
				"name":          ds.Name,
				"description":   nilStr(ds.Description),
				"data_type":     nilStr(string(ds.DataType)),
				"example_count": ds.ExampleCount,
				"created_at":    formatTimeISO(ds.CreatedAt),
			}

			fmt_ := GetFormat()
			if fmt_ == "pretty" {
				if err := output.PrintOutput(data, "pretty", outputFile); err != nil {
					ExitErrorf("%v", err)
				}
			} else {
				if err := output.OutputJSON(data, outputFile); err != nil {
					ExitErrorf("%v", err)
				}
			}
		},
	}

	cmd.Flags().StringVarP(&outputFile, "output", "o", "", "Write JSON output to a file")
	return cmd
}

func newDatasetCreateCmd() *cobra.Command {
	var (
		name        string
		description string
		ifNotExists bool
	)

	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a new empty dataset",
		Long: `Create a new empty dataset.

With --if-not-exists, a dataset that already has the name is returned instead
of failing with a conflict; its "status" is "exists" rather than "created".`,
		Run: func(cmd *cobra.Command, args []string) {
			c := MustGetClient()
			ctx := context.Background()

			params := langsmith.DatasetNewParams{
				Name: langsmith.F(name),
			}
			if description != "" {
				params.Description = langsmith.F(description)
			}

			status := "created"
			ds, err := c.SDK.Datasets.New(ctx, params)
			if err != nil {
				var existing *langsmith.Dataset
				if ifNotExists && isHTTP409(err) {
					existing = findDatasetByName(ctx, c, name)
				}
				if existing == nil {
					ExitErrorf("creating dataset: %v", err)
				}
				ds, status = existing, "exists"
			}

			if err := output.OutputJSON(map[string]any{
				"status":      status,
				"id":          ds.ID,
				"name":        ds.Name,
				"description": nilStr(ds.Description),
				"created_at":  formatTimeISO(ds.CreatedAt),
			}, ""); err != nil {
				ExitErrorf("%v", err)
			}
		},
	}

	cmd.Flags().StringVar(&name, "name", "", "Name for the new dataset (required)")
	cmd.Flags().StringVar(&description, "description", "", "Optional description")
	cmd.Flags().BoolVar(&ifNotExists, "if-not-exists", false, "Return the existing dataset with this name instead of failing")
	_ = cmd.MarkFlagRequired("name")

	return cmd
}

// findDatasetByName returns the dataset named exactly name, or nil when the
// lookup fails or finds none.
func findDatasetByName(ctx context.Context, c *client.Client, name string) *langsmith.Dataset {
	datasets, err := listDatasets(ctx, c, langsmith.DatasetListV2Params{Name: langsmith.F(name)}, 0)
	if err != nil {
		return nil
	}
	for i := range datasets {
		if datasets[i].Name == name {
			return &datasets[i]
		}
	}
	return nil
}

func newDatasetDeleteCmd() *cobra.Command {
	var yes bool

	cmd := &cobra.Command{
		Use:   "delete NAME_OR_ID",
		Short: "Delete a dataset by name or UUID",
		Args:  cobra.ExactArgs(1),
		RunE: errorsToStderr(func(cmd *cobra.Command, args []string) error {
			c := MustGetClient()
			ctx := context.Background()

			ds, err := resolveDataset(ctx, c, args[0])
			if err != nil {
				return err
			}

			if !yes || dryRunRequested(cmd) {
				if err := confirmDelete(cmd, deleteConfirmation{
					acceptsUnterminated: true,
					target:              "the dataset and all of its examples",
					identity:            fmt.Sprintf("Dataset: %q (id: %s)", ds.Name, ds.ID),
				}); err != nil {
					return err
				}
			}

			if _, err := c.SDK.Datasets.Delete(ctx, ds.ID); err != nil {
				return fmt.Errorf("deleting dataset: %w", err)
			}

			return output.OutputJSON(map[string]any{
				"status": "deleted",
				"id":     ds.ID,
				"name":   ds.Name,
			}, "")
		}),
	}

	addYesFlag(cmd, &yes, "Skip confirmation prompt")
	return cmd
}

func newDatasetExportCmd() *cobra.Command {
	var limit int

	cmd := &cobra.Command{
		Use:   "export NAME_OR_ID OUTPUT_FILE",
		Short: "Export dataset examples to a JSON file",
		Args:  cobra.ExactArgs(2),
		Run: func(cmd *cobra.Command, args []string) {
			nameOrID := args[0]
			outputFile := args[1]

			c := MustGetClient()
			ctx := context.Background()

			ds, err := resolveDataset(ctx, c, nameOrID)
			if err != nil {
				ExitErrorf("%v", err)
			}

			exportPageSize := int64(20)
			if limit > 0 && int64(limit) < exportPageSize {
				exportPageSize = int64(limit)
			}
			var allExamples []langsmith.Example
			pager := c.SDK.Examples.ListAutoPaging(ctx, langsmith.ExampleListParams{
				Dataset: langsmith.F(ds.ID),
				Limit:   langsmith.F(exportPageSize),
			})
			for pager.Next() {
				allExamples = append(allExamples, pager.Current())
				if limit > 0 && len(allExamples) >= limit {
					break
				}
			}
			if err := pager.Err(); err != nil {
				ExitErrorf("listing examples: %v", err)
			}

			// Rows carry the server's raw JSON so large integers are written
			// exactly instead of passing through float64.
			var data []map[string]any
			for _, ex := range allExamples {
				row := map[string]any{
					"inputs":  rawOr(ex.JSON.Inputs.Raw(), ex.Inputs),
					"outputs": rawOr(ex.JSON.Outputs.Raw(), ex.Outputs),
				}
				if len(ex.Metadata) > 0 {
					row["metadata"] = rawOr(ex.JSON.Metadata.Raw(), ex.Metadata)
				}
				data = append(data, row)
			}

			jsonBytes, _ := json.MarshalIndent(data, "", "  ")
			if err := os.WriteFile(outputFile, jsonBytes, 0644); err != nil {
				ExitErrorf("writing file: %v", err)
			}

			if err := output.OutputJSON(map[string]any{
				"status":  "exported",
				"dataset": ds.Name,
				"count":   len(data),
				"path":    outputFile,
			}, ""); err != nil {
				ExitErrorf("%v", err)
			}
		},
	}

	cmd.Flags().IntVarP(&limit, "limit", "n", 100, "Maximum number of examples to export")
	return cmd
}

func newDatasetUploadCmd() *cobra.Command {
	var (
		name        string
		description string
	)

	cmd := &cobra.Command{
		Use:   "upload FILE_PATH",
		Short: "Upload a JSON file as a new dataset",
		Args:  cobra.ExactArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			filePath := args[0]

			c := MustGetClient()
			ctx := context.Background()

			fileData, err := os.ReadFile(filePath)
			if err != nil {
				ExitErrorf("reading file: %v", err)
			}

			rawData, err := decodeJSONKeepNumbers(fileData)
			if err != nil {
				ExitErrorf("parsing JSON: %v", err)
			}

			var items []map[string]any
			switch v := rawData.(type) {
			case []any:
				for _, item := range v {
					if m, ok := item.(map[string]any); ok {
						items = append(items, m)
					}
				}
			case map[string]any:
				items = []map[string]any{v}
			default:
				ExitError("JSON file must be an array or object")
			}

			// Create dataset
			dsParams := langsmith.DatasetNewParams{
				Name: langsmith.F(name),
			}
			if description != "" {
				dsParams.Description = langsmith.F(description)
			}

			ds, err := c.SDK.Datasets.New(ctx, dsParams)
			if err != nil {
				ExitErrorf("creating dataset: %v", err)
			}

			// Create examples. The body is encoded with encoding/json rather
			// than the SDK params so null values inside inputs, outputs and
			// metadata reach the server instead of being dropped.
			for _, item := range items {
				body := map[string]any{"dataset_id": ds.ID}
				if inp, ok := item["inputs"].(map[string]any); ok {
					body["inputs"] = inp
					// Only an {inputs, outputs, metadata} row has example metadata.
					// A flat row is all input, including any "metadata" key in it.
					if md, ok := item["metadata"].(map[string]any); ok {
						body["metadata"] = md
					}
				} else {
					body["inputs"] = item
				}
				if out, ok := item["outputs"].(map[string]any); ok {
					body["outputs"] = out // older servers reject reference_outputs
				}
				req, err := json.Marshal(body)
				if err != nil {
					ExitErrorf("encoding example: %v", err)
				}
				if _, err := c.SDK.Examples.New(ctx, langsmith.ExampleNewParams{},
					option.WithRequestBody("application/json", req),
				); err != nil {
					ExitErrorf("creating example: %v", err)
				}
			}

			if err := output.OutputJSON(map[string]any{
				"status":        "uploaded",
				"dataset_id":    ds.ID,
				"dataset_name":  name,
				"example_count": len(items),
			}, ""); err != nil {
				ExitErrorf("%v", err)
			}
		},
	}

	cmd.Flags().StringVar(&name, "name", "", "Name for the new dataset (required)")
	cmd.Flags().StringVar(&description, "description", "", "Optional description")
	_ = cmd.MarkFlagRequired("name")

	return cmd
}

// decodeJSONKeepNumbers parses a whole JSON document, keeping numbers as
// json.Number so large integers aren't rounded through float64.
func decodeJSONKeepNumbers(data []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, fmt.Errorf("unexpected data after the top-level value")
	}
	return v, nil
}

// rawOr returns raw as json.RawMessage when the SDK kept the field's JSON,
// and fallback otherwise.
func rawOr(raw string, fallback any) any {
	if raw == "" {
		return fallback
	}
	return json.RawMessage(raw)
}
