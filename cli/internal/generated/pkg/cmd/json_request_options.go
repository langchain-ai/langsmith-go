package cmd

import (
	"github.com/langchain-ai/langsmith-go/cli/internal/generated/internal/apiquery"
	"github.com/langchain-ai/langsmith-go/option"
	"github.com/urfave/cli/v3"
)

func JSONRequestOptions(cmd *cli.Command) ([]option.RequestOption, error) {
	return flagOptions(cmd, apiquery.NestedQueryFormatBrackets, apiquery.ArrayQueryFormatRepeat, ApplicationJSON, false)
}
