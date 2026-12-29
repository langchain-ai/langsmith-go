// File generated from our OpenAPI spec by Stainless. See CONTRIBUTING.md for details.

package shared

import (
	"time"
)

type UnionTime time.Time

func (UnionTime) ImplementsExampleGetParamsAsOfUnion()                   {}
func (UnionTime) ImplementsExampleListParamsAsOfUnion()                  {}
func (UnionTime) ImplementsExampleGetCountParamsAsOfUnion()              {}
func (UnionTime) ImplementsDatasetCloneParamsAsOfUnion()                 {}
func (UnionTime) ImplementsDatasetUpdateTagsParamsAsOfUnion()            {}
func (UnionTime) ImplementsDatasetVersionGetDiffParamsFromVersionUnion() {}
func (UnionTime) ImplementsDatasetVersionGetDiffParamsToVersionUnion()   {}
func (UnionTime) ImplementsDatasetSplitGetParamsAsOfUnion()              {}

type UnionString string

func (UnionString) ImplementsExampleNewParamsSplitUnion()                       {}
func (UnionString) ImplementsExampleGetParamsAsOfUnion()                        {}
func (UnionString) ImplementsExampleUpdateParamsSplitUnion()                    {}
func (UnionString) ImplementsExampleListParamsAsOfUnion()                       {}
func (UnionString) ImplementsExampleGetCountParamsAsOfUnion()                   {}
func (UnionString) ImplementsExampleBulkNewParamsBodySplitUnion()               {}
func (UnionString) ImplementsExampleBulkPatchAllParamsBodySplitUnion()          {}
func (UnionString) ImplementsExampleValidationResultSplitUnion()                {}
func (UnionString) ImplementsDatasetUpdateParamsPatchExamplesSplitUnion()       {}
func (UnionString) ImplementsDatasetCloneParamsAsOfUnion()                      {}
func (UnionString) ImplementsDatasetCloneParamsSplitUnion()                     {}
func (UnionString) ImplementsDatasetUpdateTagsParamsAsOfUnion()                 {}
func (UnionString) ImplementsDatasetVersionGetDiffParamsFromVersionUnion()      {}
func (UnionString) ImplementsDatasetVersionGetDiffParamsToVersionUnion()        {}
func (UnionString) ImplementsDatasetSplitGetParamsAsOfUnion()                   {}
func (UnionString) ImplementsEvaluatorNewRuleParamsSpendLimitLimitUsdUnion()    {}
func (UnionString) ImplementsModelPriceNewParamsCompletionCostUnion()           {}
func (UnionString) ImplementsModelPriceNewParamsPromptCostUnion()               {}
func (UnionString) ImplementsModelPriceNewParamsCompletionCostDetailsUnion()    {}
func (UnionString) ImplementsModelPriceNewParamsPromptCostDetailsUnion()        {}
func (UnionString) ImplementsModelPriceUpdateParamsCompletionCostUnion()        {}
func (UnionString) ImplementsModelPriceUpdateParamsPromptCostUnion()            {}
func (UnionString) ImplementsModelPriceUpdateParamsCompletionCostDetailsUnion() {}
func (UnionString) ImplementsModelPriceUpdateParamsPromptCostDetailsUnion()     {}
func (UnionString) ImplementsFeedbackCreateSchemaCorrectionUnionParam()         {}
func (UnionString) ImplementsFeedbackCreateSchemaValueUnionParam()              {}
func (UnionString) ImplementsFeedbackSchemaCorrectionUnion()                    {}
func (UnionString) ImplementsFeedbackSchemaValueUnion()                         {}
func (UnionString) ImplementsFeedbackUpdateParamsCorrectionUnion()              {}
func (UnionString) ImplementsFeedbackUpdateParamsValueUnion()                   {}
func (UnionString) ImplementsFeedbackListParamsRunUnion()                       {}
func (UnionString) ImplementsFeedbackListParamsSessionUnion()                   {}
func (UnionString) ImplementsFeedbackTokenGetParamsValueUnion()                 {}
func (UnionString) ImplementsFeedbackTokenUpdateParamsCorrectionUnion()         {}
func (UnionString) ImplementsFeedbackTokenUpdateParamsValueUnion()              {}
func (UnionString) ImplementsSandboxResponseStartupCommandUnion()               {}
func (UnionString) ImplementsSnapshotResponseStartupCommandUnion()              {}
func (UnionString) ImplementsSandboxCommandNewParamsCommandUnion()              {}
func (UnionString) ImplementsSandboxBoxNewParamsStartupCommandUnion()           {}
func (UnionString) ImplementsSandboxBoxUpdateParamsStartupCommandUnion()        {}
func (UnionString) ImplementsSandboxBoxNewSnapshotParamsStartupCommandUnion()   {}
func (UnionString) ImplementsSandboxSnapshotNewParamsStartupCommandUnion()      {}

type UnionBool bool

func (UnionBool) ImplementsFeedbackCreateSchemaScoreUnionParam() {}
func (UnionBool) ImplementsFeedbackCreateSchemaValueUnionParam() {}
func (UnionBool) ImplementsFeedbackSchemaScoreUnion()            {}
func (UnionBool) ImplementsFeedbackSchemaValueUnion()            {}
func (UnionBool) ImplementsFeedbackUpdateParamsScoreUnion()      {}
func (UnionBool) ImplementsFeedbackUpdateParamsValueUnion()      {}
func (UnionBool) ImplementsFeedbackTokenGetParamsScoreUnion()    {}
func (UnionBool) ImplementsFeedbackTokenGetParamsValueUnion()    {}
func (UnionBool) ImplementsFeedbackTokenUpdateParamsScoreUnion() {}
func (UnionBool) ImplementsFeedbackTokenUpdateParamsValueUnion() {}

type UnionFloat float64

func (UnionFloat) ImplementsCustomChartsSectionChartsSingleCustomChartResponseSerializedDataValueUnion() {
}
func (UnionFloat) ImplementsCustomChartsSectionSubSectionsChartsDataValueUnion() {}
func (UnionFloat) ImplementsChartPreviewResponseDataValueUnion()                 {}
func (UnionFloat) ImplementsEvaluatorNewRuleParamsSpendLimitLimitUsdUnion()      {}
func (UnionFloat) ImplementsModelPriceNewParamsCompletionCostUnion()             {}
func (UnionFloat) ImplementsModelPriceNewParamsPromptCostUnion()                 {}
func (UnionFloat) ImplementsModelPriceNewParamsCompletionCostDetailsUnion()      {}
func (UnionFloat) ImplementsModelPriceNewParamsPromptCostDetailsUnion()          {}
func (UnionFloat) ImplementsModelPriceUpdateParamsCompletionCostUnion()          {}
func (UnionFloat) ImplementsModelPriceUpdateParamsPromptCostUnion()              {}
func (UnionFloat) ImplementsModelPriceUpdateParamsCompletionCostDetailsUnion()   {}
func (UnionFloat) ImplementsModelPriceUpdateParamsPromptCostDetailsUnion()       {}
func (UnionFloat) ImplementsFeedbackCreateSchemaScoreUnionParam()                {}
func (UnionFloat) ImplementsFeedbackCreateSchemaValueUnionParam()                {}
func (UnionFloat) ImplementsFeedbackSchemaScoreUnion()                           {}
func (UnionFloat) ImplementsFeedbackSchemaValueUnion()                           {}
func (UnionFloat) ImplementsFeedbackUpdateParamsScoreUnion()                     {}
func (UnionFloat) ImplementsFeedbackUpdateParamsValueUnion()                     {}
func (UnionFloat) ImplementsFeedbackTokenGetParamsScoreUnion()                   {}
func (UnionFloat) ImplementsFeedbackTokenGetParamsValueUnion()                   {}
func (UnionFloat) ImplementsFeedbackTokenUpdateParamsScoreUnion()                {}
func (UnionFloat) ImplementsFeedbackTokenUpdateParamsValueUnion()                {}
