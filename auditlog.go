// File generated from our OpenAPI spec by Stainless. See CONTRIBUTING.md for details.

package langsmith

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/langchain-ai/langsmith-go/internal/apijson"
	"github.com/langchain-ai/langsmith-go/internal/apiquery"
	"github.com/langchain-ai/langsmith-go/internal/param"
	"github.com/langchain-ai/langsmith-go/internal/requestconfig"
	"github.com/langchain-ai/langsmith-go/option"
	"github.com/langchain-ai/langsmith-go/packages/pagination"
)

// AuditLogService contains methods and other services that help with interacting
// with the langChain API.
//
// Note, unlike clients, this service does not read variables from the environment
// automatically. You should not instantiate this service directly, and instead use
// the [NewAuditLogService] method instead.
type AuditLogService struct {
	Options []option.RequestOption
}

// NewAuditLogService generates a new service that applies the given options to
// each request. These options are applied after the parent client's options (if
// there is one), and before any request-specific options.
func NewAuditLogService(opts ...option.RequestOption) (r *AuditLogService) {
	r = &AuditLogService{}
	r.Options = opts
	return
}

// Retrieve audit log records for the authenticated user's organization in OCSF
// format.
//
// Requires both start_time and end_time parameters to filter logs within a date
// range. Returns the newest logs first. A page carries next_cursor, which is the
// value to send back as cursor for the next page, and null once the last page has
// been read.
//
// Returns results in OCSF API Activity (Class UID: 6003) format, which is
// compatible with security monitoring and SIEM tools. Reference:
// https://schema.ocsf.io/1.7.0/classes/api_activity
func (r *AuditLogService) List(ctx context.Context, query AuditLogListParams, opts ...option.RequestOption) (res *pagination.ItemsCursorLegacyGetPagination[AuditLogListResponse], err error) {
	var raw *http.Response
	opts = slices.Concat(r.Options, opts)
	opts = append([]option.RequestOption{option.WithResponseInto(&raw)}, opts...)
	path := "api/v1/audit-logs"
	cfg, err := requestconfig.NewRequestConfig(ctx, http.MethodGet, path, query, &res, opts...)
	if err != nil {
		return nil, err
	}
	err = cfg.Execute()
	if err != nil {
		return nil, err
	}
	res.SetPageConfig(cfg, raw)
	return res, nil
}

// Retrieve audit log records for the authenticated user's organization in OCSF
// format.
//
// Requires both start_time and end_time parameters to filter logs within a date
// range. Returns the newest logs first. A page carries next_cursor, which is the
// value to send back as cursor for the next page, and null once the last page has
// been read.
//
// Returns results in OCSF API Activity (Class UID: 6003) format, which is
// compatible with security monitoring and SIEM tools. Reference:
// https://schema.ocsf.io/1.7.0/classes/api_activity
func (r *AuditLogService) ListAutoPaging(ctx context.Context, query AuditLogListParams, opts ...option.RequestOption) *pagination.ItemsCursorLegacyGetPaginationAutoPager[AuditLogListResponse] {
	return pagination.NewItemsCursorLegacyGetPaginationAutoPager(r.List(ctx, query, opts...))
}

// List all possible audit log operation names, for populating filter UI.
//
// Independent of any operations actually recorded so far for the organization.
func (r *AuditLogService) ListOperations(ctx context.Context, opts ...option.RequestOption) (res *AuditLogListOperationsResponse, err error) {
	opts = slices.Concat(r.Options, opts)
	path := "api/v1/audit-logs/operations"
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodGet, path, nil, &res, opts...)
	return res, err
}

// OCSF API Activity event (Class UID: 6003).
//
// This represents an API call event in the OCSF format. Reference:
// https://schema.ocsf.io/1.7.0/classes/api_activity
//
// Remember to try to validate the OCSF event against the official OCSF schema
// validator API:
// https://schema.ocsf.io/doc/index.html#/Tools/SchemaWeb.SchemaController.validate
// Or with `test_ocsf_validates_against_schema()` in test_audit_logs_models.py.
type AuditLogListResponse struct {
	// Activity types for API Activity class.
	ActivityID   AuditLogListResponseActivityID `json:"activity_id" api:"required"`
	ActivityName string                         `json:"activity_name" api:"required"`
	// OCSF actor object.
	Actor AuditLogListResponseActor `json:"actor" api:"required"`
	// OCSF API details object.
	API AuditLogListResponseAPI `json:"api" api:"required"`
	// OCSF category names.
	CategoryName AuditLogListResponseCategoryName `json:"category_name" api:"required"`
	// OCSF category UIDs.
	CategoryUid AuditLogListResponseCategoryUid `json:"category_uid" api:"required"`
	// OCSF class names.
	ClassName AuditLogListResponseClassName `json:"class_name" api:"required"`
	// OCSF class UIDs.
	ClassUid AuditLogListResponseClassUid `json:"class_uid" api:"required"`
	// OCSF HTTP request object.
	HTTPRequest AuditLogListResponseHTTPRequest `json:"http_request" api:"required"`
	// OCSF HTTP response object.
	HTTPResponse AuditLogListResponseHTTPResponse `json:"http_response" api:"required"`
	// OCSF event metadata.
	Metadata  AuditLogListResponseMetadata   `json:"metadata" api:"required"`
	Resources []AuditLogListResponseResource `json:"resources" api:"required"`
	// Severity levels for OCSF events.
	SeverityID AuditLogListResponseSeverityID `json:"severity_id" api:"required"`
	// OCSF network endpoint object.
	SrcEndpoint AuditLogListResponseSrcEndpoint `json:"src_endpoint" api:"required"`
	Status      string                          `json:"status" api:"required"`
	// Status values for OCSF events.
	StatusID AuditLogListResponseStatusID `json:"status_id" api:"required"`
	Time     int64                        `json:"time" api:"required"`
	// OCSF type UIDs for API Activity (class_uid \* 100 + activity_id).
	TypeUid AuditLogListResponseTypeUid `json:"type_uid" api:"required"`
	// OCSF unmapped attribute for source-specific data.
	//
	// Reference: https://schema.ocsf.io/1.7.0/classes/base_event
	Unmapped AuditLogListResponseUnmapped `json:"unmapped" api:"required"`
	JSON     auditLogListResponseJSON     `json:"-"`
}

// auditLogListResponseJSON contains the JSON metadata for the struct
// [AuditLogListResponse]
type auditLogListResponseJSON struct {
	ActivityID   apijson.Field
	ActivityName apijson.Field
	Actor        apijson.Field
	API          apijson.Field
	CategoryName apijson.Field
	CategoryUid  apijson.Field
	ClassName    apijson.Field
	ClassUid     apijson.Field
	HTTPRequest  apijson.Field
	HTTPResponse apijson.Field
	Metadata     apijson.Field
	Resources    apijson.Field
	SeverityID   apijson.Field
	SrcEndpoint  apijson.Field
	Status       apijson.Field
	StatusID     apijson.Field
	Time         apijson.Field
	TypeUid      apijson.Field
	Unmapped     apijson.Field
	raw          string
	ExtraFields  map[string]apijson.Field
}

func (r *AuditLogListResponse) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r auditLogListResponseJSON) RawJSON() string {
	return r.raw
}

// Activity types for API Activity class.
type AuditLogListResponseActivityID int64

const (
	AuditLogListResponseActivityID0  AuditLogListResponseActivityID = 0
	AuditLogListResponseActivityID1  AuditLogListResponseActivityID = 1
	AuditLogListResponseActivityID2  AuditLogListResponseActivityID = 2
	AuditLogListResponseActivityID3  AuditLogListResponseActivityID = 3
	AuditLogListResponseActivityID4  AuditLogListResponseActivityID = 4
	AuditLogListResponseActivityID99 AuditLogListResponseActivityID = 99
)

func (r AuditLogListResponseActivityID) IsKnown() bool {
	switch r {
	case AuditLogListResponseActivityID0, AuditLogListResponseActivityID1, AuditLogListResponseActivityID2, AuditLogListResponseActivityID3, AuditLogListResponseActivityID4, AuditLogListResponseActivityID99:
		return true
	}
	return false
}

// OCSF actor object.
type AuditLogListResponseActor struct {
	// OCSF user object within actor.
	User AuditLogListResponseActorUser `json:"user" api:"required"`
	JSON auditLogListResponseActorJSON `json:"-"`
}

// auditLogListResponseActorJSON contains the JSON metadata for the struct
// [AuditLogListResponseActor]
type auditLogListResponseActorJSON struct {
	User        apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *AuditLogListResponseActor) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r auditLogListResponseActorJSON) RawJSON() string {
	return r.raw
}

// OCSF user object within actor.
type AuditLogListResponseActorUser struct {
	CredentialUid string                            `json:"credential_uid" api:"required,nullable" format:"uuid"`
	Uid           string                            `json:"uid" api:"required,nullable" format:"uuid"`
	JSON          auditLogListResponseActorUserJSON `json:"-"`
}

// auditLogListResponseActorUserJSON contains the JSON metadata for the struct
// [AuditLogListResponseActorUser]
type auditLogListResponseActorUserJSON struct {
	CredentialUid apijson.Field
	Uid           apijson.Field
	raw           string
	ExtraFields   map[string]apijson.Field
}

func (r *AuditLogListResponseActorUser) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r auditLogListResponseActorUserJSON) RawJSON() string {
	return r.raw
}

// OCSF API details object.
type AuditLogListResponseAPI struct {
	// Operations that are logged in audit_logs database table.
	Operation AuditLogListResponseAPIOperation `json:"operation" api:"required"`
	JSON      auditLogListResponseAPIJSON      `json:"-"`
}

// auditLogListResponseAPIJSON contains the JSON metadata for the struct
// [AuditLogListResponseAPI]
type auditLogListResponseAPIJSON struct {
	Operation   apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *AuditLogListResponseAPI) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r auditLogListResponseAPIJSON) RawJSON() string {
	return r.raw
}

// Operations that are logged in audit_logs database table.
type AuditLogListResponseAPIOperation string

const (
	AuditLogListResponseAPIOperationCreateAPIKey                           AuditLogListResponseAPIOperation = "create_api_key"
	AuditLogListResponseAPIOperationDeleteAPIKey                           AuditLogListResponseAPIOperation = "delete_api_key"
	AuditLogListResponseAPIOperationCreatePersonalAccessToken              AuditLogListResponseAPIOperation = "create_personal_access_token"
	AuditLogListResponseAPIOperationDeletePersonalAccessToken              AuditLogListResponseAPIOperation = "delete_personal_access_token"
	AuditLogListResponseAPIOperationRevokePersonalAccessToken              AuditLogListResponseAPIOperation = "revoke_personal_access_token"
	AuditLogListResponseAPIOperationReinstatePersonalAccessToken           AuditLogListResponseAPIOperation = "reinstate_personal_access_token"
	AuditLogListResponseAPIOperationCreateServiceKey                       AuditLogListResponseAPIOperation = "create_service_key"
	AuditLogListResponseAPIOperationDeleteServiceKey                       AuditLogListResponseAPIOperation = "delete_service_key"
	AuditLogListResponseAPIOperationUpdateServiceKey                       AuditLogListResponseAPIOperation = "update_service_key"
	AuditLogListResponseAPIOperationCreateRole                             AuditLogListResponseAPIOperation = "create_role"
	AuditLogListResponseAPIOperationUpdateRole                             AuditLogListResponseAPIOperation = "update_role"
	AuditLogListResponseAPIOperationDeleteRole                             AuditLogListResponseAPIOperation = "delete_role"
	AuditLogListResponseAPIOperationUpsertRoleRestriction                  AuditLogListResponseAPIOperation = "upsert_role_restriction"
	AuditLogListResponseAPIOperationInviteUserToOrg                        AuditLogListResponseAPIOperation = "invite_user_to_org"
	AuditLogListResponseAPIOperationInviteUsersToOrgBatch                  AuditLogListResponseAPIOperation = "invite_users_to_org_batch"
	AuditLogListResponseAPIOperationAddBasicAuthUsersToOrg                 AuditLogListResponseAPIOperation = "add_basic_auth_users_to_org"
	AuditLogListResponseAPIOperationUpdateBasicAuthUser                    AuditLogListResponseAPIOperation = "update_basic_auth_user"
	AuditLogListResponseAPIOperationDeleteOrgPendingMember                 AuditLogListResponseAPIOperation = "delete_org_pending_member"
	AuditLogListResponseAPIOperationUpdateOrgPendingMember                 AuditLogListResponseAPIOperation = "update_org_pending_member"
	AuditLogListResponseAPIOperationDeleteOrgMember                        AuditLogListResponseAPIOperation = "delete_org_member"
	AuditLogListResponseAPIOperationUpdateOrgMember                        AuditLogListResponseAPIOperation = "update_org_member"
	AuditLogListResponseAPIOperationCreateSSOSettings                      AuditLogListResponseAPIOperation = "create_sso_settings"
	AuditLogListResponseAPIOperationUpdateSSOSettings                      AuditLogListResponseAPIOperation = "update_sso_settings"
	AuditLogListResponseAPIOperationDeleteSSOSettings                      AuditLogListResponseAPIOperation = "delete_sso_settings"
	AuditLogListResponseAPIOperationUpdateDefaultSSOProvisionOrganization  AuditLogListResponseAPIOperation = "update_default_sso_provision_organization"
	AuditLogListResponseAPIOperationUpdateLoginMethods                     AuditLogListResponseAPIOperation = "update_login_methods"
	AuditLogListResponseAPIOperationCreateOidcIntegration                  AuditLogListResponseAPIOperation = "create_oidc_integration"
	AuditLogListResponseAPIOperationUpdateOidcIntegration                  AuditLogListResponseAPIOperation = "update_oidc_integration"
	AuditLogListResponseAPIOperationDeleteOidcIntegration                  AuditLogListResponseAPIOperation = "delete_oidc_integration"
	AuditLogListResponseAPIOperationCreateFederationRule                   AuditLogListResponseAPIOperation = "create_federation_rule"
	AuditLogListResponseAPIOperationUpdateFederationRule                   AuditLogListResponseAPIOperation = "update_federation_rule"
	AuditLogListResponseAPIOperationDeleteFederationRule                   AuditLogListResponseAPIOperation = "delete_federation_rule"
	AuditLogListResponseAPIOperationCreateOidcSSOSettings                  AuditLogListResponseAPIOperation = "create_oidc_sso_settings"
	AuditLogListResponseAPIOperationUpdateOidcSSOSettings                  AuditLogListResponseAPIOperation = "update_oidc_sso_settings"
	AuditLogListResponseAPIOperationDeleteOidcSSOSettings                  AuditLogListResponseAPIOperation = "delete_oidc_sso_settings"
	AuditLogListResponseAPIOperationDeleteOidcSSOLoginMethod               AuditLogListResponseAPIOperation = "delete_oidc_sso_login_method"
	AuditLogListResponseAPIOperationUpdateSSOLoginProtocol                 AuditLogListResponseAPIOperation = "update_sso_login_protocol"
	AuditLogListResponseAPIOperationUpdateOrganizationInfo                 AuditLogListResponseAPIOperation = "update_organization_info"
	AuditLogListResponseAPIOperationUpdateBusinessInfo                     AuditLogListResponseAPIOperation = "update_business_info"
	AuditLogListResponseAPIOperationUpdatePaymentPlan                      AuditLogListResponseAPIOperation = "update_payment_plan"
	AuditLogListResponseAPIOperationUpdatePaymentMethod                    AuditLogListResponseAPIOperation = "update_payment_method"
	AuditLogListResponseAPIOperationCreatePaymentSetupIntent               AuditLogListResponseAPIOperation = "create_payment_setup_intent"
	AuditLogListResponseAPIOperationCreatePaymentCheckoutSession           AuditLogListResponseAPIOperation = "create_payment_checkout_session"
	AuditLogListResponseAPIOperationConfirmPaymentCheckoutSession          AuditLogListResponseAPIOperation = "confirm_payment_checkout_session"
	AuditLogListResponseAPIOperationCreatePaymentAccountLink               AuditLogListResponseAPIOperation = "create_payment_account_link"
	AuditLogListResponseAPIOperationCreateWorkspace                        AuditLogListResponseAPIOperation = "create_workspace"
	AuditLogListResponseAPIOperationUpdateWorkspace                        AuditLogListResponseAPIOperation = "update_workspace"
	AuditLogListResponseAPIOperationDeleteWorkspace                        AuditLogListResponseAPIOperation = "delete_workspace"
	AuditLogListResponseAPIOperationAddMemberToWorkspace                   AuditLogListResponseAPIOperation = "add_member_to_workspace"
	AuditLogListResponseAPIOperationAddMembersToWorkspaceBatch             AuditLogListResponseAPIOperation = "add_members_to_workspace_batch"
	AuditLogListResponseAPIOperationDeleteWorkspaceMember                  AuditLogListResponseAPIOperation = "delete_workspace_member"
	AuditLogListResponseAPIOperationUpdateWorkspaceMember                  AuditLogListResponseAPIOperation = "update_workspace_member"
	AuditLogListResponseAPIOperationDeleteWorkspacePendingMember           AuditLogListResponseAPIOperation = "delete_workspace_pending_member"
	AuditLogListResponseAPIOperationUpdateWorkspacePendingMember           AuditLogListResponseAPIOperation = "update_workspace_pending_member"
	AuditLogListResponseAPIOperationReadWorkspaceEncryptedSecrets          AuditLogListResponseAPIOperation = "read_workspace_encrypted_secrets"
	AuditLogListResponseAPIOperationReadWorkspaceSecrets                   AuditLogListResponseAPIOperation = "read_workspace_secrets"
	AuditLogListResponseAPIOperationUpdateWorkspaceSecrets                 AuditLogListResponseAPIOperation = "update_workspace_secrets"
	AuditLogListResponseAPIOperationDeleteWorkspaceSecret                  AuditLogListResponseAPIOperation = "delete_workspace_secret"
	AuditLogListResponseAPIOperationUpsertWorkspaceSecret                  AuditLogListResponseAPIOperation = "upsert_workspace_secret"
	AuditLogListResponseAPIOperationReadOrgEncryptedSecrets                AuditLogListResponseAPIOperation = "read_org_encrypted_secrets"
	AuditLogListResponseAPIOperationUpdateOrgSecrets                       AuditLogListResponseAPIOperation = "update_org_secrets"
	AuditLogListResponseAPIOperationUnshareEntities                        AuditLogListResponseAPIOperation = "unshare_entities"
	AuditLogListResponseAPIOperationUpsertSlackAppConfiguration            AuditLogListResponseAPIOperation = "upsert_slack_app_configuration"
	AuditLogListResponseAPIOperationDeleteSlackAppConfiguration            AuditLogListResponseAPIOperation = "delete_slack_app_configuration"
	AuditLogListResponseAPIOperationUpsertGitHubAppConfiguration           AuditLogListResponseAPIOperation = "upsert_github_app_configuration"
	AuditLogListResponseAPIOperationUpdateGitHubAppConfiguration           AuditLogListResponseAPIOperation = "update_github_app_configuration"
	AuditLogListResponseAPIOperationDeleteGitHubAppConfiguration           AuditLogListResponseAPIOperation = "delete_github_app_configuration"
	AuditLogListResponseAPIOperationUpsertBuiltinOAuthApp                  AuditLogListResponseAPIOperation = "upsert_builtin_oauth_app"
	AuditLogListResponseAPIOperationDeleteBuiltinOAuthApp                  AuditLogListResponseAPIOperation = "delete_builtin_oauth_app"
	AuditLogListResponseAPIOperationUpsertGitlabConnection                 AuditLogListResponseAPIOperation = "upsert_gitlab_connection"
	AuditLogListResponseAPIOperationDeleteGitlabConnection                 AuditLogListResponseAPIOperation = "delete_gitlab_connection"
	AuditLogListResponseAPIOperationSetTenantHandle                        AuditLogListResponseAPIOperation = "set_tenant_handle"
	AuditLogListResponseAPIOperationCreateTagKey                           AuditLogListResponseAPIOperation = "create_tag_key"
	AuditLogListResponseAPIOperationUpdateTagKey                           AuditLogListResponseAPIOperation = "update_tag_key"
	AuditLogListResponseAPIOperationDeleteTagKey                           AuditLogListResponseAPIOperation = "delete_tag_key"
	AuditLogListResponseAPIOperationCreateTagValue                         AuditLogListResponseAPIOperation = "create_tag_value"
	AuditLogListResponseAPIOperationUpdateTagValue                         AuditLogListResponseAPIOperation = "update_tag_value"
	AuditLogListResponseAPIOperationDeleteTagValue                         AuditLogListResponseAPIOperation = "delete_tag_value"
	AuditLogListResponseAPIOperationCreateTagging                          AuditLogListResponseAPIOperation = "create_tagging"
	AuditLogListResponseAPIOperationDeleteTagging                          AuditLogListResponseAPIOperation = "delete_tagging"
	AuditLogListResponseAPIOperationCreateAgent                            AuditLogListResponseAPIOperation = "create_agent"
	AuditLogListResponseAPIOperationCreateAgentEnvironment                 AuditLogListResponseAPIOperation = "create_agent_environment"
	AuditLogListResponseAPIOperationUpdateAgent                            AuditLogListResponseAPIOperation = "update_agent"
	AuditLogListResponseAPIOperationDeleteAgent                            AuditLogListResponseAPIOperation = "delete_agent"
	AuditLogListResponseAPIOperationCreateAgentRuntimeBinding              AuditLogListResponseAPIOperation = "create_agent_runtime_binding"
	AuditLogListResponseAPIOperationUpdateAgentRuntime                     AuditLogListResponseAPIOperation = "update_agent_runtime"
	AuditLogListResponseAPIOperationCreateAgentEnvironmentAPIKey           AuditLogListResponseAPIOperation = "create_agent_environment_api_key"
	AuditLogListResponseAPIOperationDeleteAgentEnvironmentAPIKey           AuditLogListResponseAPIOperation = "delete_agent_environment_api_key"
	AuditLogListResponseAPIOperationCreateAgentFederatedLogin              AuditLogListResponseAPIOperation = "create_agent_federated_login"
	AuditLogListResponseAPIOperationDeleteAgentFederatedLogin              AuditLogListResponseAPIOperation = "delete_agent_federated_login"
	AuditLogListResponseAPIOperationDisableAgentEnvironment                AuditLogListResponseAPIOperation = "disable_agent_environment"
	AuditLogListResponseAPIOperationEnableAgentEnvironment                 AuditLogListResponseAPIOperation = "enable_agent_environment"
	AuditLogListResponseAPIOperationCreateTracerSession                    AuditLogListResponseAPIOperation = "create_tracer_session"
	AuditLogListResponseAPIOperationUpdateTracerSession                    AuditLogListResponseAPIOperation = "update_tracer_session"
	AuditLogListResponseAPIOperationDeleteTracerSession                    AuditLogListResponseAPIOperation = "delete_tracer_session"
	AuditLogListResponseAPIOperationDeleteTracerSessions                   AuditLogListResponseAPIOperation = "delete_tracer_sessions"
	AuditLogListResponseAPIOperationListRules                              AuditLogListResponseAPIOperation = "list_rules"
	AuditLogListResponseAPIOperationDeleteRuns                             AuditLogListResponseAPIOperation = "delete_runs"
	AuditLogListResponseAPIOperationShareRun                               AuditLogListResponseAPIOperation = "share_run"
	AuditLogListResponseAPIOperationUnshareRun                             AuditLogListResponseAPIOperation = "unshare_run"
	AuditLogListResponseAPIOperationShareThread                            AuditLogListResponseAPIOperation = "share_thread"
	AuditLogListResponseAPIOperationUnshareThread                          AuditLogListResponseAPIOperation = "unshare_thread"
	AuditLogListResponseAPIOperationCreateDataset                          AuditLogListResponseAPIOperation = "create_dataset"
	AuditLogListResponseAPIOperationCreateCsvDataset                       AuditLogListResponseAPIOperation = "create_csv_dataset"
	AuditLogListResponseAPIOperationCreateExperimentViaUpload              AuditLogListResponseAPIOperation = "create_experiment_via_upload"
	AuditLogListResponseAPIOperationCreatePlaygroundExperiment             AuditLogListResponseAPIOperation = "create_playground_experiment"
	AuditLogListResponseAPIOperationCreateComparativeExperiment            AuditLogListResponseAPIOperation = "create_comparative_experiment"
	AuditLogListResponseAPIOperationDeleteComparativeExperiment            AuditLogListResponseAPIOperation = "delete_comparative_experiment"
	AuditLogListResponseAPIOperationDeleteDataset                          AuditLogListResponseAPIOperation = "delete_dataset"
	AuditLogListResponseAPIOperationDeleteDatasets                         AuditLogListResponseAPIOperation = "delete_datasets"
	AuditLogListResponseAPIOperationUpdateDataset                          AuditLogListResponseAPIOperation = "update_dataset"
	AuditLogListResponseAPIOperationUpdateDatasetVersion                   AuditLogListResponseAPIOperation = "update_dataset_version"
	AuditLogListResponseAPIOperationUpdateDatasetSplits                    AuditLogListResponseAPIOperation = "update_dataset_splits"
	AuditLogListResponseAPIOperationShareDataset                           AuditLogListResponseAPIOperation = "share_dataset"
	AuditLogListResponseAPIOperationUnshareDataset                         AuditLogListResponseAPIOperation = "unshare_dataset"
	AuditLogListResponseAPIOperationCloneDataset                           AuditLogListResponseAPIOperation = "clone_dataset"
	AuditLogListResponseAPIOperationDownloadDataset                        AuditLogListResponseAPIOperation = "download_dataset"
	AuditLogListResponseAPIOperationCreateExample                          AuditLogListResponseAPIOperation = "create_example"
	AuditLogListResponseAPIOperationCreateExamples                         AuditLogListResponseAPIOperation = "create_examples"
	AuditLogListResponseAPIOperationUpdateExample                          AuditLogListResponseAPIOperation = "update_example"
	AuditLogListResponseAPIOperationUpdateExamples                         AuditLogListResponseAPIOperation = "update_examples"
	AuditLogListResponseAPIOperationUpdateExamplesMetadata                 AuditLogListResponseAPIOperation = "update_examples_metadata"
	AuditLogListResponseAPIOperationSyncExamples                           AuditLogListResponseAPIOperation = "sync_examples"
	AuditLogListResponseAPIOperationDeleteExample                          AuditLogListResponseAPIOperation = "delete_example"
	AuditLogListResponseAPIOperationDeleteExamples                         AuditLogListResponseAPIOperation = "delete_examples"
	AuditLogListResponseAPIOperationCreateBulkExport                       AuditLogListResponseAPIOperation = "create_bulk_export"
	AuditLogListResponseAPIOperationCancelBulkExport                       AuditLogListResponseAPIOperation = "cancel_bulk_export"
	AuditLogListResponseAPIOperationReadBulkExportDestination              AuditLogListResponseAPIOperation = "read_bulk_export_destination"
	AuditLogListResponseAPIOperationCreateBulkExportDestination            AuditLogListResponseAPIOperation = "create_bulk_export_destination"
	AuditLogListResponseAPIOperationUpdateBulkExportDestination            AuditLogListResponseAPIOperation = "update_bulk_export_destination"
	AuditLogListResponseAPIOperationDeleteBulkExportDestination            AuditLogListResponseAPIOperation = "delete_bulk_export_destination"
	AuditLogListResponseAPIOperationUpdateTtlSettings                      AuditLogListResponseAPIOperation = "update_ttl_settings"
	AuditLogListResponseAPIOperationUpdateWorkspacePatAccessPolicy         AuditLogListResponseAPIOperation = "update_workspace_pat_access_policy"
	AuditLogListResponseAPIOperationUpdateUsageLimit                       AuditLogListResponseAPIOperation = "update_usage_limit"
	AuditLogListResponseAPIOperationDeleteUsageLimit                       AuditLogListResponseAPIOperation = "delete_usage_limit"
	AuditLogListResponseAPIOperationCreateModelPriceMap                    AuditLogListResponseAPIOperation = "create_model_price_map"
	AuditLogListResponseAPIOperationUpdateModelPriceMap                    AuditLogListResponseAPIOperation = "update_model_price_map"
	AuditLogListResponseAPIOperationDeleteModelPriceMap                    AuditLogListResponseAPIOperation = "delete_model_price_map"
	AuditLogListResponseAPIOperationCreateChart                            AuditLogListResponseAPIOperation = "create_chart"
	AuditLogListResponseAPIOperationUpdateChart                            AuditLogListResponseAPIOperation = "update_chart"
	AuditLogListResponseAPIOperationDeleteChart                            AuditLogListResponseAPIOperation = "delete_chart"
	AuditLogListResponseAPIOperationCreateChartSection                     AuditLogListResponseAPIOperation = "create_chart_section"
	AuditLogListResponseAPIOperationUpdateChartSection                     AuditLogListResponseAPIOperation = "update_chart_section"
	AuditLogListResponseAPIOperationDeleteChartSection                     AuditLogListResponseAPIOperation = "delete_chart_section"
	AuditLogListResponseAPIOperationCloneChartSection                      AuditLogListResponseAPIOperation = "clone_chart_section"
	AuditLogListResponseAPIOperationCreateOrgChart                         AuditLogListResponseAPIOperation = "create_org_chart"
	AuditLogListResponseAPIOperationUpdateOrgChart                         AuditLogListResponseAPIOperation = "update_org_chart"
	AuditLogListResponseAPIOperationDeleteOrgChart                         AuditLogListResponseAPIOperation = "delete_org_chart"
	AuditLogListResponseAPIOperationCreateOrgChartSection                  AuditLogListResponseAPIOperation = "create_org_chart_section"
	AuditLogListResponseAPIOperationUpdateOrgChartSection                  AuditLogListResponseAPIOperation = "update_org_chart_section"
	AuditLogListResponseAPIOperationDeleteOrgChartSection                  AuditLogListResponseAPIOperation = "delete_org_chart_section"
	AuditLogListResponseAPIOperationCreatePromptWebhook                    AuditLogListResponseAPIOperation = "create_prompt_webhook"
	AuditLogListResponseAPIOperationUpdatePromptWebhook                    AuditLogListResponseAPIOperation = "update_prompt_webhook"
	AuditLogListResponseAPIOperationDeletePromptWebhook                    AuditLogListResponseAPIOperation = "delete_prompt_webhook"
	AuditLogListResponseAPIOperationTestPromptWebhook                      AuditLogListResponseAPIOperation = "test_prompt_webhook"
	AuditLogListResponseAPIOperationCreateDeployment                       AuditLogListResponseAPIOperation = "create_deployment"
	AuditLogListResponseAPIOperationUpdateDeployment                       AuditLogListResponseAPIOperation = "update_deployment"
	AuditLogListResponseAPIOperationDeleteDeployment                       AuditLogListResponseAPIOperation = "delete_deployment"
	AuditLogListResponseAPIOperationCancelDeploymentRuns                   AuditLogListResponseAPIOperation = "cancel_deployment_runs"
	AuditLogListResponseAPIOperationRunDeploymentOnBehalfOf                AuditLogListResponseAPIOperation = "run_deployment_on_behalf_of"
	AuditLogListResponseAPIOperationActOnDeploymentOnBehalfOf              AuditLogListResponseAPIOperation = "act_on_deployment_on_behalf_of"
	AuditLogListResponseAPIOperationUpdateDeploymentRunOnBehalfOf          AuditLogListResponseAPIOperation = "update_deployment_run_on_behalf_of"
	AuditLogListResponseAPIOperationCreateAccessPolicy                     AuditLogListResponseAPIOperation = "create_access_policy"
	AuditLogListResponseAPIOperationDeleteAccessPolicy                     AuditLogListResponseAPIOperation = "delete_access_policy"
	AuditLogListResponseAPIOperationListAccessPolicies                     AuditLogListResponseAPIOperation = "list_access_policies"
	AuditLogListResponseAPIOperationReadAccessPolicy                       AuditLogListResponseAPIOperation = "read_access_policy"
	AuditLogListResponseAPIOperationUpdateAccessPolicy                     AuditLogListResponseAPIOperation = "update_access_policy"
	AuditLogListResponseAPIOperationAttachAccessPolicies                   AuditLogListResponseAPIOperation = "attach_access_policies"
	AuditLogListResponseAPIOperationDetachAccessPolicies                   AuditLogListResponseAPIOperation = "detach_access_policies"
	AuditLogListResponseAPIOperationReadRoleAccessPolicies                 AuditLogListResponseAPIOperation = "read_role_access_policies"
	AuditLogListResponseAPIOperationReadTeamAccessPolicies                 AuditLogListResponseAPIOperation = "read_team_access_policies"
	AuditLogListResponseAPIOperationCreateTeam                             AuditLogListResponseAPIOperation = "create_team"
	AuditLogListResponseAPIOperationUpdateTeam                             AuditLogListResponseAPIOperation = "update_team"
	AuditLogListResponseAPIOperationDeleteTeam                             AuditLogListResponseAPIOperation = "delete_team"
	AuditLogListResponseAPIOperationAddTeamMembers                         AuditLogListResponseAPIOperation = "add_team_members"
	AuditLogListResponseAPIOperationAttachTeamAccessPolicy                 AuditLogListResponseAPIOperation = "attach_team_access_policy"
	AuditLogListResponseAPIOperationDetachTeamAccessPolicy                 AuditLogListResponseAPIOperation = "detach_team_access_policy"
	AuditLogListResponseAPIOperationRemoveTeamMember                       AuditLogListResponseAPIOperation = "remove_team_member"
	AuditLogListResponseAPIOperationCreateTeamWorkspaceGrant               AuditLogListResponseAPIOperation = "create_team_workspace_grant"
	AuditLogListResponseAPIOperationUpdateTeamWorkspaceGrant               AuditLogListResponseAPIOperation = "update_team_workspace_grant"
	AuditLogListResponseAPIOperationDeleteTeamWorkspaceGrant               AuditLogListResponseAPIOperation = "delete_team_workspace_grant"
	AuditLogListResponseAPIOperationReadUserGroupAccessPolicies            AuditLogListResponseAPIOperation = "read_user_group_access_policies"
	AuditLogListResponseAPIOperationCreateUserGroup                        AuditLogListResponseAPIOperation = "create_user_group"
	AuditLogListResponseAPIOperationUpdateUserGroup                        AuditLogListResponseAPIOperation = "update_user_group"
	AuditLogListResponseAPIOperationDeleteUserGroup                        AuditLogListResponseAPIOperation = "delete_user_group"
	AuditLogListResponseAPIOperationAddUserGroupMembers                    AuditLogListResponseAPIOperation = "add_user_group_members"
	AuditLogListResponseAPIOperationAttachUserGroupAccessPolicy            AuditLogListResponseAPIOperation = "attach_user_group_access_policy"
	AuditLogListResponseAPIOperationDetachUserGroupAccessPolicy            AuditLogListResponseAPIOperation = "detach_user_group_access_policy"
	AuditLogListResponseAPIOperationRemoveUserGroupMember                  AuditLogListResponseAPIOperation = "remove_user_group_member"
	AuditLogListResponseAPIOperationCreateUserGroupWorkspaceGrant          AuditLogListResponseAPIOperation = "create_user_group_workspace_grant"
	AuditLogListResponseAPIOperationUpdateUserGroupWorkspaceGrant          AuditLogListResponseAPIOperation = "update_user_group_workspace_grant"
	AuditLogListResponseAPIOperationDeleteUserGroupWorkspaceGrant          AuditLogListResponseAPIOperation = "delete_user_group_workspace_grant"
	AuditLogListResponseAPIOperationCreateScimToken                        AuditLogListResponseAPIOperation = "create_scim_token"
	AuditLogListResponseAPIOperationUpdateScimToken                        AuditLogListResponseAPIOperation = "update_scim_token"
	AuditLogListResponseAPIOperationDeleteScimToken                        AuditLogListResponseAPIOperation = "delete_scim_token"
	AuditLogListResponseAPIOperationCreateScimUser                         AuditLogListResponseAPIOperation = "create_scim_user"
	AuditLogListResponseAPIOperationUpdateScimUser                         AuditLogListResponseAPIOperation = "update_scim_user"
	AuditLogListResponseAPIOperationDeleteScimUser                         AuditLogListResponseAPIOperation = "delete_scim_user"
	AuditLogListResponseAPIOperationCreateScimGroup                        AuditLogListResponseAPIOperation = "create_scim_group"
	AuditLogListResponseAPIOperationUpdateScimGroup                        AuditLogListResponseAPIOperation = "update_scim_group"
	AuditLogListResponseAPIOperationDeleteScimGroup                        AuditLogListResponseAPIOperation = "delete_scim_group"
	AuditLogListResponseAPIOperationCreatePromptCanvasQuickAction          AuditLogListResponseAPIOperation = "create_prompt_canvas_quick_action"
	AuditLogListResponseAPIOperationUpdatePromptCanvasQuickAction          AuditLogListResponseAPIOperation = "update_prompt_canvas_quick_action"
	AuditLogListResponseAPIOperationDeletePromptCanvasQuickAction          AuditLogListResponseAPIOperation = "delete_prompt_canvas_quick_action"
	AuditLogListResponseAPIOperationCreateFleetUsageLimit                  AuditLogListResponseAPIOperation = "create_fleet_usage_limit"
	AuditLogListResponseAPIOperationUpdateFleetUsageLimit                  AuditLogListResponseAPIOperation = "update_fleet_usage_limit"
	AuditLogListResponseAPIOperationDeleteFleetUsageLimit                  AuditLogListResponseAPIOperation = "delete_fleet_usage_limit"
	AuditLogListResponseAPIOperationUpdateCredential                       AuditLogListResponseAPIOperation = "update_credential"
	AuditLogListResponseAPIOperationDeleteCredential                       AuditLogListResponseAPIOperation = "delete_credential"
	AuditLogListResponseAPIOperationCreateExperimentViewOverride           AuditLogListResponseAPIOperation = "create_experiment_view_override"
	AuditLogListResponseAPIOperationUpdateExperimentViewOverride           AuditLogListResponseAPIOperation = "update_experiment_view_override"
	AuditLogListResponseAPIOperationDeleteExperimentViewOverride           AuditLogListResponseAPIOperation = "delete_experiment_view_override"
	AuditLogListResponseAPIOperationCreateAlertRule                        AuditLogListResponseAPIOperation = "create_alert_rule"
	AuditLogListResponseAPIOperationUpdateAlertRule                        AuditLogListResponseAPIOperation = "update_alert_rule"
	AuditLogListResponseAPIOperationDeleteAlertRule                        AuditLogListResponseAPIOperation = "delete_alert_rule"
	AuditLogListResponseAPIOperationTestAlertRule                          AuditLogListResponseAPIOperation = "test_alert_rule"
	AuditLogListResponseAPIOperationCreateForgeConfiguration               AuditLogListResponseAPIOperation = "create_forge_configuration"
	AuditLogListResponseAPIOperationUpdateForgeConfiguration               AuditLogListResponseAPIOperation = "update_forge_configuration"
	AuditLogListResponseAPIOperationDeleteForgeConfiguration               AuditLogListResponseAPIOperation = "delete_forge_configuration"
	AuditLogListResponseAPIOperationTriggerForgeConfiguration              AuditLogListResponseAPIOperation = "trigger_forge_configuration"
	AuditLogListResponseAPIOperationAddAnnotationQueueReviewer             AuditLogListResponseAPIOperation = "add_annotation_queue_reviewer"
	AuditLogListResponseAPIOperationRemoveAnnotationQueueReviewer          AuditLogListResponseAPIOperation = "remove_annotation_queue_reviewer"
	AuditLogListResponseAPIOperationGetAnnotationQueueReviewers            AuditLogListResponseAPIOperation = "get_annotation_queue_reviewers"
	AuditLogListResponseAPIOperationCreateCustomView                       AuditLogListResponseAPIOperation = "create_custom_view"
	AuditLogListResponseAPIOperationUpdateCustomView                       AuditLogListResponseAPIOperation = "update_custom_view"
	AuditLogListResponseAPIOperationDeleteCustomView                       AuditLogListResponseAPIOperation = "delete_custom_view"
	AuditLogListResponseAPIOperationAddItemsToAnnotationQueue              AuditLogListResponseAPIOperation = "add_items_to_annotation_queue"
	AuditLogListResponseAPIOperationDeleteAnnotationQueueItem              AuditLogListResponseAPIOperation = "delete_annotation_queue_item"
	AuditLogListResponseAPIOperationUpdateAnnotationQueueItem              AuditLogListResponseAPIOperation = "update_annotation_queue_item"
	AuditLogListResponseAPIOperationSetAnnotationQueueItemFinal            AuditLogListResponseAPIOperation = "set_annotation_queue_item_final"
	AuditLogListResponseAPIOperationClearAnnotationQueueItemFinal          AuditLogListResponseAPIOperation = "clear_annotation_queue_item_final"
	AuditLogListResponseAPIOperationUpdateAnnotationQueueItemReview        AuditLogListResponseAPIOperation = "update_annotation_queue_item_review"
	AuditLogListResponseAPIOperationGetAnnotationQueueItemReviews          AuditLogListResponseAPIOperation = "get_annotation_queue_item_reviews"
	AuditLogListResponseAPIOperationGetAnnotationQueueItems                AuditLogListResponseAPIOperation = "get_annotation_queue_items"
	AuditLogListResponseAPIOperationSubmitNpsResponse                      AuditLogListResponseAPIOperation = "submit_nps_response"
	AuditLogListResponseAPIOperationSubmitProductFeedback                  AuditLogListResponseAPIOperation = "submit_product_feedback"
	AuditLogListResponseAPIOperationUpdateTraceFlightScore                 AuditLogListResponseAPIOperation = "update_trace_flight_score"
	AuditLogListResponseAPIOperationCreateResourceGrant                    AuditLogListResponseAPIOperation = "create_resource_grant"
	AuditLogListResponseAPIOperationUpdateResourceGrant                    AuditLogListResponseAPIOperation = "update_resource_grant"
	AuditLogListResponseAPIOperationDeleteResourceGrant                    AuditLogListResponseAPIOperation = "delete_resource_grant"
	AuditLogListResponseAPIOperationPromoteOrgResource                     AuditLogListResponseAPIOperation = "promote_org_resource"
	AuditLogListResponseAPIOperationListOrgResources                       AuditLogListResponseAPIOperation = "list_org_resources"
	AuditLogListResponseAPIOperationRemoveOrgResource                      AuditLogListResponseAPIOperation = "remove_org_resource"
	AuditLogListResponseAPIOperationCreateApprovalRule                     AuditLogListResponseAPIOperation = "create_approval_rule"
	AuditLogListResponseAPIOperationUpdateApprovalRule                     AuditLogListResponseAPIOperation = "update_approval_rule"
	AuditLogListResponseAPIOperationDeleteApprovalRule                     AuditLogListResponseAPIOperation = "delete_approval_rule"
	AuditLogListResponseAPIOperationDecideApprovalRequest                  AuditLogListResponseAPIOperation = "decide_approval_request"
	AuditLogListResponseAPIOperationCreateSnowflakeInstallation            AuditLogListResponseAPIOperation = "create_snowflake_installation"
	AuditLogListResponseAPIOperationDisableSnowflakeInstallation           AuditLogListResponseAPIOperation = "disable_snowflake_installation"
	AuditLogListResponseAPIOperationCreateMcpServer                        AuditLogListResponseAPIOperation = "create_mcp_server"
	AuditLogListResponseAPIOperationUpdateMcpServer                        AuditLogListResponseAPIOperation = "update_mcp_server"
	AuditLogListResponseAPIOperationDeleteMcpServer                        AuditLogListResponseAPIOperation = "delete_mcp_server"
	AuditLogListResponseAPIOperationRegisterMcpServerOAuth                 AuditLogListResponseAPIOperation = "register_mcp_server_oauth"
	AuditLogListResponseAPIOperationCreateMcpCredentialSession             AuditLogListResponseAPIOperation = "create_mcp_credential_session"
	AuditLogListResponseAPIOperationInvokeMcpServer                        AuditLogListResponseAPIOperation = "invoke_mcp_server"
	AuditLogListResponseAPIOperationInvokeMcpGateway                       AuditLogListResponseAPIOperation = "invoke_mcp_gateway"
	AuditLogListResponseAPIOperationCreateMcpGateway                       AuditLogListResponseAPIOperation = "create_mcp_gateway"
	AuditLogListResponseAPIOperationUpdateMcpGateway                       AuditLogListResponseAPIOperation = "update_mcp_gateway"
	AuditLogListResponseAPIOperationDeleteMcpGateway                       AuditLogListResponseAPIOperation = "delete_mcp_gateway"
	AuditLogListResponseAPIOperationRefreshMcpGatewayTools                 AuditLogListResponseAPIOperation = "refresh_mcp_gateway_tools"
	AuditLogListResponseAPIOperationUpdateMcpOidcConnection                AuditLogListResponseAPIOperation = "update_mcp_oidc_connection"
	AuditLogListResponseAPIOperationDeleteMcpOidcConnection                AuditLogListResponseAPIOperation = "delete_mcp_oidc_connection"
	AuditLogListResponseAPIOperationCreateMcpProfile                       AuditLogListResponseAPIOperation = "create_mcp_profile"
	AuditLogListResponseAPIOperationUpdateMcpProfile                       AuditLogListResponseAPIOperation = "update_mcp_profile"
	AuditLogListResponseAPIOperationDeleteMcpProfile                       AuditLogListResponseAPIOperation = "delete_mcp_profile"
	AuditLogListResponseAPIOperationCreateAgentPolicy                      AuditLogListResponseAPIOperation = "create_agent_policy"
	AuditLogListResponseAPIOperationUpdateAgentPolicy                      AuditLogListResponseAPIOperation = "update_agent_policy"
	AuditLogListResponseAPIOperationDeleteAgentPolicy                      AuditLogListResponseAPIOperation = "delete_agent_policy"
	AuditLogListResponseAPIOperationCreateCredential                       AuditLogListResponseAPIOperation = "create_credential"
	AuditLogListResponseAPIOperationReadCredentialSecret                   AuditLogListResponseAPIOperation = "read_credential_secret"
	AuditLogListResponseAPIOperationReadCredentialOauth2                   AuditLogListResponseAPIOperation = "read_credential_oauth2"
	AuditLogListResponseAPIOperationCreateOAuthProvider                    AuditLogListResponseAPIOperation = "create_oauth_provider"
	AuditLogListResponseAPIOperationUpdateOAuthProvider                    AuditLogListResponseAPIOperation = "update_oauth_provider"
	AuditLogListResponseAPIOperationDeleteOAuthProvider                    AuditLogListResponseAPIOperation = "delete_oauth_provider"
	AuditLogListResponseAPIOperationStartOAuthConnection                   AuditLogListResponseAPIOperation = "start_oauth_connection"
	AuditLogListResponseAPIOperationConfirmOAuthConnection                 AuditLogListResponseAPIOperation = "confirm_oauth_connection"
	AuditLogListResponseAPIOperationCompleteOAuthConnection                AuditLogListResponseAPIOperation = "complete_oauth_connection"
	AuditLogListResponseAPIOperationStartAgentAuthSecretInput              AuditLogListResponseAPIOperation = "start_agent_auth_secret_input"
	AuditLogListResponseAPIOperationCreateAgentAuthConnection              AuditLogListResponseAPIOperation = "create_agent_auth_connection"
	AuditLogListResponseAPIOperationUpdateAgentAuthConnection              AuditLogListResponseAPIOperation = "update_agent_auth_connection"
	AuditLogListResponseAPIOperationDeleteAgentAuthConnection              AuditLogListResponseAPIOperation = "delete_agent_auth_connection"
	AuditLogListResponseAPIOperationUpdateAgentAuthApp                     AuditLogListResponseAPIOperation = "update_agent_auth_app"
	AuditLogListResponseAPIOperationDeleteAgentAuthApp                     AuditLogListResponseAPIOperation = "delete_agent_auth_app"
	AuditLogListResponseAPIOperationCreateAgentAuthAppInstallation         AuditLogListResponseAPIOperation = "create_agent_auth_app_installation"
	AuditLogListResponseAPIOperationDeleteAgentAuthAppInstallation         AuditLogListResponseAPIOperation = "delete_agent_auth_app_installation"
	AuditLogListResponseAPIOperationCreateAgentAuthOidcIntegration         AuditLogListResponseAPIOperation = "create_agent_auth_oidc_integration"
	AuditLogListResponseAPIOperationUpdateAgentAuthOidcIntegration         AuditLogListResponseAPIOperation = "update_agent_auth_oidc_integration"
	AuditLogListResponseAPIOperationDeleteAgentAuthOidcIntegration         AuditLogListResponseAPIOperation = "delete_agent_auth_oidc_integration"
	AuditLogListResponseAPIOperationCreateAgentAuthOutboundIdentity        AuditLogListResponseAPIOperation = "create_agent_auth_outbound_identity"
	AuditLogListResponseAPIOperationUpdateAgentAuthOutboundIdentity        AuditLogListResponseAPIOperation = "update_agent_auth_outbound_identity"
	AuditLogListResponseAPIOperationDeleteAgentAuthOutboundIdentity        AuditLogListResponseAPIOperation = "delete_agent_auth_outbound_identity"
	AuditLogListResponseAPIOperationIssueAgentAuthOutboundIdentityToken    AuditLogListResponseAPIOperation = "issue_agent_auth_outbound_identity_token"
	AuditLogListResponseAPIOperationExchangeAgentAuthOutboundIdentityToken AuditLogListResponseAPIOperation = "exchange_agent_auth_outbound_identity_token"
	AuditLogListResponseAPIOperationUpdateAgentAuthSettings                AuditLogListResponseAPIOperation = "update_agent_auth_settings"
	AuditLogListResponseAPIOperationResolveAgentAuthAgent                  AuditLogListResponseAPIOperation = "resolve_agent_auth_agent"
	AuditLogListResponseAPIOperationLinkAgentAuthPrincipalIdentity         AuditLogListResponseAPIOperation = "link_agent_auth_principal_identity"
	AuditLogListResponseAPIOperationUnlinkAgentAuthPrincipalIdentity       AuditLogListResponseAPIOperation = "unlink_agent_auth_principal_identity"
	AuditLogListResponseAPIOperationCreateAgentAuthApp                     AuditLogListResponseAPIOperation = "create_agent_auth_app"
	AuditLogListResponseAPIOperationCreateDeploymentsGitHubRepository      AuditLogListResponseAPIOperation = "create_deployments_github_repository"
	AuditLogListResponseAPIOperationMintAgentAccessToken                   AuditLogListResponseAPIOperation = "mint_agent_access_token"
	AuditLogListResponseAPIOperationExchangeWorkloadToken                  AuditLogListResponseAPIOperation = "exchange_workload_token"
	AuditLogListResponseAPIOperationAccessResourceWithOversight            AuditLogListResponseAPIOperation = "access_resource_with_oversight"
	AuditLogListResponseAPIOperationCreateChannelSubscription              AuditLogListResponseAPIOperation = "create_channel_subscription"
	AuditLogListResponseAPIOperationDeleteChannelSubscription              AuditLogListResponseAPIOperation = "delete_channel_subscription"
	AuditLogListResponseAPIOperationCreateTool                             AuditLogListResponseAPIOperation = "create_tool"
	AuditLogListResponseAPIOperationUpdateTool                             AuditLogListResponseAPIOperation = "update_tool"
	AuditLogListResponseAPIOperationDeleteTool                             AuditLogListResponseAPIOperation = "delete_tool"
	AuditLogListResponseAPIOperationCreateConnection                       AuditLogListResponseAPIOperation = "create_connection"
	AuditLogListResponseAPIOperationUpdateConnection                       AuditLogListResponseAPIOperation = "update_connection"
	AuditLogListResponseAPIOperationDeleteConnection                       AuditLogListResponseAPIOperation = "delete_connection"
	AuditLogListResponseAPIOperationCreateMcpVendorSettings                AuditLogListResponseAPIOperation = "create_mcp_vendor_settings"
	AuditLogListResponseAPIOperationUpdateMcpVendorSettings                AuditLogListResponseAPIOperation = "update_mcp_vendor_settings"
	AuditLogListResponseAPIOperationDeleteMcpVendorSettings                AuditLogListResponseAPIOperation = "delete_mcp_vendor_settings"
	AuditLogListResponseAPIOperationCreateEvaluator                        AuditLogListResponseAPIOperation = "create_evaluator"
	AuditLogListResponseAPIOperationUpdateEvaluator                        AuditLogListResponseAPIOperation = "update_evaluator"
	AuditLogListResponseAPIOperationDeleteEvaluator                        AuditLogListResponseAPIOperation = "delete_evaluator"
	AuditLogListResponseAPIOperationBulkDeleteEvaluators                   AuditLogListResponseAPIOperation = "bulk_delete_evaluators"
	AuditLogListResponseAPIOperationTestEvaluator                          AuditLogListResponseAPIOperation = "test_evaluator"
	AuditLogListResponseAPIOperationUpsertFeatureDefaultModel              AuditLogListResponseAPIOperation = "upsert_feature_default_model"
	AuditLogListResponseAPIOperationDeleteFeatureDefaultModel              AuditLogListResponseAPIOperation = "delete_feature_default_model"
	AuditLogListResponseAPIOperationUpsertFeatureDisabledModel             AuditLogListResponseAPIOperation = "upsert_feature_disabled_model"
	AuditLogListResponseAPIOperationDeleteFeatureDisabledModel             AuditLogListResponseAPIOperation = "delete_feature_disabled_model"
	AuditLogListResponseAPIOperationCreateFleetWebhook                     AuditLogListResponseAPIOperation = "create_fleet_webhook"
	AuditLogListResponseAPIOperationUpdateFleetWebhook                     AuditLogListResponseAPIOperation = "update_fleet_webhook"
	AuditLogListResponseAPIOperationDeleteFleetWebhook                     AuditLogListResponseAPIOperation = "delete_fleet_webhook"
	AuditLogListResponseAPIOperationTestFleetWebhook                       AuditLogListResponseAPIOperation = "test_fleet_webhook"
	AuditLogListResponseAPIOperationCreateWebhookDestination               AuditLogListResponseAPIOperation = "create_webhook_destination"
	AuditLogListResponseAPIOperationUpdateWebhookDestination               AuditLogListResponseAPIOperation = "update_webhook_destination"
	AuditLogListResponseAPIOperationDeleteWebhookDestination               AuditLogListResponseAPIOperation = "delete_webhook_destination"
	AuditLogListResponseAPIOperationTestWebhookDestination                 AuditLogListResponseAPIOperation = "test_webhook_destination"
	AuditLogListResponseAPIOperationCreateCommit                           AuditLogListResponseAPIOperation = "create_commit"
	AuditLogListResponseAPIOperationCreateHubEnvironment                   AuditLogListResponseAPIOperation = "create_hub_environment"
	AuditLogListResponseAPIOperationUpdateHubEnvironment                   AuditLogListResponseAPIOperation = "update_hub_environment"
	AuditLogListResponseAPIOperationDeleteHubEnvironment                   AuditLogListResponseAPIOperation = "delete_hub_environment"
	AuditLogListResponseAPIOperationCreateDirectoryCommit                  AuditLogListResponseAPIOperation = "create_directory_commit"
	AuditLogListResponseAPIOperationDeleteDirectory                        AuditLogListResponseAPIOperation = "delete_directory"
	AuditLogListResponseAPIOperationCreateGatewayPolicy                    AuditLogListResponseAPIOperation = "create_gateway_policy"
	AuditLogListResponseAPIOperationUpdateGatewayPolicy                    AuditLogListResponseAPIOperation = "update_gateway_policy"
	AuditLogListResponseAPIOperationDeleteGatewayPolicy                    AuditLogListResponseAPIOperation = "delete_gateway_policy"
	AuditLogListResponseAPIOperationConnectGatewayVendorAdminKey           AuditLogListResponseAPIOperation = "connect_gateway_vendor_admin_key"
	AuditLogListResponseAPIOperationDisconnectGatewayVendorAdminKey        AuditLogListResponseAPIOperation = "disconnect_gateway_vendor_admin_key"
	AuditLogListResponseAPIOperationInvokeGateway                          AuditLogListResponseAPIOperation = "invoke_gateway"
	AuditLogListResponseAPIOperationPurchasePrepaidGatewayProviderCredits  AuditLogListResponseAPIOperation = "purchase_prepaid_gateway_provider_credits"
	AuditLogListResponseAPIOperationCreateSandboxProxyProfile              AuditLogListResponseAPIOperation = "create_sandbox_proxy_profile"
	AuditLogListResponseAPIOperationUpdateSandboxProxyProfile              AuditLogListResponseAPIOperation = "update_sandbox_proxy_profile"
	AuditLogListResponseAPIOperationDeleteSandboxProxyProfile              AuditLogListResponseAPIOperation = "delete_sandbox_proxy_profile"
	AuditLogListResponseAPIOperationCreateSandboxPolicy                    AuditLogListResponseAPIOperation = "create_sandbox_policy"
	AuditLogListResponseAPIOperationUpdateSandboxPolicy                    AuditLogListResponseAPIOperation = "update_sandbox_policy"
	AuditLogListResponseAPIOperationDeleteSandboxPolicy                    AuditLogListResponseAPIOperation = "delete_sandbox_policy"
	AuditLogListResponseAPIOperationCreateComputerEnvironment              AuditLogListResponseAPIOperation = "create_computer_environment"
	AuditLogListResponseAPIOperationUpdateComputerEnvironment              AuditLogListResponseAPIOperation = "update_computer_environment"
	AuditLogListResponseAPIOperationArchiveComputerEnvironment             AuditLogListResponseAPIOperation = "archive_computer_environment"
	AuditLogListResponseAPIOperationUpdateFleetFeedback                    AuditLogListResponseAPIOperation = "update_fleet_feedback"
	AuditLogListResponseAPIOperationDeleteFleetFeedback                    AuditLogListResponseAPIOperation = "delete_fleet_feedback"
	AuditLogListResponseAPIOperationTriggerFleetManagedToolsMigration      AuditLogListResponseAPIOperation = "trigger_fleet_managed_tools_migration"
	AuditLogListResponseAPIOperationListSandboxClaims                      AuditLogListResponseAPIOperation = "list_sandbox_claims"
	AuditLogListResponseAPIOperationGetSandboxClaim                        AuditLogListResponseAPIOperation = "get_sandbox_claim"
	AuditLogListResponseAPIOperationGetSandboxClaimStatus                  AuditLogListResponseAPIOperation = "get_sandbox_claim_status"
	AuditLogListResponseAPIOperationCreateSandboxClaim                     AuditLogListResponseAPIOperation = "create_sandbox_claim"
	AuditLogListResponseAPIOperationUpdateSandboxClaim                     AuditLogListResponseAPIOperation = "update_sandbox_claim"
	AuditLogListResponseAPIOperationDeleteSandboxClaim                     AuditLogListResponseAPIOperation = "delete_sandbox_claim"
	AuditLogListResponseAPIOperationBatchDeleteSandboxClaims               AuditLogListResponseAPIOperation = "batch_delete_sandbox_claims"
	AuditLogListResponseAPIOperationStartSandboxClaim                      AuditLogListResponseAPIOperation = "start_sandbox_claim"
	AuditLogListResponseAPIOperationStopSandboxClaim                       AuditLogListResponseAPIOperation = "stop_sandbox_claim"
	AuditLogListResponseAPIOperationGenerateSandboxServiceURL              AuditLogListResponseAPIOperation = "generate_sandbox_service_url"
	AuditLogListResponseAPIOperationGenerateSandboxDownloadURL             AuditLogListResponseAPIOperation = "generate_sandbox_download_url"
	AuditLogListResponseAPIOperationCaptureSandboxSnapshot                 AuditLogListResponseAPIOperation = "capture_sandbox_snapshot"
	AuditLogListResponseAPIOperationListSandboxSnapshots                   AuditLogListResponseAPIOperation = "list_sandbox_snapshots"
	AuditLogListResponseAPIOperationGetSandboxSnapshot                     AuditLogListResponseAPIOperation = "get_sandbox_snapshot"
	AuditLogListResponseAPIOperationCreateSandboxSnapshot                  AuditLogListResponseAPIOperation = "create_sandbox_snapshot"
	AuditLogListResponseAPIOperationTagSandboxSnapshot                     AuditLogListResponseAPIOperation = "tag_sandbox_snapshot"
	AuditLogListResponseAPIOperationDeleteSandboxSnapshot                  AuditLogListResponseAPIOperation = "delete_sandbox_snapshot"
	AuditLogListResponseAPIOperationListSandboxVolumes                     AuditLogListResponseAPIOperation = "list_sandbox_volumes"
	AuditLogListResponseAPIOperationGetSandboxVolume                       AuditLogListResponseAPIOperation = "get_sandbox_volume"
	AuditLogListResponseAPIOperationCreateSandboxVolume                    AuditLogListResponseAPIOperation = "create_sandbox_volume"
	AuditLogListResponseAPIOperationCloneSandboxVolume                     AuditLogListResponseAPIOperation = "clone_sandbox_volume"
	AuditLogListResponseAPIOperationUpdateSandboxVolume                    AuditLogListResponseAPIOperation = "update_sandbox_volume"
	AuditLogListResponseAPIOperationDeleteSandboxVolume                    AuditLogListResponseAPIOperation = "delete_sandbox_volume"
	AuditLogListResponseAPIOperationListSandboxRegistries                  AuditLogListResponseAPIOperation = "list_sandbox_registries"
	AuditLogListResponseAPIOperationGetSandboxRegistry                     AuditLogListResponseAPIOperation = "get_sandbox_registry"
	AuditLogListResponseAPIOperationCreateSandboxRegistry                  AuditLogListResponseAPIOperation = "create_sandbox_registry"
	AuditLogListResponseAPIOperationUpdateSandboxRegistry                  AuditLogListResponseAPIOperation = "update_sandbox_registry"
	AuditLogListResponseAPIOperationDeleteSandboxRegistry                  AuditLogListResponseAPIOperation = "delete_sandbox_registry"
	AuditLogListResponseAPIOperationListSandboxFunctions                   AuditLogListResponseAPIOperation = "list_sandbox_functions"
	AuditLogListResponseAPIOperationGetSandboxFunction                     AuditLogListResponseAPIOperation = "get_sandbox_function"
	AuditLogListResponseAPIOperationCreateSandboxFunction                  AuditLogListResponseAPIOperation = "create_sandbox_function"
	AuditLogListResponseAPIOperationUpdateSandboxFunction                  AuditLogListResponseAPIOperation = "update_sandbox_function"
	AuditLogListResponseAPIOperationDeploySandboxFunction                  AuditLogListResponseAPIOperation = "deploy_sandbox_function"
	AuditLogListResponseAPIOperationDeleteSandboxFunction                  AuditLogListResponseAPIOperation = "delete_sandbox_function"
	AuditLogListResponseAPIOperationGenerateSandboxFunctionToken           AuditLogListResponseAPIOperation = "generate_sandbox_function_token"
	AuditLogListResponseAPIOperationGetSandboxFunctionLogs                 AuditLogListResponseAPIOperation = "get_sandbox_function_logs"
	AuditLogListResponseAPIOperationActivateSandboxCluster                 AuditLogListResponseAPIOperation = "activate_sandbox_cluster"
	AuditLogListResponseAPIOperationCordonSandboxCluster                   AuditLogListResponseAPIOperation = "cordon_sandbox_cluster"
	AuditLogListResponseAPIOperationRetireSandboxCluster                   AuditLogListResponseAPIOperation = "retire_sandbox_cluster"
	AuditLogListResponseAPIOperationUpdateSandboxClusterVolumeUuid         AuditLogListResponseAPIOperation = "update_sandbox_cluster_volume_uuid"
	AuditLogListResponseAPIOperationUpdateSandboxRecreateRefusal           AuditLogListResponseAPIOperation = "update_sandbox_recreate_refusal"
	AuditLogListResponseAPIOperationMapSandboxWorkspaceCluster             AuditLogListResponseAPIOperation = "map_sandbox_workspace_cluster"
	AuditLogListResponseAPIOperationUnmapSandboxWorkspaceCluster           AuditLogListResponseAPIOperation = "unmap_sandbox_workspace_cluster"
	AuditLogListResponseAPIOperationRegisterSandboxCluster                 AuditLogListResponseAPIOperation = "register_sandbox_cluster"
	AuditLogListResponseAPIOperationRotateSandboxClusterSecret             AuditLogListResponseAPIOperation = "rotate_sandbox_cluster_secret"
	AuditLogListResponseAPIOperationFinishSandboxClusterRotation           AuditLogListResponseAPIOperation = "finish_sandbox_cluster_rotation"
	AuditLogListResponseAPIOperationSetSandboxClusterDefault               AuditLogListResponseAPIOperation = "set_sandbox_cluster_default"
	AuditLogListResponseAPIOperationForgetSandboxCluster                   AuditLogListResponseAPIOperation = "forget_sandbox_cluster"
	AuditLogListResponseAPIOperationCreateDataPlane                        AuditLogListResponseAPIOperation = "create_data_plane"
	AuditLogListResponseAPIOperationDeleteDataPlane                        AuditLogListResponseAPIOperation = "delete_data_plane"
	AuditLogListResponseAPIOperationUpdateDataPlane                        AuditLogListResponseAPIOperation = "update_data_plane"
	AuditLogListResponseAPIOperationCreateAnnotationQueue                  AuditLogListResponseAPIOperation = "create_annotation_queue"
	AuditLogListResponseAPIOperationPopulateAnnotationQueue                AuditLogListResponseAPIOperation = "populate_annotation_queue"
	AuditLogListResponseAPIOperationDeleteAnnotationQueue                  AuditLogListResponseAPIOperation = "delete_annotation_queue"
	AuditLogListResponseAPIOperationDeleteAnnotationQueues                 AuditLogListResponseAPIOperation = "delete_annotation_queues"
	AuditLogListResponseAPIOperationUpdateAnnotationQueue                  AuditLogListResponseAPIOperation = "update_annotation_queue"
	AuditLogListResponseAPIOperationAddRunsToAnnotationQueue               AuditLogListResponseAPIOperation = "add_runs_to_annotation_queue"
	AuditLogListResponseAPIOperationExportAnnotationQueue                  AuditLogListResponseAPIOperation = "export_annotation_queue"
	AuditLogListResponseAPIOperationUpdateAnnotationQueueRun               AuditLogListResponseAPIOperation = "update_annotation_queue_run"
	AuditLogListResponseAPIOperationDeleteAnnotationQueueRun               AuditLogListResponseAPIOperation = "delete_annotation_queue_run"
	AuditLogListResponseAPIOperationDeleteAnnotationQueueRuns              AuditLogListResponseAPIOperation = "delete_annotation_queue_runs"
	AuditLogListResponseAPIOperationCreateAnnotationQueueRunStatus         AuditLogListResponseAPIOperation = "create_annotation_queue_run_status"
	AuditLogListResponseAPIOperationCreateAnnotationQueueItemStatus        AuditLogListResponseAPIOperation = "create_annotation_queue_item_status"
	AuditLogListResponseAPIOperationLogin                                  AuditLogListResponseAPIOperation = "login"
	AuditLogListResponseAPIOperationSendSSOEmailConfirmation               AuditLogListResponseAPIOperation = "send_sso_email_confirmation"
	AuditLogListResponseAPIOperationConfirmSSOUserEmail                    AuditLogListResponseAPIOperation = "confirm_sso_user_email"
	AuditLogListResponseAPIOperationProvisionSSOUser                       AuditLogListResponseAPIOperation = "provision_sso_user"
	AuditLogListResponseAPIOperationExecuteCustomCode                      AuditLogListResponseAPIOperation = "execute_custom_code"
	AuditLogListResponseAPIOperationGenerateDataset                        AuditLogListResponseAPIOperation = "generate_dataset"
	AuditLogListResponseAPIOperationEvaluateExperiment                     AuditLogListResponseAPIOperation = "evaluate_experiment"
	AuditLogListResponseAPIOperationCreateFeedback                         AuditLogListResponseAPIOperation = "create_feedback"
	AuditLogListResponseAPIOperationCreateFeedbackFormula                  AuditLogListResponseAPIOperation = "create_feedback_formula"
	AuditLogListResponseAPIOperationUpdateFeedbackFormula                  AuditLogListResponseAPIOperation = "update_feedback_formula"
	AuditLogListResponseAPIOperationDeleteFeedbackFormula                  AuditLogListResponseAPIOperation = "delete_feedback_formula"
	AuditLogListResponseAPIOperationCreateFeedbackConfig                   AuditLogListResponseAPIOperation = "create_feedback_config"
	AuditLogListResponseAPIOperationUpdateFeedbackConfig                   AuditLogListResponseAPIOperation = "update_feedback_config"
	AuditLogListResponseAPIOperationDeleteFeedbackConfig                   AuditLogListResponseAPIOperation = "delete_feedback_config"
	AuditLogListResponseAPIOperationInvalidateMcpToolsCache                AuditLogListResponseAPIOperation = "invalidate_mcp_tools_cache"
	AuditLogListResponseAPIOperationMcpProxy                               AuditLogListResponseAPIOperation = "mcp_proxy"
	AuditLogListResponseAPIOperationCreateOnboardingState                  AuditLogListResponseAPIOperation = "create_onboarding_state"
	AuditLogListResponseAPIOperationUpdateOnboardingState                  AuditLogListResponseAPIOperation = "update_onboarding_state"
	AuditLogListResponseAPIOperationCreateOrganization                     AuditLogListResponseAPIOperation = "create_organization"
	AuditLogListResponseAPIOperationDeleteOrganization                     AuditLogListResponseAPIOperation = "delete_organization"
	AuditLogListResponseAPIOperationDeletePendingOrganizationInvite        AuditLogListResponseAPIOperation = "delete_pending_organization_invite"
	AuditLogListResponseAPIOperationClaimPendingOrganizationInvite         AuditLogListResponseAPIOperation = "claim_pending_organization_invite"
	AuditLogListResponseAPIOperationCreatePlaygroundSettings               AuditLogListResponseAPIOperation = "create_playground_settings"
	AuditLogListResponseAPIOperationUpdatePlaygroundSettings               AuditLogListResponseAPIOperation = "update_playground_settings"
	AuditLogListResponseAPIOperationDeletePlaygroundSettings               AuditLogListResponseAPIOperation = "delete_playground_settings"
	AuditLogListResponseAPIOperationCreateServiceAccount                   AuditLogListResponseAPIOperation = "create_service_account"
	AuditLogListResponseAPIOperationUpdateServiceAccount                   AuditLogListResponseAPIOperation = "update_service_account"
	AuditLogListResponseAPIOperationDeleteServiceAccount                   AuditLogListResponseAPIOperation = "delete_service_account"
	AuditLogListResponseAPIOperationCreateTenant                           AuditLogListResponseAPIOperation = "create_tenant"
	AuditLogListResponseAPIOperationCreateFilterView                       AuditLogListResponseAPIOperation = "create_filter_view"
	AuditLogListResponseAPIOperationUpdateFilterView                       AuditLogListResponseAPIOperation = "update_filter_view"
	AuditLogListResponseAPIOperationRenameFilterView                       AuditLogListResponseAPIOperation = "rename_filter_view"
	AuditLogListResponseAPIOperationDeleteFilterView                       AuditLogListResponseAPIOperation = "delete_filter_view"
	AuditLogListResponseAPIOperationCreateRedactionRule                    AuditLogListResponseAPIOperation = "create_redaction_rule"
	AuditLogListResponseAPIOperationUpdateRedactionRule                    AuditLogListResponseAPIOperation = "update_redaction_rule"
	AuditLogListResponseAPIOperationDeleteRedactionRule                    AuditLogListResponseAPIOperation = "delete_redaction_rule"
	AuditLogListResponseAPIOperationUpdateRedactionSettings                AuditLogListResponseAPIOperation = "update_redaction_settings"
	AuditLogListResponseAPIOperationCreateInsightsJob                      AuditLogListResponseAPIOperation = "create_insights_job"
	AuditLogListResponseAPIOperationCreateInsightsJobConfig                AuditLogListResponseAPIOperation = "create_insights_job_config"
	AuditLogListResponseAPIOperationUpdateInsightsJobConfig                AuditLogListResponseAPIOperation = "update_insights_job_config"
	AuditLogListResponseAPIOperationDeleteInsightsJobConfig                AuditLogListResponseAPIOperation = "delete_insights_job_config"
	AuditLogListResponseAPIOperationUpdateInsightsJob                      AuditLogListResponseAPIOperation = "update_insights_job"
	AuditLogListResponseAPIOperationDeleteInsightsJob                      AuditLogListResponseAPIOperation = "delete_insights_job"
	AuditLogListResponseAPIOperationReadCharts                             AuditLogListResponseAPIOperation = "read_charts"
	AuditLogListResponseAPIOperationReadChartPreview                       AuditLogListResponseAPIOperation = "read_chart_preview"
	AuditLogListResponseAPIOperationReadChart                              AuditLogListResponseAPIOperation = "read_chart"
	AuditLogListResponseAPIOperationReadChartSection                       AuditLogListResponseAPIOperation = "read_chart_section"
	AuditLogListResponseAPIOperationValidateExample                        AuditLogListResponseAPIOperation = "validate_example"
	AuditLogListResponseAPIOperationValidateExamples                       AuditLogListResponseAPIOperation = "validate_examples"
	AuditLogListResponseAPIOperationReadSharedDelta                        AuditLogListResponseAPIOperation = "read_shared_delta"
	AuditLogListResponseAPIOperationReadSharedDeltaStream                  AuditLogListResponseAPIOperation = "read_shared_delta_stream"
	AuditLogListResponseAPIOperationGenerateSharedDatasetQuery             AuditLogListResponseAPIOperation = "generate_shared_dataset_query"
	AuditLogListResponseAPIOperationGenerateRunsQuery                      AuditLogListResponseAPIOperation = "generate_runs_query"
	AuditLogListResponseAPIOperationReadTracingDashboard                   AuditLogListResponseAPIOperation = "read_tracing_dashboard"
	AuditLogListResponseAPIOperationGenerateInsightsJobConfig              AuditLogListResponseAPIOperation = "generate_insights_job_config"
	AuditLogListResponseAPIOperationReadDatasetDelta                       AuditLogListResponseAPIOperation = "read_dataset_delta"
	AuditLogListResponseAPIOperationDeletePendingWorkspaceInvite           AuditLogListResponseAPIOperation = "delete_pending_workspace_invite"
	AuditLogListResponseAPIOperationClaimPendingWorkspaceInvite            AuditLogListResponseAPIOperation = "claim_pending_workspace_invite"
	AuditLogListResponseAPIOperationListAnnotationQueues                   AuditLogListResponseAPIOperation = "list_annotation_queues"
	AuditLogListResponseAPIOperationGetAnnotationQueue                     AuditLogListResponseAPIOperation = "get_annotation_queue"
	AuditLogListResponseAPIOperationGetAnnotationQueueRuns                 AuditLogListResponseAPIOperation = "get_annotation_queue_runs"
	AuditLogListResponseAPIOperationGetAnnotationQueueRun                  AuditLogListResponseAPIOperation = "get_annotation_queue_run"
	AuditLogListResponseAPIOperationGetAnnotationQueuesForRun              AuditLogListResponseAPIOperation = "get_annotation_queues_for_run"
	AuditLogListResponseAPIOperationGetAnnotationQueueSize                 AuditLogListResponseAPIOperation = "get_annotation_queue_size"
	AuditLogListResponseAPIOperationGetAnnotationQueueArchivedSize         AuditLogListResponseAPIOperation = "get_annotation_queue_archived_size"
	AuditLogListResponseAPIOperationGetAnnotationQueueTotalSize            AuditLogListResponseAPIOperation = "get_annotation_queue_total_size"
	AuditLogListResponseAPIOperationResolveAnnotationQueueRun              AuditLogListResponseAPIOperation = "resolve_annotation_queue_run"
	AuditLogListResponseAPIOperationGetAuditLogs                           AuditLogListResponseAPIOperation = "get_audit_logs"
	AuditLogListResponseAPIOperationGetSSOSettings                         AuditLogListResponseAPIOperation = "get_sso_settings"
	AuditLogListResponseAPIOperationListBulkExports                        AuditLogListResponseAPIOperation = "list_bulk_exports"
	AuditLogListResponseAPIOperationListBulkExportDestinations             AuditLogListResponseAPIOperation = "list_bulk_export_destinations"
	AuditLogListResponseAPIOperationGetBulkExport                          AuditLogListResponseAPIOperation = "get_bulk_export"
	AuditLogListResponseAPIOperationGetBulkExportRuns                      AuditLogListResponseAPIOperation = "get_bulk_export_runs"
	AuditLogListResponseAPIOperationGetBulkExportRun                       AuditLogListResponseAPIOperation = "get_bulk_export_run"
	AuditLogListResponseAPIOperationGetBulkExportRunsFiltered              AuditLogListResponseAPIOperation = "get_bulk_export_runs_filtered"
	AuditLogListResponseAPIOperationListChartSections                      AuditLogListResponseAPIOperation = "list_chart_sections"
	AuditLogListResponseAPIOperationGetDatasetVersions                     AuditLogListResponseAPIOperation = "get_dataset_versions"
	AuditLogListResponseAPIOperationDiffDatasetVersions                    AuditLogListResponseAPIOperation = "diff_dataset_versions"
	AuditLogListResponseAPIOperationGetDatasetVersion                      AuditLogListResponseAPIOperation = "get_dataset_version"
	AuditLogListResponseAPIOperationReadDatasetShareState                  AuditLogListResponseAPIOperation = "read_dataset_share_state"
	AuditLogListResponseAPIOperationCountExamples                          AuditLogListResponseAPIOperation = "count_examples"
	AuditLogListResponseAPIOperationListFeedbackFormulas                   AuditLogListResponseAPIOperation = "list_feedback_formulas"
	AuditLogListResponseAPIOperationGetFeedbackFormula                     AuditLogListResponseAPIOperation = "get_feedback_formula"
	AuditLogListResponseAPIOperationListFeedbackConfigs                    AuditLogListResponseAPIOperation = "list_feedback_configs"
	AuditLogListResponseAPIOperationGetMcpTools                            AuditLogListResponseAPIOperation = "get_mcp_tools"
	AuditLogListResponseAPIOperationMcpProxyGet                            AuditLogListResponseAPIOperation = "mcp_proxy_get"
	AuditLogListResponseAPIOperationGetOnboardingState                     AuditLogListResponseAPIOperation = "get_onboarding_state"
	AuditLogListResponseAPIOperationReadModelPriceMap                      AuditLogListResponseAPIOperation = "read_model_price_map"
	AuditLogListResponseAPIOperationListOrganizations                      AuditLogListResponseAPIOperation = "list_organizations"
	AuditLogListResponseAPIOperationGetOrganizationInfo                    AuditLogListResponseAPIOperation = "get_organization_info"
	AuditLogListResponseAPIOperationGetOrganizationBillingInfo             AuditLogListResponseAPIOperation = "get_organization_billing_info"
	AuditLogListResponseAPIOperationGetOrgDashboard                        AuditLogListResponseAPIOperation = "get_org_dashboard"
	AuditLogListResponseAPIOperationGetCompanyInfo                         AuditLogListResponseAPIOperation = "get_company_info"
	AuditLogListResponseAPIOperationListOrganizationRoles                  AuditLogListResponseAPIOperation = "list_organization_roles"
	AuditLogListResponseAPIOperationListPermissions                        AuditLogListResponseAPIOperation = "list_permissions"
	AuditLogListResponseAPIOperationListPendingOrganizationInvites         AuditLogListResponseAPIOperation = "list_pending_organization_invites"
	AuditLogListResponseAPIOperationListOrgMembers                         AuditLogListResponseAPIOperation = "list_org_members"
	AuditLogListResponseAPIOperationGetOrgUsage                            AuditLogListResponseAPIOperation = "get_org_usage"
	AuditLogListResponseAPIOperationGetGranularUsageTraces                 AuditLogListResponseAPIOperation = "get_granular_usage_traces"
	AuditLogListResponseAPIOperationExportGranularUsageTracesCsv           AuditLogListResponseAPIOperation = "export_granular_usage_traces_csv"
	AuditLogListResponseAPIOperationGetGranularUsageDeployments            AuditLogListResponseAPIOperation = "get_granular_usage_deployments"
	AuditLogListResponseAPIOperationExportGranularUsageDeploymentsCsv      AuditLogListResponseAPIOperation = "export_granular_usage_deployments_csv"
	AuditLogListResponseAPIOperationExportUsageBackfillCsv                 AuditLogListResponseAPIOperation = "export_usage_backfill_csv"
	AuditLogListResponseAPIOperationGetLoginMethods                        AuditLogListResponseAPIOperation = "get_login_methods"
	AuditLogListResponseAPIOperationGetSSOSettingsCurrent                  AuditLogListResponseAPIOperation = "get_sso_settings_current"
	AuditLogListResponseAPIOperationListOrgServiceKeys                     AuditLogListResponseAPIOperation = "list_org_service_keys"
	AuditLogListResponseAPIOperationListOrgPersonalAccessTokens            AuditLogListResponseAPIOperation = "list_org_personal_access_tokens"
	AuditLogListResponseAPIOperationListAllOrgPersonalAccessTokens         AuditLogListResponseAPIOperation = "list_all_org_personal_access_tokens"
	AuditLogListResponseAPIOperationListServiceAccounts                    AuditLogListResponseAPIOperation = "list_service_accounts"
	AuditLogListResponseAPIOperationGetServiceAccount                      AuditLogListResponseAPIOperation = "get_service_account"
	AuditLogListResponseAPIOperationListFilterViews                        AuditLogListResponseAPIOperation = "list_filter_views"
	AuditLogListResponseAPIOperationGetFilterView                          AuditLogListResponseAPIOperation = "get_filter_view"
	AuditLogListResponseAPIOperationListInsightsJobs                       AuditLogListResponseAPIOperation = "list_insights_jobs"
	AuditLogListResponseAPIOperationListInsightsJobConfigs                 AuditLogListResponseAPIOperation = "list_insights_job_configs"
	AuditLogListResponseAPIOperationGetInsightsJob                         AuditLogListResponseAPIOperation = "get_insights_job"
	AuditLogListResponseAPIOperationGetInsightsJobRuns                     AuditLogListResponseAPIOperation = "get_insights_job_runs"
	AuditLogListResponseAPIOperationGetRunCluster                          AuditLogListResponseAPIOperation = "get_run_cluster"
	AuditLogListResponseAPIOperationGetUsageLimits                         AuditLogListResponseAPIOperation = "get_usage_limits"
	AuditLogListResponseAPIOperationGetOrgUsageLimits                      AuditLogListResponseAPIOperation = "get_org_usage_limits"
	AuditLogListResponseAPIOperationListWorkspaces                         AuditLogListResponseAPIOperation = "list_workspaces"
	AuditLogListResponseAPIOperationListPendingWorkspaceInvites            AuditLogListResponseAPIOperation = "list_pending_workspace_invites"
	AuditLogListResponseAPIOperationGetWorkspaceStats                      AuditLogListResponseAPIOperation = "get_workspace_stats"
	AuditLogListResponseAPIOperationListWorkspaceMembers                   AuditLogListResponseAPIOperation = "list_workspace_members"
	AuditLogListResponseAPIOperationGetSharedTokens                        AuditLogListResponseAPIOperation = "get_shared_tokens"
	AuditLogListResponseAPIOperationGetWorkspaceUsageLimitsInfo            AuditLogListResponseAPIOperation = "get_workspace_usage_limits_info"
	AuditLogListResponseAPIOperationListTagKeys                            AuditLogListResponseAPIOperation = "list_tag_keys"
	AuditLogListResponseAPIOperationGetTagKey                              AuditLogListResponseAPIOperation = "get_tag_key"
	AuditLogListResponseAPIOperationListTagValues                          AuditLogListResponseAPIOperation = "list_tag_values"
	AuditLogListResponseAPIOperationGetTagValue                            AuditLogListResponseAPIOperation = "get_tag_value"
	AuditLogListResponseAPIOperationListTags                               AuditLogListResponseAPIOperation = "list_tags"
	AuditLogListResponseAPIOperationListTagsForResource                    AuditLogListResponseAPIOperation = "list_tags_for_resource"
	AuditLogListResponseAPIOperationListTaggings                           AuditLogListResponseAPIOperation = "list_taggings"
	AuditLogListResponseAPIOperationGetSharedExamplesCount                 AuditLogListResponseAPIOperation = "get_shared_examples_count"
	AuditLogListResponseAPIOperationListDatasets                           AuditLogListResponseAPIOperation = "list_datasets"
	AuditLogListResponseAPIOperationListDatasetVersions                    AuditLogListResponseAPIOperation = "list_dataset_versions"
	AuditLogListResponseAPIOperationListExamples                           AuditLogListResponseAPIOperation = "list_examples"
	AuditLogListResponseAPIOperationGetExample                             AuditLogListResponseAPIOperation = "get_example"
	AuditLogListResponseAPIOperationGetExperimentViewOverrides             AuditLogListResponseAPIOperation = "get_experiment_view_overrides"
	AuditLogListResponseAPIOperationGetExperimentViewOverride              AuditLogListResponseAPIOperation = "get_experiment_view_override"
	AuditLogListResponseAPIOperationGetDatasetComparisonView               AuditLogListResponseAPIOperation = "get_dataset_comparison_view"
	AuditLogListResponseAPIOperationStreamDatasetComparisonView            AuditLogListResponseAPIOperation = "stream_dataset_comparison_view"
	AuditLogListResponseAPIOperationStreamFeedbackDelta                    AuditLogListResponseAPIOperation = "stream_feedback_delta"
	AuditLogListResponseAPIOperationReadComparativeExperiments             AuditLogListResponseAPIOperation = "read_comparative_experiments"
	AuditLogListResponseAPIOperationStreamGroupedExperiments               AuditLogListResponseAPIOperation = "stream_grouped_experiments"
	AuditLogListResponseAPIOperationReadTracerSession                      AuditLogListResponseAPIOperation = "read_tracer_session"
	AuditLogListResponseAPIOperationGetRunURL                              AuditLogListResponseAPIOperation = "get_run_url"
	AuditLogListResponseAPIOperationQueryRun                               AuditLogListResponseAPIOperation = "query_run"
	AuditLogListResponseAPIOperationQueryRuns                              AuditLogListResponseAPIOperation = "query_runs"
	AuditLogListResponseAPIOperationBatchQueryRuns                         AuditLogListResponseAPIOperation = "batch_query_runs"
	AuditLogListResponseAPIOperationQueryTrace                             AuditLogListResponseAPIOperation = "query_trace"
	AuditLogListResponseAPIOperationQueryTraces                            AuditLogListResponseAPIOperation = "query_traces"
	AuditLogListResponseAPIOperationQueryTraceMessages                     AuditLogListResponseAPIOperation = "query_trace_messages"
	AuditLogListResponseAPIOperationBatchQueryTraceMessages                AuditLogListResponseAPIOperation = "batch_query_trace_messages"
	AuditLogListResponseAPIOperationQueryThreadMessages                    AuditLogListResponseAPIOperation = "query_thread_messages"
	AuditLogListResponseAPIOperationQuerySingleThreadStats                 AuditLogListResponseAPIOperation = "query_single_thread_stats"
	AuditLogListResponseAPIOperationQueryThreadStats                       AuditLogListResponseAPIOperation = "query_thread_stats"
	AuditLogListResponseAPIOperationQueryThreadTraces                      AuditLogListResponseAPIOperation = "query_thread_traces"
	AuditLogListResponseAPIOperationQueryThreads                           AuditLogListResponseAPIOperation = "query_threads"
	AuditLogListResponseAPIOperationListGitHubThreadOutcomes               AuditLogListResponseAPIOperation = "list_github_thread_outcomes"
	AuditLogListResponseAPIOperationQueryGitHubThreadOutcomes              AuditLogListResponseAPIOperation = "query_github_thread_outcomes"
	AuditLogListResponseAPIOperationListPairwiseQueues                     AuditLogListResponseAPIOperation = "list_pairwise_queues"
	AuditLogListResponseAPIOperationGetPairwiseQueue                       AuditLogListResponseAPIOperation = "get_pairwise_queue"
	AuditLogListResponseAPIOperationListPairwiseEntries                    AuditLogListResponseAPIOperation = "list_pairwise_entries"
	AuditLogListResponseAPIOperationReadRun                                AuditLogListResponseAPIOperation = "read_run"
	AuditLogListResponseAPIOperationReadRuns                               AuditLogListResponseAPIOperation = "read_runs"
	AuditLogListResponseAPIOperationReadExample                            AuditLogListResponseAPIOperation = "read_example"
	AuditLogListResponseAPIOperationReadExamples                           AuditLogListResponseAPIOperation = "read_examples"
	AuditLogListResponseAPIOperationReadFeedback                           AuditLogListResponseAPIOperation = "read_feedback"
	AuditLogListResponseAPIOperationReadFeedbacks                          AuditLogListResponseAPIOperation = "read_feedbacks"
	AuditLogListResponseAPIOperationCreateLicenseShareLink                 AuditLogListResponseAPIOperation = "create_license_share_link"
	AuditLogListResponseAPIOperationCreateProvisionedSaasOrg               AuditLogListResponseAPIOperation = "create_provisioned_saas_org"
	AuditLogListResponseAPIOperationMintSelfHostedLicense                  AuditLogListResponseAPIOperation = "mint_self_hosted_license"
	AuditLogListResponseAPIOperationInviteProvisionedOrgMember             AuditLogListResponseAPIOperation = "invite_provisioned_org_member"
	AuditLogListResponseAPIOperationCreateSelfHostedCustomer               AuditLogListResponseAPIOperation = "create_self_hosted_customer"
	AuditLogListResponseAPIOperationUpdateSelfHostedCustomer               AuditLogListResponseAPIOperation = "update_self_hosted_customer"
	AuditLogListResponseAPIOperationUpdateSelfHostedLicense                AuditLogListResponseAPIOperation = "update_self_hosted_license"
	AuditLogListResponseAPIOperationGetSelfHostedCustomer                  AuditLogListResponseAPIOperation = "get_self_hosted_customer"
	AuditLogListResponseAPIOperationGetProvisionedSaasOrg                  AuditLogListResponseAPIOperation = "get_provisioned_saas_org"
	AuditLogListResponseAPIOperationUpdateProvisionedSaasOrg               AuditLogListResponseAPIOperation = "update_provisioned_saas_org"
	AuditLogListResponseAPIOperationGetEntitlements                        AuditLogListResponseAPIOperation = "get_entitlements"
	AuditLogListResponseAPIOperationUpdateEntitlements                     AuditLogListResponseAPIOperation = "update_entitlements"
	AuditLogListResponseAPIOperationDeleteEntitlements                     AuditLogListResponseAPIOperation = "delete_entitlements"
	AuditLogListResponseAPIOperationCreateOAuthClient                      AuditLogListResponseAPIOperation = "create_oauth_client"
	AuditLogListResponseAPIOperationUpdateOAuthClient                      AuditLogListResponseAPIOperation = "update_oauth_client"
	AuditLogListResponseAPIOperationDeleteOAuthClient                      AuditLogListResponseAPIOperation = "delete_oauth_client"
	AuditLogListResponseAPIOperationRotateOAuthClientSecret                AuditLogListResponseAPIOperation = "rotate_oauth_client_secret"
	AuditLogListResponseAPIOperationRevokeOAuthGrant                       AuditLogListResponseAPIOperation = "revoke_oauth_grant"
	AuditLogListResponseAPIOperationCreateCustomApp                        AuditLogListResponseAPIOperation = "create_custom_app"
	AuditLogListResponseAPIOperationListCustomApps                         AuditLogListResponseAPIOperation = "list_custom_apps"
	AuditLogListResponseAPIOperationUpdateCustomApp                        AuditLogListResponseAPIOperation = "update_custom_app"
	AuditLogListResponseAPIOperationDeleteCustomApp                        AuditLogListResponseAPIOperation = "delete_custom_app"
	AuditLogListResponseAPIOperationBulkDeleteCustomApps                   AuditLogListResponseAPIOperation = "bulk_delete_custom_apps"
	AuditLogListResponseAPIOperationUpdateCustomAppShare                   AuditLogListResponseAPIOperation = "update_custom_app_share"
	AuditLogListResponseAPIOperationUpdateCustomAppClaim                   AuditLogListResponseAPIOperation = "update_custom_app_claim"
	AuditLogListResponseAPIOperationDownloadCustomAppSource                AuditLogListResponseAPIOperation = "download_custom_app_source"
	AuditLogListResponseAPIOperationCreateCustomAppEditingCredential       AuditLogListResponseAPIOperation = "create_custom_app_editing_credential"
	AuditLogListResponseAPIOperationCreateCustomAppEditingSandbox          AuditLogListResponseAPIOperation = "create_custom_app_editing_sandbox"
	AuditLogListResponseAPIOperationDeleteCustomAppEditingSandbox          AuditLogListResponseAPIOperation = "delete_custom_app_editing_sandbox"
	AuditLogListResponseAPIOperationCreateTaskset                          AuditLogListResponseAPIOperation = "create_taskset"
	AuditLogListResponseAPIOperationUpdateTaskset                          AuditLogListResponseAPIOperation = "update_taskset"
	AuditLogListResponseAPIOperationDeleteTaskset                          AuditLogListResponseAPIOperation = "delete_taskset"
	AuditLogListResponseAPIOperationCreateTasksetVersion                   AuditLogListResponseAPIOperation = "create_taskset_version"
	AuditLogListResponseAPIOperationDownloadTasksetBundle                  AuditLogListResponseAPIOperation = "download_taskset_bundle"
	AuditLogListResponseAPIOperationCreateTasksetTask                      AuditLogListResponseAPIOperation = "create_taskset_task"
	AuditLogListResponseAPIOperationCreateTasksetTaskVersion               AuditLogListResponseAPIOperation = "create_taskset_task_version"
	AuditLogListResponseAPIOperationDeleteTasksetTask                      AuditLogListResponseAPIOperation = "delete_taskset_task"
	AuditLogListResponseAPIOperationGetTasksetTaskFileContent              AuditLogListResponseAPIOperation = "get_taskset_task_file_content"
	AuditLogListResponseAPIOperationCreateTasksetWorld                     AuditLogListResponseAPIOperation = "create_taskset_world"
	AuditLogListResponseAPIOperationCreateTasksetWorldVersion              AuditLogListResponseAPIOperation = "create_taskset_world_version"
	AuditLogListResponseAPIOperationGetTasksetWorldFileContent             AuditLogListResponseAPIOperation = "get_taskset_world_file_content"
	AuditLogListResponseAPIOperationCreateTasksetRun                       AuditLogListResponseAPIOperation = "create_taskset_run"
	AuditLogListResponseAPIOperationCancelTasksetRun                       AuditLogListResponseAPIOperation = "cancel_taskset_run"
	AuditLogListResponseAPIOperationUploadTasksetRunArtifacts              AuditLogListResponseAPIOperation = "upload_taskset_run_artifacts"
	AuditLogListResponseAPIOperationDownloadTasksetRunArtifacts            AuditLogListResponseAPIOperation = "download_taskset_run_artifacts"
	AuditLogListResponseAPIOperationCreateTasksetBuildReply                AuditLogListResponseAPIOperation = "create_taskset_build_reply"
	AuditLogListResponseAPIOperationCancelTasksetBuild                     AuditLogListResponseAPIOperation = "cancel_taskset_build"
	AuditLogListResponseAPIOperationResolveTasksetBuildFlag                AuditLogListResponseAPIOperation = "resolve_taskset_build_flag"
	AuditLogListResponseAPIOperationResolveTasksetBuildBlocker             AuditLogListResponseAPIOperation = "resolve_taskset_build_blocker"
	AuditLogListResponseAPIOperationCreateSimulation                       AuditLogListResponseAPIOperation = "create_simulation"
	AuditLogListResponseAPIOperationUpdateSimulation                       AuditLogListResponseAPIOperation = "update_simulation"
	AuditLogListResponseAPIOperationDeleteSimulation                       AuditLogListResponseAPIOperation = "delete_simulation"
	AuditLogListResponseAPIOperationGetSimulationFileContent               AuditLogListResponseAPIOperation = "get_simulation_file_content"
	AuditLogListResponseAPIOperationDownloadSimulationBundle               AuditLogListResponseAPIOperation = "download_simulation_bundle"
	AuditLogListResponseAPIOperationUploadSimulationWorld                  AuditLogListResponseAPIOperation = "upload_simulation_world"
	AuditLogListResponseAPIOperationUploadSimulationAgentServiceGraph      AuditLogListResponseAPIOperation = "upload_simulation_agent_service_graph"
	AuditLogListResponseAPIOperationUploadSimulationTask                   AuditLogListResponseAPIOperation = "upload_simulation_task"
	AuditLogListResponseAPIOperationDeleteSimulationTask                   AuditLogListResponseAPIOperation = "delete_simulation_task"
	AuditLogListResponseAPIOperationCreateSimulationVersion                AuditLogListResponseAPIOperation = "create_simulation_version"
	AuditLogListResponseAPIOperationCreateSimulationBuildReply             AuditLogListResponseAPIOperation = "create_simulation_build_reply"
	AuditLogListResponseAPIOperationCancelSimulationBuild                  AuditLogListResponseAPIOperation = "cancel_simulation_build"
	AuditLogListResponseAPIOperationResumeSimulationBuild                  AuditLogListResponseAPIOperation = "resume_simulation_build"
	AuditLogListResponseAPIOperationPublishSimulationVersion               AuditLogListResponseAPIOperation = "publish_simulation_version"
	AuditLogListResponseAPIOperationCreateSimulationRun                    AuditLogListResponseAPIOperation = "create_simulation_run"
	AuditLogListResponseAPIOperationUploadSimulationRunWorld               AuditLogListResponseAPIOperation = "upload_simulation_run_world"
	AuditLogListResponseAPIOperationUploadSimulationRunAgentServiceGraph   AuditLogListResponseAPIOperation = "upload_simulation_run_agent_service_graph"
	AuditLogListResponseAPIOperationUploadSimulationRunTask                AuditLogListResponseAPIOperation = "upload_simulation_run_task"
	AuditLogListResponseAPIOperationDeleteSimulationRunTask                AuditLogListResponseAPIOperation = "delete_simulation_run_task"
	AuditLogListResponseAPIOperationStartSimulationRun                     AuditLogListResponseAPIOperation = "start_simulation_run"
	AuditLogListResponseAPIOperationCancelSimulationRun                    AuditLogListResponseAPIOperation = "cancel_simulation_run"
	AuditLogListResponseAPIOperationDownloadSimulationRunBundle            AuditLogListResponseAPIOperation = "download_simulation_run_bundle"
	AuditLogListResponseAPIOperationUploadSimulationRunArtifacts           AuditLogListResponseAPIOperation = "upload_simulation_run_artifacts"
	AuditLogListResponseAPIOperationDownloadSimulationRunArtifacts         AuditLogListResponseAPIOperation = "download_simulation_run_artifacts"
	AuditLogListResponseAPIOperationCreateSimulationFlagOrBlocker          AuditLogListResponseAPIOperation = "create_simulation_flag_or_blocker"
	AuditLogListResponseAPIOperationResolveSimulationFlagOrBlocker         AuditLogListResponseAPIOperation = "resolve_simulation_flag_or_blocker"
	AuditLogListResponseAPIOperationCreateRedTeamTarget                    AuditLogListResponseAPIOperation = "create_red_team_target"
	AuditLogListResponseAPIOperationCreateRedTeamRun                       AuditLogListResponseAPIOperation = "create_red_team_run"
	AuditLogListResponseAPIOperationCancelRedTeamRun                       AuditLogListResponseAPIOperation = "cancel_red_team_run"
	AuditLogListResponseAPIOperationUpdateRedTeamTarget                    AuditLogListResponseAPIOperation = "update_red_team_target"
	AuditLogListResponseAPIOperationUpdateRedTeamIssue                     AuditLogListResponseAPIOperation = "update_red_team_issue"
	AuditLogListResponseAPIOperationTestRedTeamConnection                  AuditLogListResponseAPIOperation = "test_red_team_connection"
	AuditLogListResponseAPIOperationRefreshRedTeamDiscovery                AuditLogListResponseAPIOperation = "refresh_red_team_discovery"
	AuditLogListResponseAPIOperationTestOpGeneric                          AuditLogListResponseAPIOperation = "test_op_generic"
)

func (r AuditLogListResponseAPIOperation) IsKnown() bool {
	switch r {
	case AuditLogListResponseAPIOperationCreateAPIKey, AuditLogListResponseAPIOperationDeleteAPIKey, AuditLogListResponseAPIOperationCreatePersonalAccessToken, AuditLogListResponseAPIOperationDeletePersonalAccessToken, AuditLogListResponseAPIOperationRevokePersonalAccessToken, AuditLogListResponseAPIOperationReinstatePersonalAccessToken, AuditLogListResponseAPIOperationCreateServiceKey, AuditLogListResponseAPIOperationDeleteServiceKey, AuditLogListResponseAPIOperationUpdateServiceKey, AuditLogListResponseAPIOperationCreateRole, AuditLogListResponseAPIOperationUpdateRole, AuditLogListResponseAPIOperationDeleteRole, AuditLogListResponseAPIOperationUpsertRoleRestriction, AuditLogListResponseAPIOperationInviteUserToOrg, AuditLogListResponseAPIOperationInviteUsersToOrgBatch, AuditLogListResponseAPIOperationAddBasicAuthUsersToOrg, AuditLogListResponseAPIOperationUpdateBasicAuthUser, AuditLogListResponseAPIOperationDeleteOrgPendingMember, AuditLogListResponseAPIOperationUpdateOrgPendingMember, AuditLogListResponseAPIOperationDeleteOrgMember, AuditLogListResponseAPIOperationUpdateOrgMember, AuditLogListResponseAPIOperationCreateSSOSettings, AuditLogListResponseAPIOperationUpdateSSOSettings, AuditLogListResponseAPIOperationDeleteSSOSettings, AuditLogListResponseAPIOperationUpdateDefaultSSOProvisionOrganization, AuditLogListResponseAPIOperationUpdateLoginMethods, AuditLogListResponseAPIOperationCreateOidcIntegration, AuditLogListResponseAPIOperationUpdateOidcIntegration, AuditLogListResponseAPIOperationDeleteOidcIntegration, AuditLogListResponseAPIOperationCreateFederationRule, AuditLogListResponseAPIOperationUpdateFederationRule, AuditLogListResponseAPIOperationDeleteFederationRule, AuditLogListResponseAPIOperationCreateOidcSSOSettings, AuditLogListResponseAPIOperationUpdateOidcSSOSettings, AuditLogListResponseAPIOperationDeleteOidcSSOSettings, AuditLogListResponseAPIOperationDeleteOidcSSOLoginMethod, AuditLogListResponseAPIOperationUpdateSSOLoginProtocol, AuditLogListResponseAPIOperationUpdateOrganizationInfo, AuditLogListResponseAPIOperationUpdateBusinessInfo, AuditLogListResponseAPIOperationUpdatePaymentPlan, AuditLogListResponseAPIOperationUpdatePaymentMethod, AuditLogListResponseAPIOperationCreatePaymentSetupIntent, AuditLogListResponseAPIOperationCreatePaymentCheckoutSession, AuditLogListResponseAPIOperationConfirmPaymentCheckoutSession, AuditLogListResponseAPIOperationCreatePaymentAccountLink, AuditLogListResponseAPIOperationCreateWorkspace, AuditLogListResponseAPIOperationUpdateWorkspace, AuditLogListResponseAPIOperationDeleteWorkspace, AuditLogListResponseAPIOperationAddMemberToWorkspace, AuditLogListResponseAPIOperationAddMembersToWorkspaceBatch, AuditLogListResponseAPIOperationDeleteWorkspaceMember, AuditLogListResponseAPIOperationUpdateWorkspaceMember, AuditLogListResponseAPIOperationDeleteWorkspacePendingMember, AuditLogListResponseAPIOperationUpdateWorkspacePendingMember, AuditLogListResponseAPIOperationReadWorkspaceEncryptedSecrets, AuditLogListResponseAPIOperationReadWorkspaceSecrets, AuditLogListResponseAPIOperationUpdateWorkspaceSecrets, AuditLogListResponseAPIOperationDeleteWorkspaceSecret, AuditLogListResponseAPIOperationUpsertWorkspaceSecret, AuditLogListResponseAPIOperationReadOrgEncryptedSecrets, AuditLogListResponseAPIOperationUpdateOrgSecrets, AuditLogListResponseAPIOperationUnshareEntities, AuditLogListResponseAPIOperationUpsertSlackAppConfiguration, AuditLogListResponseAPIOperationDeleteSlackAppConfiguration, AuditLogListResponseAPIOperationUpsertGitHubAppConfiguration, AuditLogListResponseAPIOperationUpdateGitHubAppConfiguration, AuditLogListResponseAPIOperationDeleteGitHubAppConfiguration, AuditLogListResponseAPIOperationUpsertBuiltinOAuthApp, AuditLogListResponseAPIOperationDeleteBuiltinOAuthApp, AuditLogListResponseAPIOperationUpsertGitlabConnection, AuditLogListResponseAPIOperationDeleteGitlabConnection, AuditLogListResponseAPIOperationSetTenantHandle, AuditLogListResponseAPIOperationCreateTagKey, AuditLogListResponseAPIOperationUpdateTagKey, AuditLogListResponseAPIOperationDeleteTagKey, AuditLogListResponseAPIOperationCreateTagValue, AuditLogListResponseAPIOperationUpdateTagValue, AuditLogListResponseAPIOperationDeleteTagValue, AuditLogListResponseAPIOperationCreateTagging, AuditLogListResponseAPIOperationDeleteTagging, AuditLogListResponseAPIOperationCreateAgent, AuditLogListResponseAPIOperationCreateAgentEnvironment, AuditLogListResponseAPIOperationUpdateAgent, AuditLogListResponseAPIOperationDeleteAgent, AuditLogListResponseAPIOperationCreateAgentRuntimeBinding, AuditLogListResponseAPIOperationUpdateAgentRuntime, AuditLogListResponseAPIOperationCreateAgentEnvironmentAPIKey, AuditLogListResponseAPIOperationDeleteAgentEnvironmentAPIKey, AuditLogListResponseAPIOperationCreateAgentFederatedLogin, AuditLogListResponseAPIOperationDeleteAgentFederatedLogin, AuditLogListResponseAPIOperationDisableAgentEnvironment, AuditLogListResponseAPIOperationEnableAgentEnvironment, AuditLogListResponseAPIOperationCreateTracerSession, AuditLogListResponseAPIOperationUpdateTracerSession, AuditLogListResponseAPIOperationDeleteTracerSession, AuditLogListResponseAPIOperationDeleteTracerSessions, AuditLogListResponseAPIOperationListRules, AuditLogListResponseAPIOperationDeleteRuns, AuditLogListResponseAPIOperationShareRun, AuditLogListResponseAPIOperationUnshareRun, AuditLogListResponseAPIOperationShareThread, AuditLogListResponseAPIOperationUnshareThread, AuditLogListResponseAPIOperationCreateDataset, AuditLogListResponseAPIOperationCreateCsvDataset, AuditLogListResponseAPIOperationCreateExperimentViaUpload, AuditLogListResponseAPIOperationCreatePlaygroundExperiment, AuditLogListResponseAPIOperationCreateComparativeExperiment, AuditLogListResponseAPIOperationDeleteComparativeExperiment, AuditLogListResponseAPIOperationDeleteDataset, AuditLogListResponseAPIOperationDeleteDatasets, AuditLogListResponseAPIOperationUpdateDataset, AuditLogListResponseAPIOperationUpdateDatasetVersion, AuditLogListResponseAPIOperationUpdateDatasetSplits, AuditLogListResponseAPIOperationShareDataset, AuditLogListResponseAPIOperationUnshareDataset, AuditLogListResponseAPIOperationCloneDataset, AuditLogListResponseAPIOperationDownloadDataset, AuditLogListResponseAPIOperationCreateExample, AuditLogListResponseAPIOperationCreateExamples, AuditLogListResponseAPIOperationUpdateExample, AuditLogListResponseAPIOperationUpdateExamples, AuditLogListResponseAPIOperationUpdateExamplesMetadata, AuditLogListResponseAPIOperationSyncExamples, AuditLogListResponseAPIOperationDeleteExample, AuditLogListResponseAPIOperationDeleteExamples, AuditLogListResponseAPIOperationCreateBulkExport, AuditLogListResponseAPIOperationCancelBulkExport, AuditLogListResponseAPIOperationReadBulkExportDestination, AuditLogListResponseAPIOperationCreateBulkExportDestination, AuditLogListResponseAPIOperationUpdateBulkExportDestination, AuditLogListResponseAPIOperationDeleteBulkExportDestination, AuditLogListResponseAPIOperationUpdateTtlSettings, AuditLogListResponseAPIOperationUpdateWorkspacePatAccessPolicy, AuditLogListResponseAPIOperationUpdateUsageLimit, AuditLogListResponseAPIOperationDeleteUsageLimit, AuditLogListResponseAPIOperationCreateModelPriceMap, AuditLogListResponseAPIOperationUpdateModelPriceMap, AuditLogListResponseAPIOperationDeleteModelPriceMap, AuditLogListResponseAPIOperationCreateChart, AuditLogListResponseAPIOperationUpdateChart, AuditLogListResponseAPIOperationDeleteChart, AuditLogListResponseAPIOperationCreateChartSection, AuditLogListResponseAPIOperationUpdateChartSection, AuditLogListResponseAPIOperationDeleteChartSection, AuditLogListResponseAPIOperationCloneChartSection, AuditLogListResponseAPIOperationCreateOrgChart, AuditLogListResponseAPIOperationUpdateOrgChart, AuditLogListResponseAPIOperationDeleteOrgChart, AuditLogListResponseAPIOperationCreateOrgChartSection, AuditLogListResponseAPIOperationUpdateOrgChartSection, AuditLogListResponseAPIOperationDeleteOrgChartSection, AuditLogListResponseAPIOperationCreatePromptWebhook, AuditLogListResponseAPIOperationUpdatePromptWebhook, AuditLogListResponseAPIOperationDeletePromptWebhook, AuditLogListResponseAPIOperationTestPromptWebhook, AuditLogListResponseAPIOperationCreateDeployment, AuditLogListResponseAPIOperationUpdateDeployment, AuditLogListResponseAPIOperationDeleteDeployment, AuditLogListResponseAPIOperationCancelDeploymentRuns, AuditLogListResponseAPIOperationRunDeploymentOnBehalfOf, AuditLogListResponseAPIOperationActOnDeploymentOnBehalfOf, AuditLogListResponseAPIOperationUpdateDeploymentRunOnBehalfOf, AuditLogListResponseAPIOperationCreateAccessPolicy, AuditLogListResponseAPIOperationDeleteAccessPolicy, AuditLogListResponseAPIOperationListAccessPolicies, AuditLogListResponseAPIOperationReadAccessPolicy, AuditLogListResponseAPIOperationUpdateAccessPolicy, AuditLogListResponseAPIOperationAttachAccessPolicies, AuditLogListResponseAPIOperationDetachAccessPolicies, AuditLogListResponseAPIOperationReadRoleAccessPolicies, AuditLogListResponseAPIOperationReadTeamAccessPolicies, AuditLogListResponseAPIOperationCreateTeam, AuditLogListResponseAPIOperationUpdateTeam, AuditLogListResponseAPIOperationDeleteTeam, AuditLogListResponseAPIOperationAddTeamMembers, AuditLogListResponseAPIOperationAttachTeamAccessPolicy, AuditLogListResponseAPIOperationDetachTeamAccessPolicy, AuditLogListResponseAPIOperationRemoveTeamMember, AuditLogListResponseAPIOperationCreateTeamWorkspaceGrant, AuditLogListResponseAPIOperationUpdateTeamWorkspaceGrant, AuditLogListResponseAPIOperationDeleteTeamWorkspaceGrant, AuditLogListResponseAPIOperationReadUserGroupAccessPolicies, AuditLogListResponseAPIOperationCreateUserGroup, AuditLogListResponseAPIOperationUpdateUserGroup, AuditLogListResponseAPIOperationDeleteUserGroup, AuditLogListResponseAPIOperationAddUserGroupMembers, AuditLogListResponseAPIOperationAttachUserGroupAccessPolicy, AuditLogListResponseAPIOperationDetachUserGroupAccessPolicy, AuditLogListResponseAPIOperationRemoveUserGroupMember, AuditLogListResponseAPIOperationCreateUserGroupWorkspaceGrant, AuditLogListResponseAPIOperationUpdateUserGroupWorkspaceGrant, AuditLogListResponseAPIOperationDeleteUserGroupWorkspaceGrant, AuditLogListResponseAPIOperationCreateScimToken, AuditLogListResponseAPIOperationUpdateScimToken, AuditLogListResponseAPIOperationDeleteScimToken, AuditLogListResponseAPIOperationCreateScimUser, AuditLogListResponseAPIOperationUpdateScimUser, AuditLogListResponseAPIOperationDeleteScimUser, AuditLogListResponseAPIOperationCreateScimGroup, AuditLogListResponseAPIOperationUpdateScimGroup, AuditLogListResponseAPIOperationDeleteScimGroup, AuditLogListResponseAPIOperationCreatePromptCanvasQuickAction, AuditLogListResponseAPIOperationUpdatePromptCanvasQuickAction, AuditLogListResponseAPIOperationDeletePromptCanvasQuickAction, AuditLogListResponseAPIOperationCreateFleetUsageLimit, AuditLogListResponseAPIOperationUpdateFleetUsageLimit, AuditLogListResponseAPIOperationDeleteFleetUsageLimit, AuditLogListResponseAPIOperationUpdateCredential, AuditLogListResponseAPIOperationDeleteCredential, AuditLogListResponseAPIOperationCreateExperimentViewOverride, AuditLogListResponseAPIOperationUpdateExperimentViewOverride, AuditLogListResponseAPIOperationDeleteExperimentViewOverride, AuditLogListResponseAPIOperationCreateAlertRule, AuditLogListResponseAPIOperationUpdateAlertRule, AuditLogListResponseAPIOperationDeleteAlertRule, AuditLogListResponseAPIOperationTestAlertRule, AuditLogListResponseAPIOperationCreateForgeConfiguration, AuditLogListResponseAPIOperationUpdateForgeConfiguration, AuditLogListResponseAPIOperationDeleteForgeConfiguration, AuditLogListResponseAPIOperationTriggerForgeConfiguration, AuditLogListResponseAPIOperationAddAnnotationQueueReviewer, AuditLogListResponseAPIOperationRemoveAnnotationQueueReviewer, AuditLogListResponseAPIOperationGetAnnotationQueueReviewers, AuditLogListResponseAPIOperationCreateCustomView, AuditLogListResponseAPIOperationUpdateCustomView, AuditLogListResponseAPIOperationDeleteCustomView, AuditLogListResponseAPIOperationAddItemsToAnnotationQueue, AuditLogListResponseAPIOperationDeleteAnnotationQueueItem, AuditLogListResponseAPIOperationUpdateAnnotationQueueItem, AuditLogListResponseAPIOperationSetAnnotationQueueItemFinal, AuditLogListResponseAPIOperationClearAnnotationQueueItemFinal, AuditLogListResponseAPIOperationUpdateAnnotationQueueItemReview, AuditLogListResponseAPIOperationGetAnnotationQueueItemReviews, AuditLogListResponseAPIOperationGetAnnotationQueueItems, AuditLogListResponseAPIOperationSubmitNpsResponse, AuditLogListResponseAPIOperationSubmitProductFeedback, AuditLogListResponseAPIOperationUpdateTraceFlightScore, AuditLogListResponseAPIOperationCreateResourceGrant, AuditLogListResponseAPIOperationUpdateResourceGrant, AuditLogListResponseAPIOperationDeleteResourceGrant, AuditLogListResponseAPIOperationPromoteOrgResource, AuditLogListResponseAPIOperationListOrgResources, AuditLogListResponseAPIOperationRemoveOrgResource, AuditLogListResponseAPIOperationCreateApprovalRule, AuditLogListResponseAPIOperationUpdateApprovalRule, AuditLogListResponseAPIOperationDeleteApprovalRule, AuditLogListResponseAPIOperationDecideApprovalRequest, AuditLogListResponseAPIOperationCreateSnowflakeInstallation, AuditLogListResponseAPIOperationDisableSnowflakeInstallation, AuditLogListResponseAPIOperationCreateMcpServer, AuditLogListResponseAPIOperationUpdateMcpServer, AuditLogListResponseAPIOperationDeleteMcpServer, AuditLogListResponseAPIOperationRegisterMcpServerOAuth, AuditLogListResponseAPIOperationCreateMcpCredentialSession, AuditLogListResponseAPIOperationInvokeMcpServer, AuditLogListResponseAPIOperationInvokeMcpGateway, AuditLogListResponseAPIOperationCreateMcpGateway, AuditLogListResponseAPIOperationUpdateMcpGateway, AuditLogListResponseAPIOperationDeleteMcpGateway, AuditLogListResponseAPIOperationRefreshMcpGatewayTools, AuditLogListResponseAPIOperationUpdateMcpOidcConnection, AuditLogListResponseAPIOperationDeleteMcpOidcConnection, AuditLogListResponseAPIOperationCreateMcpProfile, AuditLogListResponseAPIOperationUpdateMcpProfile, AuditLogListResponseAPIOperationDeleteMcpProfile, AuditLogListResponseAPIOperationCreateAgentPolicy, AuditLogListResponseAPIOperationUpdateAgentPolicy, AuditLogListResponseAPIOperationDeleteAgentPolicy, AuditLogListResponseAPIOperationCreateCredential, AuditLogListResponseAPIOperationReadCredentialSecret, AuditLogListResponseAPIOperationReadCredentialOauth2, AuditLogListResponseAPIOperationCreateOAuthProvider, AuditLogListResponseAPIOperationUpdateOAuthProvider, AuditLogListResponseAPIOperationDeleteOAuthProvider, AuditLogListResponseAPIOperationStartOAuthConnection, AuditLogListResponseAPIOperationConfirmOAuthConnection, AuditLogListResponseAPIOperationCompleteOAuthConnection, AuditLogListResponseAPIOperationStartAgentAuthSecretInput, AuditLogListResponseAPIOperationCreateAgentAuthConnection, AuditLogListResponseAPIOperationUpdateAgentAuthConnection, AuditLogListResponseAPIOperationDeleteAgentAuthConnection, AuditLogListResponseAPIOperationUpdateAgentAuthApp, AuditLogListResponseAPIOperationDeleteAgentAuthApp, AuditLogListResponseAPIOperationCreateAgentAuthAppInstallation, AuditLogListResponseAPIOperationDeleteAgentAuthAppInstallation, AuditLogListResponseAPIOperationCreateAgentAuthOidcIntegration, AuditLogListResponseAPIOperationUpdateAgentAuthOidcIntegration, AuditLogListResponseAPIOperationDeleteAgentAuthOidcIntegration, AuditLogListResponseAPIOperationCreateAgentAuthOutboundIdentity, AuditLogListResponseAPIOperationUpdateAgentAuthOutboundIdentity, AuditLogListResponseAPIOperationDeleteAgentAuthOutboundIdentity, AuditLogListResponseAPIOperationIssueAgentAuthOutboundIdentityToken, AuditLogListResponseAPIOperationExchangeAgentAuthOutboundIdentityToken, AuditLogListResponseAPIOperationUpdateAgentAuthSettings, AuditLogListResponseAPIOperationResolveAgentAuthAgent, AuditLogListResponseAPIOperationLinkAgentAuthPrincipalIdentity, AuditLogListResponseAPIOperationUnlinkAgentAuthPrincipalIdentity, AuditLogListResponseAPIOperationCreateAgentAuthApp, AuditLogListResponseAPIOperationCreateDeploymentsGitHubRepository, AuditLogListResponseAPIOperationMintAgentAccessToken, AuditLogListResponseAPIOperationExchangeWorkloadToken, AuditLogListResponseAPIOperationAccessResourceWithOversight, AuditLogListResponseAPIOperationCreateChannelSubscription, AuditLogListResponseAPIOperationDeleteChannelSubscription, AuditLogListResponseAPIOperationCreateTool, AuditLogListResponseAPIOperationUpdateTool, AuditLogListResponseAPIOperationDeleteTool, AuditLogListResponseAPIOperationCreateConnection, AuditLogListResponseAPIOperationUpdateConnection, AuditLogListResponseAPIOperationDeleteConnection, AuditLogListResponseAPIOperationCreateMcpVendorSettings, AuditLogListResponseAPIOperationUpdateMcpVendorSettings, AuditLogListResponseAPIOperationDeleteMcpVendorSettings, AuditLogListResponseAPIOperationCreateEvaluator, AuditLogListResponseAPIOperationUpdateEvaluator, AuditLogListResponseAPIOperationDeleteEvaluator, AuditLogListResponseAPIOperationBulkDeleteEvaluators, AuditLogListResponseAPIOperationTestEvaluator, AuditLogListResponseAPIOperationUpsertFeatureDefaultModel, AuditLogListResponseAPIOperationDeleteFeatureDefaultModel, AuditLogListResponseAPIOperationUpsertFeatureDisabledModel, AuditLogListResponseAPIOperationDeleteFeatureDisabledModel, AuditLogListResponseAPIOperationCreateFleetWebhook, AuditLogListResponseAPIOperationUpdateFleetWebhook, AuditLogListResponseAPIOperationDeleteFleetWebhook, AuditLogListResponseAPIOperationTestFleetWebhook, AuditLogListResponseAPIOperationCreateWebhookDestination, AuditLogListResponseAPIOperationUpdateWebhookDestination, AuditLogListResponseAPIOperationDeleteWebhookDestination, AuditLogListResponseAPIOperationTestWebhookDestination, AuditLogListResponseAPIOperationCreateCommit, AuditLogListResponseAPIOperationCreateHubEnvironment, AuditLogListResponseAPIOperationUpdateHubEnvironment, AuditLogListResponseAPIOperationDeleteHubEnvironment, AuditLogListResponseAPIOperationCreateDirectoryCommit, AuditLogListResponseAPIOperationDeleteDirectory, AuditLogListResponseAPIOperationCreateGatewayPolicy, AuditLogListResponseAPIOperationUpdateGatewayPolicy, AuditLogListResponseAPIOperationDeleteGatewayPolicy, AuditLogListResponseAPIOperationConnectGatewayVendorAdminKey, AuditLogListResponseAPIOperationDisconnectGatewayVendorAdminKey, AuditLogListResponseAPIOperationInvokeGateway, AuditLogListResponseAPIOperationPurchasePrepaidGatewayProviderCredits, AuditLogListResponseAPIOperationCreateSandboxProxyProfile, AuditLogListResponseAPIOperationUpdateSandboxProxyProfile, AuditLogListResponseAPIOperationDeleteSandboxProxyProfile, AuditLogListResponseAPIOperationCreateSandboxPolicy, AuditLogListResponseAPIOperationUpdateSandboxPolicy, AuditLogListResponseAPIOperationDeleteSandboxPolicy, AuditLogListResponseAPIOperationCreateComputerEnvironment, AuditLogListResponseAPIOperationUpdateComputerEnvironment, AuditLogListResponseAPIOperationArchiveComputerEnvironment, AuditLogListResponseAPIOperationUpdateFleetFeedback, AuditLogListResponseAPIOperationDeleteFleetFeedback, AuditLogListResponseAPIOperationTriggerFleetManagedToolsMigration, AuditLogListResponseAPIOperationListSandboxClaims, AuditLogListResponseAPIOperationGetSandboxClaim, AuditLogListResponseAPIOperationGetSandboxClaimStatus, AuditLogListResponseAPIOperationCreateSandboxClaim, AuditLogListResponseAPIOperationUpdateSandboxClaim, AuditLogListResponseAPIOperationDeleteSandboxClaim, AuditLogListResponseAPIOperationBatchDeleteSandboxClaims, AuditLogListResponseAPIOperationStartSandboxClaim, AuditLogListResponseAPIOperationStopSandboxClaim, AuditLogListResponseAPIOperationGenerateSandboxServiceURL, AuditLogListResponseAPIOperationGenerateSandboxDownloadURL, AuditLogListResponseAPIOperationCaptureSandboxSnapshot, AuditLogListResponseAPIOperationListSandboxSnapshots, AuditLogListResponseAPIOperationGetSandboxSnapshot, AuditLogListResponseAPIOperationCreateSandboxSnapshot, AuditLogListResponseAPIOperationTagSandboxSnapshot, AuditLogListResponseAPIOperationDeleteSandboxSnapshot, AuditLogListResponseAPIOperationListSandboxVolumes, AuditLogListResponseAPIOperationGetSandboxVolume, AuditLogListResponseAPIOperationCreateSandboxVolume, AuditLogListResponseAPIOperationCloneSandboxVolume, AuditLogListResponseAPIOperationUpdateSandboxVolume, AuditLogListResponseAPIOperationDeleteSandboxVolume, AuditLogListResponseAPIOperationListSandboxRegistries, AuditLogListResponseAPIOperationGetSandboxRegistry, AuditLogListResponseAPIOperationCreateSandboxRegistry, AuditLogListResponseAPIOperationUpdateSandboxRegistry, AuditLogListResponseAPIOperationDeleteSandboxRegistry, AuditLogListResponseAPIOperationListSandboxFunctions, AuditLogListResponseAPIOperationGetSandboxFunction, AuditLogListResponseAPIOperationCreateSandboxFunction, AuditLogListResponseAPIOperationUpdateSandboxFunction, AuditLogListResponseAPIOperationDeploySandboxFunction, AuditLogListResponseAPIOperationDeleteSandboxFunction, AuditLogListResponseAPIOperationGenerateSandboxFunctionToken, AuditLogListResponseAPIOperationGetSandboxFunctionLogs, AuditLogListResponseAPIOperationActivateSandboxCluster, AuditLogListResponseAPIOperationCordonSandboxCluster, AuditLogListResponseAPIOperationRetireSandboxCluster, AuditLogListResponseAPIOperationUpdateSandboxClusterVolumeUuid, AuditLogListResponseAPIOperationUpdateSandboxRecreateRefusal, AuditLogListResponseAPIOperationMapSandboxWorkspaceCluster, AuditLogListResponseAPIOperationUnmapSandboxWorkspaceCluster, AuditLogListResponseAPIOperationRegisterSandboxCluster, AuditLogListResponseAPIOperationRotateSandboxClusterSecret, AuditLogListResponseAPIOperationFinishSandboxClusterRotation, AuditLogListResponseAPIOperationSetSandboxClusterDefault, AuditLogListResponseAPIOperationForgetSandboxCluster, AuditLogListResponseAPIOperationCreateDataPlane, AuditLogListResponseAPIOperationDeleteDataPlane, AuditLogListResponseAPIOperationUpdateDataPlane, AuditLogListResponseAPIOperationCreateAnnotationQueue, AuditLogListResponseAPIOperationPopulateAnnotationQueue, AuditLogListResponseAPIOperationDeleteAnnotationQueue, AuditLogListResponseAPIOperationDeleteAnnotationQueues, AuditLogListResponseAPIOperationUpdateAnnotationQueue, AuditLogListResponseAPIOperationAddRunsToAnnotationQueue, AuditLogListResponseAPIOperationExportAnnotationQueue, AuditLogListResponseAPIOperationUpdateAnnotationQueueRun, AuditLogListResponseAPIOperationDeleteAnnotationQueueRun, AuditLogListResponseAPIOperationDeleteAnnotationQueueRuns, AuditLogListResponseAPIOperationCreateAnnotationQueueRunStatus, AuditLogListResponseAPIOperationCreateAnnotationQueueItemStatus, AuditLogListResponseAPIOperationLogin, AuditLogListResponseAPIOperationSendSSOEmailConfirmation, AuditLogListResponseAPIOperationConfirmSSOUserEmail, AuditLogListResponseAPIOperationProvisionSSOUser, AuditLogListResponseAPIOperationExecuteCustomCode, AuditLogListResponseAPIOperationGenerateDataset, AuditLogListResponseAPIOperationEvaluateExperiment, AuditLogListResponseAPIOperationCreateFeedback, AuditLogListResponseAPIOperationCreateFeedbackFormula, AuditLogListResponseAPIOperationUpdateFeedbackFormula, AuditLogListResponseAPIOperationDeleteFeedbackFormula, AuditLogListResponseAPIOperationCreateFeedbackConfig, AuditLogListResponseAPIOperationUpdateFeedbackConfig, AuditLogListResponseAPIOperationDeleteFeedbackConfig, AuditLogListResponseAPIOperationInvalidateMcpToolsCache, AuditLogListResponseAPIOperationMcpProxy, AuditLogListResponseAPIOperationCreateOnboardingState, AuditLogListResponseAPIOperationUpdateOnboardingState, AuditLogListResponseAPIOperationCreateOrganization, AuditLogListResponseAPIOperationDeleteOrganization, AuditLogListResponseAPIOperationDeletePendingOrganizationInvite, AuditLogListResponseAPIOperationClaimPendingOrganizationInvite, AuditLogListResponseAPIOperationCreatePlaygroundSettings, AuditLogListResponseAPIOperationUpdatePlaygroundSettings, AuditLogListResponseAPIOperationDeletePlaygroundSettings, AuditLogListResponseAPIOperationCreateServiceAccount, AuditLogListResponseAPIOperationUpdateServiceAccount, AuditLogListResponseAPIOperationDeleteServiceAccount, AuditLogListResponseAPIOperationCreateTenant, AuditLogListResponseAPIOperationCreateFilterView, AuditLogListResponseAPIOperationUpdateFilterView, AuditLogListResponseAPIOperationRenameFilterView, AuditLogListResponseAPIOperationDeleteFilterView, AuditLogListResponseAPIOperationCreateRedactionRule, AuditLogListResponseAPIOperationUpdateRedactionRule, AuditLogListResponseAPIOperationDeleteRedactionRule, AuditLogListResponseAPIOperationUpdateRedactionSettings, AuditLogListResponseAPIOperationCreateInsightsJob, AuditLogListResponseAPIOperationCreateInsightsJobConfig, AuditLogListResponseAPIOperationUpdateInsightsJobConfig, AuditLogListResponseAPIOperationDeleteInsightsJobConfig, AuditLogListResponseAPIOperationUpdateInsightsJob, AuditLogListResponseAPIOperationDeleteInsightsJob, AuditLogListResponseAPIOperationReadCharts, AuditLogListResponseAPIOperationReadChartPreview, AuditLogListResponseAPIOperationReadChart, AuditLogListResponseAPIOperationReadChartSection, AuditLogListResponseAPIOperationValidateExample, AuditLogListResponseAPIOperationValidateExamples, AuditLogListResponseAPIOperationReadSharedDelta, AuditLogListResponseAPIOperationReadSharedDeltaStream, AuditLogListResponseAPIOperationGenerateSharedDatasetQuery, AuditLogListResponseAPIOperationGenerateRunsQuery, AuditLogListResponseAPIOperationReadTracingDashboard, AuditLogListResponseAPIOperationGenerateInsightsJobConfig, AuditLogListResponseAPIOperationReadDatasetDelta, AuditLogListResponseAPIOperationDeletePendingWorkspaceInvite, AuditLogListResponseAPIOperationClaimPendingWorkspaceInvite, AuditLogListResponseAPIOperationListAnnotationQueues, AuditLogListResponseAPIOperationGetAnnotationQueue, AuditLogListResponseAPIOperationGetAnnotationQueueRuns, AuditLogListResponseAPIOperationGetAnnotationQueueRun, AuditLogListResponseAPIOperationGetAnnotationQueuesForRun, AuditLogListResponseAPIOperationGetAnnotationQueueSize, AuditLogListResponseAPIOperationGetAnnotationQueueArchivedSize, AuditLogListResponseAPIOperationGetAnnotationQueueTotalSize, AuditLogListResponseAPIOperationResolveAnnotationQueueRun, AuditLogListResponseAPIOperationGetAuditLogs, AuditLogListResponseAPIOperationGetSSOSettings, AuditLogListResponseAPIOperationListBulkExports, AuditLogListResponseAPIOperationListBulkExportDestinations, AuditLogListResponseAPIOperationGetBulkExport, AuditLogListResponseAPIOperationGetBulkExportRuns, AuditLogListResponseAPIOperationGetBulkExportRun, AuditLogListResponseAPIOperationGetBulkExportRunsFiltered, AuditLogListResponseAPIOperationListChartSections, AuditLogListResponseAPIOperationGetDatasetVersions, AuditLogListResponseAPIOperationDiffDatasetVersions, AuditLogListResponseAPIOperationGetDatasetVersion, AuditLogListResponseAPIOperationReadDatasetShareState, AuditLogListResponseAPIOperationCountExamples, AuditLogListResponseAPIOperationListFeedbackFormulas, AuditLogListResponseAPIOperationGetFeedbackFormula, AuditLogListResponseAPIOperationListFeedbackConfigs, AuditLogListResponseAPIOperationGetMcpTools, AuditLogListResponseAPIOperationMcpProxyGet, AuditLogListResponseAPIOperationGetOnboardingState, AuditLogListResponseAPIOperationReadModelPriceMap, AuditLogListResponseAPIOperationListOrganizations, AuditLogListResponseAPIOperationGetOrganizationInfo, AuditLogListResponseAPIOperationGetOrganizationBillingInfo, AuditLogListResponseAPIOperationGetOrgDashboard, AuditLogListResponseAPIOperationGetCompanyInfo, AuditLogListResponseAPIOperationListOrganizationRoles, AuditLogListResponseAPIOperationListPermissions, AuditLogListResponseAPIOperationListPendingOrganizationInvites, AuditLogListResponseAPIOperationListOrgMembers, AuditLogListResponseAPIOperationGetOrgUsage, AuditLogListResponseAPIOperationGetGranularUsageTraces, AuditLogListResponseAPIOperationExportGranularUsageTracesCsv, AuditLogListResponseAPIOperationGetGranularUsageDeployments, AuditLogListResponseAPIOperationExportGranularUsageDeploymentsCsv, AuditLogListResponseAPIOperationExportUsageBackfillCsv, AuditLogListResponseAPIOperationGetLoginMethods, AuditLogListResponseAPIOperationGetSSOSettingsCurrent, AuditLogListResponseAPIOperationListOrgServiceKeys, AuditLogListResponseAPIOperationListOrgPersonalAccessTokens, AuditLogListResponseAPIOperationListAllOrgPersonalAccessTokens, AuditLogListResponseAPIOperationListServiceAccounts, AuditLogListResponseAPIOperationGetServiceAccount, AuditLogListResponseAPIOperationListFilterViews, AuditLogListResponseAPIOperationGetFilterView, AuditLogListResponseAPIOperationListInsightsJobs, AuditLogListResponseAPIOperationListInsightsJobConfigs, AuditLogListResponseAPIOperationGetInsightsJob, AuditLogListResponseAPIOperationGetInsightsJobRuns, AuditLogListResponseAPIOperationGetRunCluster, AuditLogListResponseAPIOperationGetUsageLimits, AuditLogListResponseAPIOperationGetOrgUsageLimits, AuditLogListResponseAPIOperationListWorkspaces, AuditLogListResponseAPIOperationListPendingWorkspaceInvites, AuditLogListResponseAPIOperationGetWorkspaceStats, AuditLogListResponseAPIOperationListWorkspaceMembers, AuditLogListResponseAPIOperationGetSharedTokens, AuditLogListResponseAPIOperationGetWorkspaceUsageLimitsInfo, AuditLogListResponseAPIOperationListTagKeys, AuditLogListResponseAPIOperationGetTagKey, AuditLogListResponseAPIOperationListTagValues, AuditLogListResponseAPIOperationGetTagValue, AuditLogListResponseAPIOperationListTags, AuditLogListResponseAPIOperationListTagsForResource, AuditLogListResponseAPIOperationListTaggings, AuditLogListResponseAPIOperationGetSharedExamplesCount, AuditLogListResponseAPIOperationListDatasets, AuditLogListResponseAPIOperationListDatasetVersions, AuditLogListResponseAPIOperationListExamples, AuditLogListResponseAPIOperationGetExample, AuditLogListResponseAPIOperationGetExperimentViewOverrides, AuditLogListResponseAPIOperationGetExperimentViewOverride, AuditLogListResponseAPIOperationGetDatasetComparisonView, AuditLogListResponseAPIOperationStreamDatasetComparisonView, AuditLogListResponseAPIOperationStreamFeedbackDelta, AuditLogListResponseAPIOperationReadComparativeExperiments, AuditLogListResponseAPIOperationStreamGroupedExperiments, AuditLogListResponseAPIOperationReadTracerSession, AuditLogListResponseAPIOperationGetRunURL, AuditLogListResponseAPIOperationQueryRun, AuditLogListResponseAPIOperationQueryRuns, AuditLogListResponseAPIOperationBatchQueryRuns, AuditLogListResponseAPIOperationQueryTrace, AuditLogListResponseAPIOperationQueryTraces, AuditLogListResponseAPIOperationQueryTraceMessages, AuditLogListResponseAPIOperationBatchQueryTraceMessages, AuditLogListResponseAPIOperationQueryThreadMessages, AuditLogListResponseAPIOperationQuerySingleThreadStats, AuditLogListResponseAPIOperationQueryThreadStats, AuditLogListResponseAPIOperationQueryThreadTraces, AuditLogListResponseAPIOperationQueryThreads, AuditLogListResponseAPIOperationListGitHubThreadOutcomes, AuditLogListResponseAPIOperationQueryGitHubThreadOutcomes, AuditLogListResponseAPIOperationListPairwiseQueues, AuditLogListResponseAPIOperationGetPairwiseQueue, AuditLogListResponseAPIOperationListPairwiseEntries, AuditLogListResponseAPIOperationReadRun, AuditLogListResponseAPIOperationReadRuns, AuditLogListResponseAPIOperationReadExample, AuditLogListResponseAPIOperationReadExamples, AuditLogListResponseAPIOperationReadFeedback, AuditLogListResponseAPIOperationReadFeedbacks, AuditLogListResponseAPIOperationCreateLicenseShareLink, AuditLogListResponseAPIOperationCreateProvisionedSaasOrg, AuditLogListResponseAPIOperationMintSelfHostedLicense, AuditLogListResponseAPIOperationInviteProvisionedOrgMember, AuditLogListResponseAPIOperationCreateSelfHostedCustomer, AuditLogListResponseAPIOperationUpdateSelfHostedCustomer, AuditLogListResponseAPIOperationUpdateSelfHostedLicense, AuditLogListResponseAPIOperationGetSelfHostedCustomer, AuditLogListResponseAPIOperationGetProvisionedSaasOrg, AuditLogListResponseAPIOperationUpdateProvisionedSaasOrg, AuditLogListResponseAPIOperationGetEntitlements, AuditLogListResponseAPIOperationUpdateEntitlements, AuditLogListResponseAPIOperationDeleteEntitlements, AuditLogListResponseAPIOperationCreateOAuthClient, AuditLogListResponseAPIOperationUpdateOAuthClient, AuditLogListResponseAPIOperationDeleteOAuthClient, AuditLogListResponseAPIOperationRotateOAuthClientSecret, AuditLogListResponseAPIOperationRevokeOAuthGrant, AuditLogListResponseAPIOperationCreateCustomApp, AuditLogListResponseAPIOperationListCustomApps, AuditLogListResponseAPIOperationUpdateCustomApp, AuditLogListResponseAPIOperationDeleteCustomApp, AuditLogListResponseAPIOperationBulkDeleteCustomApps, AuditLogListResponseAPIOperationUpdateCustomAppShare, AuditLogListResponseAPIOperationUpdateCustomAppClaim, AuditLogListResponseAPIOperationDownloadCustomAppSource, AuditLogListResponseAPIOperationCreateCustomAppEditingCredential, AuditLogListResponseAPIOperationCreateCustomAppEditingSandbox, AuditLogListResponseAPIOperationDeleteCustomAppEditingSandbox, AuditLogListResponseAPIOperationCreateTaskset, AuditLogListResponseAPIOperationUpdateTaskset, AuditLogListResponseAPIOperationDeleteTaskset, AuditLogListResponseAPIOperationCreateTasksetVersion, AuditLogListResponseAPIOperationDownloadTasksetBundle, AuditLogListResponseAPIOperationCreateTasksetTask, AuditLogListResponseAPIOperationCreateTasksetTaskVersion, AuditLogListResponseAPIOperationDeleteTasksetTask, AuditLogListResponseAPIOperationGetTasksetTaskFileContent, AuditLogListResponseAPIOperationCreateTasksetWorld, AuditLogListResponseAPIOperationCreateTasksetWorldVersion, AuditLogListResponseAPIOperationGetTasksetWorldFileContent, AuditLogListResponseAPIOperationCreateTasksetRun, AuditLogListResponseAPIOperationCancelTasksetRun, AuditLogListResponseAPIOperationUploadTasksetRunArtifacts, AuditLogListResponseAPIOperationDownloadTasksetRunArtifacts, AuditLogListResponseAPIOperationCreateTasksetBuildReply, AuditLogListResponseAPIOperationCancelTasksetBuild, AuditLogListResponseAPIOperationResolveTasksetBuildFlag, AuditLogListResponseAPIOperationResolveTasksetBuildBlocker, AuditLogListResponseAPIOperationCreateSimulation, AuditLogListResponseAPIOperationUpdateSimulation, AuditLogListResponseAPIOperationDeleteSimulation, AuditLogListResponseAPIOperationGetSimulationFileContent, AuditLogListResponseAPIOperationDownloadSimulationBundle, AuditLogListResponseAPIOperationUploadSimulationWorld, AuditLogListResponseAPIOperationUploadSimulationAgentServiceGraph, AuditLogListResponseAPIOperationUploadSimulationTask, AuditLogListResponseAPIOperationDeleteSimulationTask, AuditLogListResponseAPIOperationCreateSimulationVersion, AuditLogListResponseAPIOperationCreateSimulationBuildReply, AuditLogListResponseAPIOperationCancelSimulationBuild, AuditLogListResponseAPIOperationResumeSimulationBuild, AuditLogListResponseAPIOperationPublishSimulationVersion, AuditLogListResponseAPIOperationCreateSimulationRun, AuditLogListResponseAPIOperationUploadSimulationRunWorld, AuditLogListResponseAPIOperationUploadSimulationRunAgentServiceGraph, AuditLogListResponseAPIOperationUploadSimulationRunTask, AuditLogListResponseAPIOperationDeleteSimulationRunTask, AuditLogListResponseAPIOperationStartSimulationRun, AuditLogListResponseAPIOperationCancelSimulationRun, AuditLogListResponseAPIOperationDownloadSimulationRunBundle, AuditLogListResponseAPIOperationUploadSimulationRunArtifacts, AuditLogListResponseAPIOperationDownloadSimulationRunArtifacts, AuditLogListResponseAPIOperationCreateSimulationFlagOrBlocker, AuditLogListResponseAPIOperationResolveSimulationFlagOrBlocker, AuditLogListResponseAPIOperationCreateRedTeamTarget, AuditLogListResponseAPIOperationCreateRedTeamRun, AuditLogListResponseAPIOperationCancelRedTeamRun, AuditLogListResponseAPIOperationUpdateRedTeamTarget, AuditLogListResponseAPIOperationUpdateRedTeamIssue, AuditLogListResponseAPIOperationTestRedTeamConnection, AuditLogListResponseAPIOperationRefreshRedTeamDiscovery, AuditLogListResponseAPIOperationTestOpGeneric:
		return true
	}
	return false
}

// OCSF category names.
type AuditLogListResponseCategoryName string

const (
	AuditLogListResponseCategoryNameApplicationActivity AuditLogListResponseCategoryName = "Application Activity"
)

func (r AuditLogListResponseCategoryName) IsKnown() bool {
	switch r {
	case AuditLogListResponseCategoryNameApplicationActivity:
		return true
	}
	return false
}

// OCSF category UIDs.
type AuditLogListResponseCategoryUid int64

const (
	AuditLogListResponseCategoryUid6 AuditLogListResponseCategoryUid = 6
)

func (r AuditLogListResponseCategoryUid) IsKnown() bool {
	switch r {
	case AuditLogListResponseCategoryUid6:
		return true
	}
	return false
}

// OCSF class names.
type AuditLogListResponseClassName string

const (
	AuditLogListResponseClassNameAPIActivity AuditLogListResponseClassName = "API Activity"
)

func (r AuditLogListResponseClassName) IsKnown() bool {
	switch r {
	case AuditLogListResponseClassNameAPIActivity:
		return true
	}
	return false
}

// OCSF class UIDs.
type AuditLogListResponseClassUid int64

const (
	AuditLogListResponseClassUid6003 AuditLogListResponseClassUid = 6003
)

func (r AuditLogListResponseClassUid) IsKnown() bool {
	switch r {
	case AuditLogListResponseClassUid6003:
		return true
	}
	return false
}

// OCSF HTTP request object.
type AuditLogListResponseHTTPRequest struct {
	HTTPMethod string `json:"http_method" api:"required"`
	// OCSF URL object.
	URL  AuditLogListResponseHTTPRequestURL  `json:"url" api:"required"`
	JSON auditLogListResponseHTTPRequestJSON `json:"-"`
}

// auditLogListResponseHTTPRequestJSON contains the JSON metadata for the struct
// [AuditLogListResponseHTTPRequest]
type auditLogListResponseHTTPRequestJSON struct {
	HTTPMethod  apijson.Field
	URL         apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *AuditLogListResponseHTTPRequest) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r auditLogListResponseHTTPRequestJSON) RawJSON() string {
	return r.raw
}

// OCSF URL object.
type AuditLogListResponseHTTPRequestURL struct {
	Path string                                 `json:"path" api:"required"`
	JSON auditLogListResponseHTTPRequestURLJSON `json:"-"`
}

// auditLogListResponseHTTPRequestURLJSON contains the JSON metadata for the struct
// [AuditLogListResponseHTTPRequestURL]
type auditLogListResponseHTTPRequestURLJSON struct {
	Path        apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *AuditLogListResponseHTTPRequestURL) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r auditLogListResponseHTTPRequestURLJSON) RawJSON() string {
	return r.raw
}

// OCSF HTTP response object.
type AuditLogListResponseHTTPResponse struct {
	Code int64                                `json:"code" api:"required,nullable"`
	JSON auditLogListResponseHTTPResponseJSON `json:"-"`
}

// auditLogListResponseHTTPResponseJSON contains the JSON metadata for the struct
// [AuditLogListResponseHTTPResponse]
type auditLogListResponseHTTPResponseJSON struct {
	Code        apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *AuditLogListResponseHTTPResponse) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r auditLogListResponseHTTPResponseJSON) RawJSON() string {
	return r.raw
}

// OCSF event metadata.
type AuditLogListResponseMetadata struct {
	// OCSF product object.
	Product AuditLogListResponseMetadataProduct `json:"product" api:"required"`
	Uid     string                              `json:"uid" api:"required" format:"uuid"`
	JSON    auditLogListResponseMetadataJSON    `json:"-"`
}

// auditLogListResponseMetadataJSON contains the JSON metadata for the struct
// [AuditLogListResponseMetadata]
type auditLogListResponseMetadataJSON struct {
	Product     apijson.Field
	Uid         apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *AuditLogListResponseMetadata) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r auditLogListResponseMetadataJSON) RawJSON() string {
	return r.raw
}

// OCSF product object.
type AuditLogListResponseMetadataProduct struct {
	Name       string                                  `json:"name" api:"required"`
	VendorName string                                  `json:"vendor_name" api:"required"`
	JSON       auditLogListResponseMetadataProductJSON `json:"-"`
}

// auditLogListResponseMetadataProductJSON contains the JSON metadata for the
// struct [AuditLogListResponseMetadataProduct]
type auditLogListResponseMetadataProductJSON struct {
	Name        apijson.Field
	VendorName  apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *AuditLogListResponseMetadataProduct) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r auditLogListResponseMetadataProductJSON) RawJSON() string {
	return r.raw
}

// OCSF resource details object.
type AuditLogListResponseResource struct {
	Uid  string                           `json:"uid" api:"required" format:"uuid"`
	JSON auditLogListResponseResourceJSON `json:"-"`
}

// auditLogListResponseResourceJSON contains the JSON metadata for the struct
// [AuditLogListResponseResource]
type auditLogListResponseResourceJSON struct {
	Uid         apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *AuditLogListResponseResource) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r auditLogListResponseResourceJSON) RawJSON() string {
	return r.raw
}

// Severity levels for OCSF events.
type AuditLogListResponseSeverityID int64

const (
	AuditLogListResponseSeverityID99 AuditLogListResponseSeverityID = 99
)

func (r AuditLogListResponseSeverityID) IsKnown() bool {
	switch r {
	case AuditLogListResponseSeverityID99:
		return true
	}
	return false
}

// OCSF network endpoint object.
type AuditLogListResponseSrcEndpoint struct {
	IntermediateIPs []string                            `json:"intermediate_ips" api:"required,nullable"`
	IP              string                              `json:"ip" api:"required,nullable"`
	Port            int64                               `json:"port" api:"required,nullable"`
	JSON            auditLogListResponseSrcEndpointJSON `json:"-"`
}

// auditLogListResponseSrcEndpointJSON contains the JSON metadata for the struct
// [AuditLogListResponseSrcEndpoint]
type auditLogListResponseSrcEndpointJSON struct {
	IntermediateIPs apijson.Field
	IP              apijson.Field
	Port            apijson.Field
	raw             string
	ExtraFields     map[string]apijson.Field
}

func (r *AuditLogListResponseSrcEndpoint) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r auditLogListResponseSrcEndpointJSON) RawJSON() string {
	return r.raw
}

// Status values for OCSF events.
type AuditLogListResponseStatusID int64

const (
	AuditLogListResponseStatusID0  AuditLogListResponseStatusID = 0
	AuditLogListResponseStatusID1  AuditLogListResponseStatusID = 1
	AuditLogListResponseStatusID2  AuditLogListResponseStatusID = 2
	AuditLogListResponseStatusID99 AuditLogListResponseStatusID = 99
)

func (r AuditLogListResponseStatusID) IsKnown() bool {
	switch r {
	case AuditLogListResponseStatusID0, AuditLogListResponseStatusID1, AuditLogListResponseStatusID2, AuditLogListResponseStatusID99:
		return true
	}
	return false
}

// OCSF type UIDs for API Activity (class_uid \* 100 + activity_id).
type AuditLogListResponseTypeUid int64

const (
	AuditLogListResponseTypeUid600300 AuditLogListResponseTypeUid = 600300
	AuditLogListResponseTypeUid600301 AuditLogListResponseTypeUid = 600301
	AuditLogListResponseTypeUid600302 AuditLogListResponseTypeUid = 600302
	AuditLogListResponseTypeUid600303 AuditLogListResponseTypeUid = 600303
	AuditLogListResponseTypeUid600304 AuditLogListResponseTypeUid = 600304
	AuditLogListResponseTypeUid600399 AuditLogListResponseTypeUid = 600399
)

func (r AuditLogListResponseTypeUid) IsKnown() bool {
	switch r {
	case AuditLogListResponseTypeUid600300, AuditLogListResponseTypeUid600301, AuditLogListResponseTypeUid600302, AuditLogListResponseTypeUid600303, AuditLogListResponseTypeUid600304, AuditLogListResponseTypeUid600399:
		return true
	}
	return false
}

// OCSF unmapped attribute for source-specific data.
//
// Reference: https://schema.ocsf.io/1.7.0/classes/base_event
type AuditLogListResponseUnmapped struct {
	// Represents an audit log message.
	//
	// Indexed columns are individual DB columns. All other fields (request_method,
	// request_path, client_host, etc.) live in the enrichments JSONB column.
	OriginalAuditLog AuditLogListResponseUnmappedOriginalAuditLog `json:"original_audit_log" api:"required"`
	JSON             auditLogListResponseUnmappedJSON             `json:"-"`
}

// auditLogListResponseUnmappedJSON contains the JSON metadata for the struct
// [AuditLogListResponseUnmapped]
type auditLogListResponseUnmappedJSON struct {
	OriginalAuditLog apijson.Field
	raw              string
	ExtraFields      map[string]apijson.Field
}

func (r *AuditLogListResponseUnmapped) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r auditLogListResponseUnmappedJSON) RawJSON() string {
	return r.raw
}

// Represents an audit log message.
//
// Indexed columns are individual DB columns. All other fields (request_method,
// request_path, client_host, etc.) live in the enrichments JSONB column.
type AuditLogListResponseUnmappedOriginalAuditLog struct {
	ID       string `json:"id" api:"required" format:"uuid"`
	APIKeyID string `json:"api_key_id" api:"required,nullable" format:"uuid"`
	// Non-indexed request metadata stored in the enrichments JSONB column.
	Enrichments        AuditLogListResponseUnmappedOriginalAuditLogEnrichments `json:"enrichments" api:"required,nullable"`
	LsUserID           string                                                  `json:"ls_user_id" api:"required,nullable" format:"uuid"`
	OperationName      string                                                  `json:"operation_name" api:"required"`
	OperationSucceeded bool                                                    `json:"operation_succeeded" api:"required,nullable"`
	OrganizationID     string                                                  `json:"organization_id" api:"required,nullable" format:"uuid"`
	RequestTime        time.Time                                               `json:"request_time" api:"required" format:"date-time"`
	UserID             string                                                  `json:"user_id" api:"required,nullable" format:"uuid"`
	WorkspaceID        string                                                  `json:"workspace_id" api:"required,nullable" format:"uuid"`
	JSON               auditLogListResponseUnmappedOriginalAuditLogJSON        `json:"-"`
}

// auditLogListResponseUnmappedOriginalAuditLogJSON contains the JSON metadata for
// the struct [AuditLogListResponseUnmappedOriginalAuditLog]
type auditLogListResponseUnmappedOriginalAuditLogJSON struct {
	ID                 apijson.Field
	APIKeyID           apijson.Field
	Enrichments        apijson.Field
	LsUserID           apijson.Field
	OperationName      apijson.Field
	OperationSucceeded apijson.Field
	OrganizationID     apijson.Field
	RequestTime        apijson.Field
	UserID             apijson.Field
	WorkspaceID        apijson.Field
	raw                string
	ExtraFields        map[string]apijson.Field
}

func (r *AuditLogListResponseUnmappedOriginalAuditLog) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r auditLogListResponseUnmappedOriginalAuditLogJSON) RawJSON() string {
	return r.raw
}

// Non-indexed request metadata stored in the enrichments JSONB column.
type AuditLogListResponseUnmappedOriginalAuditLogEnrichments struct {
	// Claims of a minted agent access token. Never the token itself.
	AgentAccessToken AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsAgentAccessToken `json:"agent_access_token" api:"nullable"`
	// Agent a request was refused or flagged for, or ran as, and how the request named
	// it.
	AgentCheck AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsAgentCheck `json:"agent_check" api:"nullable"`
	// LangSmith product that made the request, as reported by the caller.
	Caller     string `json:"caller" api:"nullable"`
	ClientHost string `json:"client_host" api:"nullable"`
	ClientPort int64  `json:"client_port" api:"nullable"`
	// Function whose access-delegation grant the call was made under, set when the
	// delegating sandbox was one of its instances.
	DelegatedFromFunctionID string `json:"delegated_from_function_id" api:"nullable"`
	// Sandbox that made the call under an access-delegation grant, set when the actor
	// fields name its delegator rather than a user acting directly.
	DelegatedFromSandboxID string `json:"delegated_from_sandbox_id" api:"nullable"`
	// Time the server took to handle the request, in milliseconds.
	DurationMilliseconds int64 `json:"duration_milliseconds" api:"nullable"`
	// Claims of a token minted for a federated agent without a deployment.
	FederatedAgentAccessToken AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsFederatedAgentAccessToken `json:"federated_agent_access_token" api:"nullable"`
	// Workload that acted as a service account under a federation rule.
	FederatedWorkload AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsFederatedWorkload `json:"federated_workload" api:"nullable"`
	// Managed Tools gateway a request went through.
	Gateway AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsGateway `json:"gateway" api:"nullable"`
	// True when the invoked tool reported a failure inside a successful response.
	IsToolError   bool     `json:"is_tool_error"`
	RequestMethod string   `json:"request_method"`
	RequestPath   string   `json:"request_path"`
	ResourceIDs   []string `json:"resource_ids" api:"nullable"`
	// LangSmith user ID of the member the resource belonged to, set when that is not
	// the actor.
	ResourceOwnerLsUserID string `json:"resource_owner_ls_user_id" api:"nullable"`
	ResponseStatusCode    int64  `json:"response_status_code" api:"nullable"`
	// Sandbox cluster an instance-admin registration, rotation or rotation finish
	// wrote.
	SandboxCluster AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsSandboxCluster `json:"sandbox_cluster" api:"nullable"`
	// Managed Tools MCP server a request reached.
	Server AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsServer `json:"server" api:"nullable"`
	// Set when the call came from the Tool Gateway simulator. `run` called the tool as
	// usual. `check` ran the gateway's checks and stopped before calling the server,
	// so no tool ran even when the operation succeeded.
	Simulation AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsSimulation `json:"simulation" api:"nullable"`
	// Memberships SSO just-in-time provisioning created at the user's sign-in.
	SSOProvisioning AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsSSOProvisioning `json:"sso_provisioning" api:"nullable"`
	// Tool the request invoked, as named by the caller.
	ToolName string `json:"tool_name" api:"nullable"`
	// Server and tool a Managed Tools gateway routed a call to.
	Upstream AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsUpstream `json:"upstream" api:"nullable"`
	// User-Agent header of the request, truncated to 256 bytes.
	UserAgent string `json:"user_agent" api:"nullable"`
	// A workload's swap under a federation rule. Never either token.
	WorkloadTokenExchange AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsWorkloadTokenExchange `json:"workload_token_exchange" api:"nullable"`
	// Workspaces the organization had when its deletion was requested.
	WorkspaceIDs  []string                                                    `json:"workspace_ids" api:"nullable"`
	XForwardedFor string                                                      `json:"x_forwarded_for" api:"nullable"`
	JSON          auditLogListResponseUnmappedOriginalAuditLogEnrichmentsJSON `json:"-"`
}

// auditLogListResponseUnmappedOriginalAuditLogEnrichmentsJSON contains the JSON
// metadata for the struct
// [AuditLogListResponseUnmappedOriginalAuditLogEnrichments]
type auditLogListResponseUnmappedOriginalAuditLogEnrichmentsJSON struct {
	AgentAccessToken          apijson.Field
	AgentCheck                apijson.Field
	Caller                    apijson.Field
	ClientHost                apijson.Field
	ClientPort                apijson.Field
	DelegatedFromFunctionID   apijson.Field
	DelegatedFromSandboxID    apijson.Field
	DurationMilliseconds      apijson.Field
	FederatedAgentAccessToken apijson.Field
	FederatedWorkload         apijson.Field
	Gateway                   apijson.Field
	IsToolError               apijson.Field
	RequestMethod             apijson.Field
	RequestPath               apijson.Field
	ResourceIDs               apijson.Field
	ResourceOwnerLsUserID     apijson.Field
	ResponseStatusCode        apijson.Field
	SandboxCluster            apijson.Field
	Server                    apijson.Field
	Simulation                apijson.Field
	SSOProvisioning           apijson.Field
	ToolName                  apijson.Field
	Upstream                  apijson.Field
	UserAgent                 apijson.Field
	WorkloadTokenExchange     apijson.Field
	WorkspaceIDs              apijson.Field
	XForwardedFor             apijson.Field
	raw                       string
	ExtraFields               map[string]apijson.Field
}

func (r *AuditLogListResponseUnmappedOriginalAuditLogEnrichments) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r auditLogListResponseUnmappedOriginalAuditLogEnrichmentsJSON) RawJSON() string {
	return r.raw
}

// Claims of a minted agent access token. Never the token itself.
type AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsAgentAccessToken struct {
	Aud            string    `json:"aud" api:"required"`
	Exp            time.Time `json:"exp" api:"required" format:"date-time"`
	Jti            string    `json:"jti" api:"required"`
	LsAgentID      string    `json:"ls_agent_id" api:"required"`
	LsAgentUuid    string    `json:"ls_agent_uuid" api:"required"`
	LsDeploymentID string    `json:"ls_deployment_id" api:"required"`
	LsEnv          string    `json:"ls_env" api:"required"`
	LsProof        string    `json:"ls_proof" api:"required"`
	Sub            string    `json:"sub" api:"required"`
	// Cron that started the agent's run.
	LsTrigger AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsAgentAccessTokenLsTrigger `json:"ls_trigger"`
	// User the agent acts for, not the actor of the mint.
	LsUserID string                                                                      `json:"ls_user_id"`
	JSON     auditLogListResponseUnmappedOriginalAuditLogEnrichmentsAgentAccessTokenJSON `json:"-"`
}

// auditLogListResponseUnmappedOriginalAuditLogEnrichmentsAgentAccessTokenJSON
// contains the JSON metadata for the struct
// [AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsAgentAccessToken]
type auditLogListResponseUnmappedOriginalAuditLogEnrichmentsAgentAccessTokenJSON struct {
	Aud            apijson.Field
	Exp            apijson.Field
	Jti            apijson.Field
	LsAgentID      apijson.Field
	LsAgentUuid    apijson.Field
	LsDeploymentID apijson.Field
	LsEnv          apijson.Field
	LsProof        apijson.Field
	Sub            apijson.Field
	LsTrigger      apijson.Field
	LsUserID       apijson.Field
	raw            string
	ExtraFields    map[string]apijson.Field
}

func (r *AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsAgentAccessToken) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r auditLogListResponseUnmappedOriginalAuditLogEnrichmentsAgentAccessTokenJSON) RawJSON() string {
	return r.raw
}

// Cron that started the agent's run.
type AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsAgentAccessTokenLsTrigger struct {
	ID   string                                                                               `json:"id" api:"required"`
	Kind string                                                                               `json:"kind" api:"required"`
	JSON auditLogListResponseUnmappedOriginalAuditLogEnrichmentsAgentAccessTokenLsTriggerJSON `json:"-"`
}

// auditLogListResponseUnmappedOriginalAuditLogEnrichmentsAgentAccessTokenLsTriggerJSON
// contains the JSON metadata for the struct
// [AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsAgentAccessTokenLsTrigger]
type auditLogListResponseUnmappedOriginalAuditLogEnrichmentsAgentAccessTokenLsTriggerJSON struct {
	ID          apijson.Field
	Kind        apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsAgentAccessTokenLsTrigger) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r auditLogListResponseUnmappedOriginalAuditLogEnrichmentsAgentAccessTokenLsTriggerJSON) RawJSON() string {
	return r.raw
}

// Agent a request was refused or flagged for, or ran as, and how the request named
// it.
type AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsAgentCheck struct {
	// agent_disabled: a workspace admin disabled the agent. agent_mismatch: the
	// request's agent access token names another agent than its API key. agent_found:
	// the request ran as the agent its agent service account belongs to.
	Outcome string `json:"outcome" api:"required"`
	// How the request named the agent: key (an API key bound to the agent),
	// agent_service_account (a federated login as the agent's service account),
	// access_token, or fleet_agent. For a refused token request, how the agent proved
	// itself, as in ls_proof.
	FoundBy            string                                                                `json:"found_by"`
	LsAgentID          string                                                                `json:"ls_agent_id"`
	LsAgentUuid        string                                                                `json:"ls_agent_uuid"`
	LsEnv              string                                                                `json:"ls_env"`
	LsEnvironmentID    string                                                                `json:"ls_environment_id"`
	LsFederationRuleID string                                                                `json:"ls_federation_rule_id"`
	LsServiceAccountID string                                                                `json:"ls_service_account_id"`
	LsUserID           string                                                                `json:"ls_user_id"`
	JSON               auditLogListResponseUnmappedOriginalAuditLogEnrichmentsAgentCheckJSON `json:"-"`
}

// auditLogListResponseUnmappedOriginalAuditLogEnrichmentsAgentCheckJSON contains
// the JSON metadata for the struct
// [AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsAgentCheck]
type auditLogListResponseUnmappedOriginalAuditLogEnrichmentsAgentCheckJSON struct {
	Outcome            apijson.Field
	FoundBy            apijson.Field
	LsAgentID          apijson.Field
	LsAgentUuid        apijson.Field
	LsEnv              apijson.Field
	LsEnvironmentID    apijson.Field
	LsFederationRuleID apijson.Field
	LsServiceAccountID apijson.Field
	LsUserID           apijson.Field
	raw                string
	ExtraFields        map[string]apijson.Field
}

func (r *AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsAgentCheck) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r auditLogListResponseUnmappedOriginalAuditLogEnrichmentsAgentCheckJSON) RawJSON() string {
	return r.raw
}

// Claims of a token minted for a federated agent without a deployment.
type AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsFederatedAgentAccessToken struct {
	Aud                  string    `json:"aud" api:"required"`
	Exp                  time.Time `json:"exp" api:"required" format:"date-time"`
	Jti                  string    `json:"jti" api:"required"`
	LsAgentEnvironmentID string    `json:"ls_agent_environment_id" api:"required"`
	LsAgentID            string    `json:"ls_agent_id" api:"required"`
	LsAgentUuid          string    `json:"ls_agent_uuid" api:"required"`
	LsEnv                string    `json:"ls_env" api:"required"`
	LsProof              string    `json:"ls_proof" api:"required"`
	Sub                  string    `json:"sub" api:"required"`
	// User the agent acts for, not the actor of the mint.
	LsUserID string                                                                               `json:"ls_user_id"`
	JSON     auditLogListResponseUnmappedOriginalAuditLogEnrichmentsFederatedAgentAccessTokenJSON `json:"-"`
}

// auditLogListResponseUnmappedOriginalAuditLogEnrichmentsFederatedAgentAccessTokenJSON
// contains the JSON metadata for the struct
// [AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsFederatedAgentAccessToken]
type auditLogListResponseUnmappedOriginalAuditLogEnrichmentsFederatedAgentAccessTokenJSON struct {
	Aud                  apijson.Field
	Exp                  apijson.Field
	Jti                  apijson.Field
	LsAgentEnvironmentID apijson.Field
	LsAgentID            apijson.Field
	LsAgentUuid          apijson.Field
	LsEnv                apijson.Field
	LsProof              apijson.Field
	Sub                  apijson.Field
	LsUserID             apijson.Field
	raw                  string
	ExtraFields          map[string]apijson.Field
}

func (r *AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsFederatedAgentAccessToken) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r auditLogListResponseUnmappedOriginalAuditLogEnrichmentsFederatedAgentAccessTokenJSON) RawJSON() string {
	return r.raw
}

// Workload that acted as a service account under a federation rule.
type AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsFederatedWorkload struct {
	// Workload identity federation rule it acted under.
	FederationRuleID string `json:"federation_rule_id" api:"required"`
	// Service account the rule lets it act as.
	ServiceAccountID string                                                                       `json:"service_account_id" api:"required"`
	JSON             auditLogListResponseUnmappedOriginalAuditLogEnrichmentsFederatedWorkloadJSON `json:"-"`
}

// auditLogListResponseUnmappedOriginalAuditLogEnrichmentsFederatedWorkloadJSON
// contains the JSON metadata for the struct
// [AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsFederatedWorkload]
type auditLogListResponseUnmappedOriginalAuditLogEnrichmentsFederatedWorkloadJSON struct {
	FederationRuleID apijson.Field
	ServiceAccountID apijson.Field
	raw              string
	ExtraFields      map[string]apijson.Field
}

func (r *AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsFederatedWorkload) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r auditLogListResponseUnmappedOriginalAuditLogEnrichmentsFederatedWorkloadJSON) RawJSON() string {
	return r.raw
}

// Managed Tools gateway a request went through.
type AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsGateway struct {
	ID   string                                                             `json:"id" api:"required"`
	Name string                                                             `json:"name" api:"required"`
	JSON auditLogListResponseUnmappedOriginalAuditLogEnrichmentsGatewayJSON `json:"-"`
}

// auditLogListResponseUnmappedOriginalAuditLogEnrichmentsGatewayJSON contains the
// JSON metadata for the struct
// [AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsGateway]
type auditLogListResponseUnmappedOriginalAuditLogEnrichmentsGatewayJSON struct {
	ID          apijson.Field
	Name        apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsGateway) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r auditLogListResponseUnmappedOriginalAuditLogEnrichmentsGatewayJSON) RawJSON() string {
	return r.raw
}

// Sandbox cluster an instance-admin registration, rotation or rotation finish
// wrote.
type AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsSandboxCluster struct {
	IngressURL string `json:"ingress_url" api:"required"`
	Name       string `json:"name" api:"required"`
	// Set on a rotation finish sent with skip_quiet_window: true, which drops the
	// previous secret even while hosts still sign with it. Also set when the call was
	// refused.
	IsQuietWindowSkipRequested bool                                                                      `json:"is_quiet_window_skip_requested"`
	VolumeUuid                 string                                                                    `json:"volume_uuid"`
	JSON                       auditLogListResponseUnmappedOriginalAuditLogEnrichmentsSandboxClusterJSON `json:"-"`
}

// auditLogListResponseUnmappedOriginalAuditLogEnrichmentsSandboxClusterJSON
// contains the JSON metadata for the struct
// [AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsSandboxCluster]
type auditLogListResponseUnmappedOriginalAuditLogEnrichmentsSandboxClusterJSON struct {
	IngressURL                 apijson.Field
	Name                       apijson.Field
	IsQuietWindowSkipRequested apijson.Field
	VolumeUuid                 apijson.Field
	raw                        string
	ExtraFields                map[string]apijson.Field
}

func (r *AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsSandboxCluster) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r auditLogListResponseUnmappedOriginalAuditLogEnrichmentsSandboxClusterJSON) RawJSON() string {
	return r.raw
}

// Managed Tools MCP server a request reached.
type AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsServer struct {
	Name string                                                            `json:"name" api:"required"`
	ID   string                                                            `json:"id"`
	Host string                                                            `json:"host"`
	Key  string                                                            `json:"key"`
	JSON auditLogListResponseUnmappedOriginalAuditLogEnrichmentsServerJSON `json:"-"`
}

// auditLogListResponseUnmappedOriginalAuditLogEnrichmentsServerJSON contains the
// JSON metadata for the struct
// [AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsServer]
type auditLogListResponseUnmappedOriginalAuditLogEnrichmentsServerJSON struct {
	Name        apijson.Field
	ID          apijson.Field
	Host        apijson.Field
	Key         apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsServer) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r auditLogListResponseUnmappedOriginalAuditLogEnrichmentsServerJSON) RawJSON() string {
	return r.raw
}

// Set when the call came from the Tool Gateway simulator. `run` called the tool as
// usual. `check` ran the gateway's checks and stopped before calling the server,
// so no tool ran even when the operation succeeded.
type AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsSimulation string

const (
	AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsSimulationRun   AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsSimulation = "run"
	AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsSimulationCheck AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsSimulation = "check"
)

func (r AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsSimulation) IsKnown() bool {
	switch r {
	case AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsSimulationRun, AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsSimulationCheck:
		return true
	}
	return false
}

// Memberships SSO just-in-time provisioning created at the user's sign-in.
type AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsSSOProvisioning struct {
	// How the user signed in: SAML SSO, an organization's OIDC SSO, or a self-hosted
	// instance's OIDC SSO.
	Method AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsSSOProvisioningMethod `json:"method" api:"required"`
	// Role of the created organization membership, set when the user was not already a
	// member.
	OrganizationRoleID string `json:"organization_role_id"`
	// Workspaces the user was added to.
	WorkspaceIDs []string `json:"workspace_ids"`
	// Role of the created workspace memberships.
	WorkspaceRoleID string                                                                     `json:"workspace_role_id"`
	JSON            auditLogListResponseUnmappedOriginalAuditLogEnrichmentsSSOProvisioningJSON `json:"-"`
}

// auditLogListResponseUnmappedOriginalAuditLogEnrichmentsSSOProvisioningJSON
// contains the JSON metadata for the struct
// [AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsSSOProvisioning]
type auditLogListResponseUnmappedOriginalAuditLogEnrichmentsSSOProvisioningJSON struct {
	Method             apijson.Field
	OrganizationRoleID apijson.Field
	WorkspaceIDs       apijson.Field
	WorkspaceRoleID    apijson.Field
	raw                string
	ExtraFields        map[string]apijson.Field
}

func (r *AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsSSOProvisioning) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r auditLogListResponseUnmappedOriginalAuditLogEnrichmentsSSOProvisioningJSON) RawJSON() string {
	return r.raw
}

// How the user signed in: SAML SSO, an organization's OIDC SSO, or a self-hosted
// instance's OIDC SSO.
type AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsSSOProvisioningMethod string

const (
	AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsSSOProvisioningMethodSAML           AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsSSOProvisioningMethod = "saml"
	AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsSSOProvisioningMethodOidc           AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsSSOProvisioningMethod = "oidc"
	AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsSSOProvisioningMethodSelfHostedOidc AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsSSOProvisioningMethod = "self_hosted_oidc"
)

func (r AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsSSOProvisioningMethod) IsKnown() bool {
	switch r {
	case AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsSSOProvisioningMethodSAML, AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsSSOProvisioningMethodOidc, AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsSSOProvisioningMethodSelfHostedOidc:
		return true
	}
	return false
}

// Server and tool a Managed Tools gateway routed a call to.
type AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsUpstream struct {
	ToolName         string                                                              `json:"tool_name" api:"required"`
	BuiltinServerKey string                                                              `json:"builtin_server_key"`
	ServerID         string                                                              `json:"server_id"`
	JSON             auditLogListResponseUnmappedOriginalAuditLogEnrichmentsUpstreamJSON `json:"-"`
}

// auditLogListResponseUnmappedOriginalAuditLogEnrichmentsUpstreamJSON contains the
// JSON metadata for the struct
// [AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsUpstream]
type auditLogListResponseUnmappedOriginalAuditLogEnrichmentsUpstreamJSON struct {
	ToolName         apijson.Field
	BuiltinServerKey apijson.Field
	ServerID         apijson.Field
	raw              string
	ExtraFields      map[string]apijson.Field
}

func (r *AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsUpstream) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r auditLogListResponseUnmappedOriginalAuditLogEnrichmentsUpstreamJSON) RawJSON() string {
	return r.raw
}

// A workload's swap under a federation rule. Never either token.
type AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsWorkloadTokenExchange struct {
	FederationRuleID string `json:"federation_rule_id" api:"required"`
	// The rule's issuer.
	Issuer           string    `json:"issuer" api:"required"`
	ServiceAccountID string    `json:"service_account_id" api:"required"`
	Exp              time.Time `json:"exp" format:"date-time"`
	// ID of the access token issued.
	Jti           string `json:"jti"`
	RefusalReason string `json:"refusal_reason"`
	// The workload token's subject, once its signature checked out.
	Subject string                                                                           `json:"subject"`
	JSON    auditLogListResponseUnmappedOriginalAuditLogEnrichmentsWorkloadTokenExchangeJSON `json:"-"`
}

// auditLogListResponseUnmappedOriginalAuditLogEnrichmentsWorkloadTokenExchangeJSON
// contains the JSON metadata for the struct
// [AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsWorkloadTokenExchange]
type auditLogListResponseUnmappedOriginalAuditLogEnrichmentsWorkloadTokenExchangeJSON struct {
	FederationRuleID apijson.Field
	Issuer           apijson.Field
	ServiceAccountID apijson.Field
	Exp              apijson.Field
	Jti              apijson.Field
	RefusalReason    apijson.Field
	Subject          apijson.Field
	raw              string
	ExtraFields      map[string]apijson.Field
}

func (r *AuditLogListResponseUnmappedOriginalAuditLogEnrichmentsWorkloadTokenExchange) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r auditLogListResponseUnmappedOriginalAuditLogEnrichmentsWorkloadTokenExchangeJSON) RawJSON() string {
	return r.raw
}

type AuditLogListOperationsResponse struct {
	Operations []string                           `json:"operations" api:"required"`
	JSON       auditLogListOperationsResponseJSON `json:"-"`
}

// auditLogListOperationsResponseJSON contains the JSON metadata for the struct
// [AuditLogListOperationsResponse]
type auditLogListOperationsResponseJSON struct {
	Operations  apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *AuditLogListOperationsResponse) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r auditLogListOperationsResponseJSON) RawJSON() string {
	return r.raw
}

type AuditLogListParams struct {
	// End datetime (inclusive) in ISO 8601 format
	EndTime param.Field[time.Time] `query:"end_time" api:"required" format:"date-time"`
	// Start datetime (inclusive) in ISO 8601 format
	StartTime param.Field[time.Time] `query:"start_time" api:"required" format:"date-time"`
	// Filter by API key actor (api_key_id).
	ActorAPIKeyIDs param.Field[[]string] `query:"actor_api_key_ids" format:"uuid"`
	// Filter by human actor (ls_user_id).
	ActorLsUserIDs param.Field[[]string] `query:"actor_ls_user_ids" format:"uuid"`
	// The next_cursor value from the previous page.
	Cursor param.Field[string] `query:"cursor"`
	// Number of audit logs per page when page_size is omitted. Replaced by page_size.
	Limit param.Field[int64] `query:"limit"`
	// Filter by operation names. If omitted, all operations are returned.
	Operations param.Field[[]AuditLogListParamsOperation] `query:"operations"`
	// Number of audit logs per page, 1 to 100. When omitted, limit is used, which
	// defaults to 10.
	PageSize param.Field[int64] `query:"page_size"`
	// Filter by resource ID. Matches if any resource ID is present on the log.
	ResourceIDs param.Field[[]string] `query:"resource_ids"`
	// Filter by workspace ID
	WorkspaceID param.Field[string] `query:"workspace_id" format:"uuid"`
}

// URLQuery serializes [AuditLogListParams]'s query parameters as `url.Values`.
func (r AuditLogListParams) URLQuery() (v url.Values) {
	return apiquery.MarshalWithSettings(r, apiquery.QuerySettings{
		ArrayFormat:  apiquery.ArrayQueryFormatRepeat,
		NestedFormat: apiquery.NestedQueryFormatBrackets,
	})
}

// Operations that are logged in audit_logs database table.
type AuditLogListParamsOperation string

const (
	AuditLogListParamsOperationCreateAPIKey                           AuditLogListParamsOperation = "create_api_key"
	AuditLogListParamsOperationDeleteAPIKey                           AuditLogListParamsOperation = "delete_api_key"
	AuditLogListParamsOperationCreatePersonalAccessToken              AuditLogListParamsOperation = "create_personal_access_token"
	AuditLogListParamsOperationDeletePersonalAccessToken              AuditLogListParamsOperation = "delete_personal_access_token"
	AuditLogListParamsOperationRevokePersonalAccessToken              AuditLogListParamsOperation = "revoke_personal_access_token"
	AuditLogListParamsOperationReinstatePersonalAccessToken           AuditLogListParamsOperation = "reinstate_personal_access_token"
	AuditLogListParamsOperationCreateServiceKey                       AuditLogListParamsOperation = "create_service_key"
	AuditLogListParamsOperationDeleteServiceKey                       AuditLogListParamsOperation = "delete_service_key"
	AuditLogListParamsOperationUpdateServiceKey                       AuditLogListParamsOperation = "update_service_key"
	AuditLogListParamsOperationCreateRole                             AuditLogListParamsOperation = "create_role"
	AuditLogListParamsOperationUpdateRole                             AuditLogListParamsOperation = "update_role"
	AuditLogListParamsOperationDeleteRole                             AuditLogListParamsOperation = "delete_role"
	AuditLogListParamsOperationUpsertRoleRestriction                  AuditLogListParamsOperation = "upsert_role_restriction"
	AuditLogListParamsOperationInviteUserToOrg                        AuditLogListParamsOperation = "invite_user_to_org"
	AuditLogListParamsOperationInviteUsersToOrgBatch                  AuditLogListParamsOperation = "invite_users_to_org_batch"
	AuditLogListParamsOperationAddBasicAuthUsersToOrg                 AuditLogListParamsOperation = "add_basic_auth_users_to_org"
	AuditLogListParamsOperationUpdateBasicAuthUser                    AuditLogListParamsOperation = "update_basic_auth_user"
	AuditLogListParamsOperationDeleteOrgPendingMember                 AuditLogListParamsOperation = "delete_org_pending_member"
	AuditLogListParamsOperationUpdateOrgPendingMember                 AuditLogListParamsOperation = "update_org_pending_member"
	AuditLogListParamsOperationDeleteOrgMember                        AuditLogListParamsOperation = "delete_org_member"
	AuditLogListParamsOperationUpdateOrgMember                        AuditLogListParamsOperation = "update_org_member"
	AuditLogListParamsOperationCreateSSOSettings                      AuditLogListParamsOperation = "create_sso_settings"
	AuditLogListParamsOperationUpdateSSOSettings                      AuditLogListParamsOperation = "update_sso_settings"
	AuditLogListParamsOperationDeleteSSOSettings                      AuditLogListParamsOperation = "delete_sso_settings"
	AuditLogListParamsOperationUpdateDefaultSSOProvisionOrganization  AuditLogListParamsOperation = "update_default_sso_provision_organization"
	AuditLogListParamsOperationUpdateLoginMethods                     AuditLogListParamsOperation = "update_login_methods"
	AuditLogListParamsOperationCreateOidcIntegration                  AuditLogListParamsOperation = "create_oidc_integration"
	AuditLogListParamsOperationUpdateOidcIntegration                  AuditLogListParamsOperation = "update_oidc_integration"
	AuditLogListParamsOperationDeleteOidcIntegration                  AuditLogListParamsOperation = "delete_oidc_integration"
	AuditLogListParamsOperationCreateFederationRule                   AuditLogListParamsOperation = "create_federation_rule"
	AuditLogListParamsOperationUpdateFederationRule                   AuditLogListParamsOperation = "update_federation_rule"
	AuditLogListParamsOperationDeleteFederationRule                   AuditLogListParamsOperation = "delete_federation_rule"
	AuditLogListParamsOperationCreateOidcSSOSettings                  AuditLogListParamsOperation = "create_oidc_sso_settings"
	AuditLogListParamsOperationUpdateOidcSSOSettings                  AuditLogListParamsOperation = "update_oidc_sso_settings"
	AuditLogListParamsOperationDeleteOidcSSOSettings                  AuditLogListParamsOperation = "delete_oidc_sso_settings"
	AuditLogListParamsOperationDeleteOidcSSOLoginMethod               AuditLogListParamsOperation = "delete_oidc_sso_login_method"
	AuditLogListParamsOperationUpdateSSOLoginProtocol                 AuditLogListParamsOperation = "update_sso_login_protocol"
	AuditLogListParamsOperationUpdateOrganizationInfo                 AuditLogListParamsOperation = "update_organization_info"
	AuditLogListParamsOperationUpdateBusinessInfo                     AuditLogListParamsOperation = "update_business_info"
	AuditLogListParamsOperationUpdatePaymentPlan                      AuditLogListParamsOperation = "update_payment_plan"
	AuditLogListParamsOperationUpdatePaymentMethod                    AuditLogListParamsOperation = "update_payment_method"
	AuditLogListParamsOperationCreatePaymentSetupIntent               AuditLogListParamsOperation = "create_payment_setup_intent"
	AuditLogListParamsOperationCreatePaymentCheckoutSession           AuditLogListParamsOperation = "create_payment_checkout_session"
	AuditLogListParamsOperationConfirmPaymentCheckoutSession          AuditLogListParamsOperation = "confirm_payment_checkout_session"
	AuditLogListParamsOperationCreatePaymentAccountLink               AuditLogListParamsOperation = "create_payment_account_link"
	AuditLogListParamsOperationCreateWorkspace                        AuditLogListParamsOperation = "create_workspace"
	AuditLogListParamsOperationUpdateWorkspace                        AuditLogListParamsOperation = "update_workspace"
	AuditLogListParamsOperationDeleteWorkspace                        AuditLogListParamsOperation = "delete_workspace"
	AuditLogListParamsOperationAddMemberToWorkspace                   AuditLogListParamsOperation = "add_member_to_workspace"
	AuditLogListParamsOperationAddMembersToWorkspaceBatch             AuditLogListParamsOperation = "add_members_to_workspace_batch"
	AuditLogListParamsOperationDeleteWorkspaceMember                  AuditLogListParamsOperation = "delete_workspace_member"
	AuditLogListParamsOperationUpdateWorkspaceMember                  AuditLogListParamsOperation = "update_workspace_member"
	AuditLogListParamsOperationDeleteWorkspacePendingMember           AuditLogListParamsOperation = "delete_workspace_pending_member"
	AuditLogListParamsOperationUpdateWorkspacePendingMember           AuditLogListParamsOperation = "update_workspace_pending_member"
	AuditLogListParamsOperationReadWorkspaceEncryptedSecrets          AuditLogListParamsOperation = "read_workspace_encrypted_secrets"
	AuditLogListParamsOperationReadWorkspaceSecrets                   AuditLogListParamsOperation = "read_workspace_secrets"
	AuditLogListParamsOperationUpdateWorkspaceSecrets                 AuditLogListParamsOperation = "update_workspace_secrets"
	AuditLogListParamsOperationDeleteWorkspaceSecret                  AuditLogListParamsOperation = "delete_workspace_secret"
	AuditLogListParamsOperationUpsertWorkspaceSecret                  AuditLogListParamsOperation = "upsert_workspace_secret"
	AuditLogListParamsOperationReadOrgEncryptedSecrets                AuditLogListParamsOperation = "read_org_encrypted_secrets"
	AuditLogListParamsOperationUpdateOrgSecrets                       AuditLogListParamsOperation = "update_org_secrets"
	AuditLogListParamsOperationUnshareEntities                        AuditLogListParamsOperation = "unshare_entities"
	AuditLogListParamsOperationUpsertSlackAppConfiguration            AuditLogListParamsOperation = "upsert_slack_app_configuration"
	AuditLogListParamsOperationDeleteSlackAppConfiguration            AuditLogListParamsOperation = "delete_slack_app_configuration"
	AuditLogListParamsOperationUpsertGitHubAppConfiguration           AuditLogListParamsOperation = "upsert_github_app_configuration"
	AuditLogListParamsOperationUpdateGitHubAppConfiguration           AuditLogListParamsOperation = "update_github_app_configuration"
	AuditLogListParamsOperationDeleteGitHubAppConfiguration           AuditLogListParamsOperation = "delete_github_app_configuration"
	AuditLogListParamsOperationUpsertBuiltinOAuthApp                  AuditLogListParamsOperation = "upsert_builtin_oauth_app"
	AuditLogListParamsOperationDeleteBuiltinOAuthApp                  AuditLogListParamsOperation = "delete_builtin_oauth_app"
	AuditLogListParamsOperationUpsertGitlabConnection                 AuditLogListParamsOperation = "upsert_gitlab_connection"
	AuditLogListParamsOperationDeleteGitlabConnection                 AuditLogListParamsOperation = "delete_gitlab_connection"
	AuditLogListParamsOperationSetTenantHandle                        AuditLogListParamsOperation = "set_tenant_handle"
	AuditLogListParamsOperationCreateTagKey                           AuditLogListParamsOperation = "create_tag_key"
	AuditLogListParamsOperationUpdateTagKey                           AuditLogListParamsOperation = "update_tag_key"
	AuditLogListParamsOperationDeleteTagKey                           AuditLogListParamsOperation = "delete_tag_key"
	AuditLogListParamsOperationCreateTagValue                         AuditLogListParamsOperation = "create_tag_value"
	AuditLogListParamsOperationUpdateTagValue                         AuditLogListParamsOperation = "update_tag_value"
	AuditLogListParamsOperationDeleteTagValue                         AuditLogListParamsOperation = "delete_tag_value"
	AuditLogListParamsOperationCreateTagging                          AuditLogListParamsOperation = "create_tagging"
	AuditLogListParamsOperationDeleteTagging                          AuditLogListParamsOperation = "delete_tagging"
	AuditLogListParamsOperationCreateAgent                            AuditLogListParamsOperation = "create_agent"
	AuditLogListParamsOperationCreateAgentEnvironment                 AuditLogListParamsOperation = "create_agent_environment"
	AuditLogListParamsOperationUpdateAgent                            AuditLogListParamsOperation = "update_agent"
	AuditLogListParamsOperationDeleteAgent                            AuditLogListParamsOperation = "delete_agent"
	AuditLogListParamsOperationCreateAgentRuntimeBinding              AuditLogListParamsOperation = "create_agent_runtime_binding"
	AuditLogListParamsOperationUpdateAgentRuntime                     AuditLogListParamsOperation = "update_agent_runtime"
	AuditLogListParamsOperationCreateAgentEnvironmentAPIKey           AuditLogListParamsOperation = "create_agent_environment_api_key"
	AuditLogListParamsOperationDeleteAgentEnvironmentAPIKey           AuditLogListParamsOperation = "delete_agent_environment_api_key"
	AuditLogListParamsOperationCreateAgentFederatedLogin              AuditLogListParamsOperation = "create_agent_federated_login"
	AuditLogListParamsOperationDeleteAgentFederatedLogin              AuditLogListParamsOperation = "delete_agent_federated_login"
	AuditLogListParamsOperationDisableAgentEnvironment                AuditLogListParamsOperation = "disable_agent_environment"
	AuditLogListParamsOperationEnableAgentEnvironment                 AuditLogListParamsOperation = "enable_agent_environment"
	AuditLogListParamsOperationCreateTracerSession                    AuditLogListParamsOperation = "create_tracer_session"
	AuditLogListParamsOperationUpdateTracerSession                    AuditLogListParamsOperation = "update_tracer_session"
	AuditLogListParamsOperationDeleteTracerSession                    AuditLogListParamsOperation = "delete_tracer_session"
	AuditLogListParamsOperationDeleteTracerSessions                   AuditLogListParamsOperation = "delete_tracer_sessions"
	AuditLogListParamsOperationListRules                              AuditLogListParamsOperation = "list_rules"
	AuditLogListParamsOperationDeleteRuns                             AuditLogListParamsOperation = "delete_runs"
	AuditLogListParamsOperationShareRun                               AuditLogListParamsOperation = "share_run"
	AuditLogListParamsOperationUnshareRun                             AuditLogListParamsOperation = "unshare_run"
	AuditLogListParamsOperationShareThread                            AuditLogListParamsOperation = "share_thread"
	AuditLogListParamsOperationUnshareThread                          AuditLogListParamsOperation = "unshare_thread"
	AuditLogListParamsOperationCreateDataset                          AuditLogListParamsOperation = "create_dataset"
	AuditLogListParamsOperationCreateCsvDataset                       AuditLogListParamsOperation = "create_csv_dataset"
	AuditLogListParamsOperationCreateExperimentViaUpload              AuditLogListParamsOperation = "create_experiment_via_upload"
	AuditLogListParamsOperationCreatePlaygroundExperiment             AuditLogListParamsOperation = "create_playground_experiment"
	AuditLogListParamsOperationCreateComparativeExperiment            AuditLogListParamsOperation = "create_comparative_experiment"
	AuditLogListParamsOperationDeleteComparativeExperiment            AuditLogListParamsOperation = "delete_comparative_experiment"
	AuditLogListParamsOperationDeleteDataset                          AuditLogListParamsOperation = "delete_dataset"
	AuditLogListParamsOperationDeleteDatasets                         AuditLogListParamsOperation = "delete_datasets"
	AuditLogListParamsOperationUpdateDataset                          AuditLogListParamsOperation = "update_dataset"
	AuditLogListParamsOperationUpdateDatasetVersion                   AuditLogListParamsOperation = "update_dataset_version"
	AuditLogListParamsOperationUpdateDatasetSplits                    AuditLogListParamsOperation = "update_dataset_splits"
	AuditLogListParamsOperationShareDataset                           AuditLogListParamsOperation = "share_dataset"
	AuditLogListParamsOperationUnshareDataset                         AuditLogListParamsOperation = "unshare_dataset"
	AuditLogListParamsOperationCloneDataset                           AuditLogListParamsOperation = "clone_dataset"
	AuditLogListParamsOperationDownloadDataset                        AuditLogListParamsOperation = "download_dataset"
	AuditLogListParamsOperationCreateExample                          AuditLogListParamsOperation = "create_example"
	AuditLogListParamsOperationCreateExamples                         AuditLogListParamsOperation = "create_examples"
	AuditLogListParamsOperationUpdateExample                          AuditLogListParamsOperation = "update_example"
	AuditLogListParamsOperationUpdateExamples                         AuditLogListParamsOperation = "update_examples"
	AuditLogListParamsOperationUpdateExamplesMetadata                 AuditLogListParamsOperation = "update_examples_metadata"
	AuditLogListParamsOperationSyncExamples                           AuditLogListParamsOperation = "sync_examples"
	AuditLogListParamsOperationDeleteExample                          AuditLogListParamsOperation = "delete_example"
	AuditLogListParamsOperationDeleteExamples                         AuditLogListParamsOperation = "delete_examples"
	AuditLogListParamsOperationCreateBulkExport                       AuditLogListParamsOperation = "create_bulk_export"
	AuditLogListParamsOperationCancelBulkExport                       AuditLogListParamsOperation = "cancel_bulk_export"
	AuditLogListParamsOperationReadBulkExportDestination              AuditLogListParamsOperation = "read_bulk_export_destination"
	AuditLogListParamsOperationCreateBulkExportDestination            AuditLogListParamsOperation = "create_bulk_export_destination"
	AuditLogListParamsOperationUpdateBulkExportDestination            AuditLogListParamsOperation = "update_bulk_export_destination"
	AuditLogListParamsOperationDeleteBulkExportDestination            AuditLogListParamsOperation = "delete_bulk_export_destination"
	AuditLogListParamsOperationUpdateTtlSettings                      AuditLogListParamsOperation = "update_ttl_settings"
	AuditLogListParamsOperationUpdateWorkspacePatAccessPolicy         AuditLogListParamsOperation = "update_workspace_pat_access_policy"
	AuditLogListParamsOperationUpdateUsageLimit                       AuditLogListParamsOperation = "update_usage_limit"
	AuditLogListParamsOperationDeleteUsageLimit                       AuditLogListParamsOperation = "delete_usage_limit"
	AuditLogListParamsOperationCreateModelPriceMap                    AuditLogListParamsOperation = "create_model_price_map"
	AuditLogListParamsOperationUpdateModelPriceMap                    AuditLogListParamsOperation = "update_model_price_map"
	AuditLogListParamsOperationDeleteModelPriceMap                    AuditLogListParamsOperation = "delete_model_price_map"
	AuditLogListParamsOperationCreateChart                            AuditLogListParamsOperation = "create_chart"
	AuditLogListParamsOperationUpdateChart                            AuditLogListParamsOperation = "update_chart"
	AuditLogListParamsOperationDeleteChart                            AuditLogListParamsOperation = "delete_chart"
	AuditLogListParamsOperationCreateChartSection                     AuditLogListParamsOperation = "create_chart_section"
	AuditLogListParamsOperationUpdateChartSection                     AuditLogListParamsOperation = "update_chart_section"
	AuditLogListParamsOperationDeleteChartSection                     AuditLogListParamsOperation = "delete_chart_section"
	AuditLogListParamsOperationCloneChartSection                      AuditLogListParamsOperation = "clone_chart_section"
	AuditLogListParamsOperationCreateOrgChart                         AuditLogListParamsOperation = "create_org_chart"
	AuditLogListParamsOperationUpdateOrgChart                         AuditLogListParamsOperation = "update_org_chart"
	AuditLogListParamsOperationDeleteOrgChart                         AuditLogListParamsOperation = "delete_org_chart"
	AuditLogListParamsOperationCreateOrgChartSection                  AuditLogListParamsOperation = "create_org_chart_section"
	AuditLogListParamsOperationUpdateOrgChartSection                  AuditLogListParamsOperation = "update_org_chart_section"
	AuditLogListParamsOperationDeleteOrgChartSection                  AuditLogListParamsOperation = "delete_org_chart_section"
	AuditLogListParamsOperationCreatePromptWebhook                    AuditLogListParamsOperation = "create_prompt_webhook"
	AuditLogListParamsOperationUpdatePromptWebhook                    AuditLogListParamsOperation = "update_prompt_webhook"
	AuditLogListParamsOperationDeletePromptWebhook                    AuditLogListParamsOperation = "delete_prompt_webhook"
	AuditLogListParamsOperationTestPromptWebhook                      AuditLogListParamsOperation = "test_prompt_webhook"
	AuditLogListParamsOperationCreateDeployment                       AuditLogListParamsOperation = "create_deployment"
	AuditLogListParamsOperationUpdateDeployment                       AuditLogListParamsOperation = "update_deployment"
	AuditLogListParamsOperationDeleteDeployment                       AuditLogListParamsOperation = "delete_deployment"
	AuditLogListParamsOperationCancelDeploymentRuns                   AuditLogListParamsOperation = "cancel_deployment_runs"
	AuditLogListParamsOperationRunDeploymentOnBehalfOf                AuditLogListParamsOperation = "run_deployment_on_behalf_of"
	AuditLogListParamsOperationActOnDeploymentOnBehalfOf              AuditLogListParamsOperation = "act_on_deployment_on_behalf_of"
	AuditLogListParamsOperationUpdateDeploymentRunOnBehalfOf          AuditLogListParamsOperation = "update_deployment_run_on_behalf_of"
	AuditLogListParamsOperationCreateAccessPolicy                     AuditLogListParamsOperation = "create_access_policy"
	AuditLogListParamsOperationDeleteAccessPolicy                     AuditLogListParamsOperation = "delete_access_policy"
	AuditLogListParamsOperationListAccessPolicies                     AuditLogListParamsOperation = "list_access_policies"
	AuditLogListParamsOperationReadAccessPolicy                       AuditLogListParamsOperation = "read_access_policy"
	AuditLogListParamsOperationUpdateAccessPolicy                     AuditLogListParamsOperation = "update_access_policy"
	AuditLogListParamsOperationAttachAccessPolicies                   AuditLogListParamsOperation = "attach_access_policies"
	AuditLogListParamsOperationDetachAccessPolicies                   AuditLogListParamsOperation = "detach_access_policies"
	AuditLogListParamsOperationReadRoleAccessPolicies                 AuditLogListParamsOperation = "read_role_access_policies"
	AuditLogListParamsOperationReadTeamAccessPolicies                 AuditLogListParamsOperation = "read_team_access_policies"
	AuditLogListParamsOperationCreateTeam                             AuditLogListParamsOperation = "create_team"
	AuditLogListParamsOperationUpdateTeam                             AuditLogListParamsOperation = "update_team"
	AuditLogListParamsOperationDeleteTeam                             AuditLogListParamsOperation = "delete_team"
	AuditLogListParamsOperationAddTeamMembers                         AuditLogListParamsOperation = "add_team_members"
	AuditLogListParamsOperationAttachTeamAccessPolicy                 AuditLogListParamsOperation = "attach_team_access_policy"
	AuditLogListParamsOperationDetachTeamAccessPolicy                 AuditLogListParamsOperation = "detach_team_access_policy"
	AuditLogListParamsOperationRemoveTeamMember                       AuditLogListParamsOperation = "remove_team_member"
	AuditLogListParamsOperationCreateTeamWorkspaceGrant               AuditLogListParamsOperation = "create_team_workspace_grant"
	AuditLogListParamsOperationUpdateTeamWorkspaceGrant               AuditLogListParamsOperation = "update_team_workspace_grant"
	AuditLogListParamsOperationDeleteTeamWorkspaceGrant               AuditLogListParamsOperation = "delete_team_workspace_grant"
	AuditLogListParamsOperationReadUserGroupAccessPolicies            AuditLogListParamsOperation = "read_user_group_access_policies"
	AuditLogListParamsOperationCreateUserGroup                        AuditLogListParamsOperation = "create_user_group"
	AuditLogListParamsOperationUpdateUserGroup                        AuditLogListParamsOperation = "update_user_group"
	AuditLogListParamsOperationDeleteUserGroup                        AuditLogListParamsOperation = "delete_user_group"
	AuditLogListParamsOperationAddUserGroupMembers                    AuditLogListParamsOperation = "add_user_group_members"
	AuditLogListParamsOperationAttachUserGroupAccessPolicy            AuditLogListParamsOperation = "attach_user_group_access_policy"
	AuditLogListParamsOperationDetachUserGroupAccessPolicy            AuditLogListParamsOperation = "detach_user_group_access_policy"
	AuditLogListParamsOperationRemoveUserGroupMember                  AuditLogListParamsOperation = "remove_user_group_member"
	AuditLogListParamsOperationCreateUserGroupWorkspaceGrant          AuditLogListParamsOperation = "create_user_group_workspace_grant"
	AuditLogListParamsOperationUpdateUserGroupWorkspaceGrant          AuditLogListParamsOperation = "update_user_group_workspace_grant"
	AuditLogListParamsOperationDeleteUserGroupWorkspaceGrant          AuditLogListParamsOperation = "delete_user_group_workspace_grant"
	AuditLogListParamsOperationCreateScimToken                        AuditLogListParamsOperation = "create_scim_token"
	AuditLogListParamsOperationUpdateScimToken                        AuditLogListParamsOperation = "update_scim_token"
	AuditLogListParamsOperationDeleteScimToken                        AuditLogListParamsOperation = "delete_scim_token"
	AuditLogListParamsOperationCreateScimUser                         AuditLogListParamsOperation = "create_scim_user"
	AuditLogListParamsOperationUpdateScimUser                         AuditLogListParamsOperation = "update_scim_user"
	AuditLogListParamsOperationDeleteScimUser                         AuditLogListParamsOperation = "delete_scim_user"
	AuditLogListParamsOperationCreateScimGroup                        AuditLogListParamsOperation = "create_scim_group"
	AuditLogListParamsOperationUpdateScimGroup                        AuditLogListParamsOperation = "update_scim_group"
	AuditLogListParamsOperationDeleteScimGroup                        AuditLogListParamsOperation = "delete_scim_group"
	AuditLogListParamsOperationCreatePromptCanvasQuickAction          AuditLogListParamsOperation = "create_prompt_canvas_quick_action"
	AuditLogListParamsOperationUpdatePromptCanvasQuickAction          AuditLogListParamsOperation = "update_prompt_canvas_quick_action"
	AuditLogListParamsOperationDeletePromptCanvasQuickAction          AuditLogListParamsOperation = "delete_prompt_canvas_quick_action"
	AuditLogListParamsOperationCreateFleetUsageLimit                  AuditLogListParamsOperation = "create_fleet_usage_limit"
	AuditLogListParamsOperationUpdateFleetUsageLimit                  AuditLogListParamsOperation = "update_fleet_usage_limit"
	AuditLogListParamsOperationDeleteFleetUsageLimit                  AuditLogListParamsOperation = "delete_fleet_usage_limit"
	AuditLogListParamsOperationUpdateCredential                       AuditLogListParamsOperation = "update_credential"
	AuditLogListParamsOperationDeleteCredential                       AuditLogListParamsOperation = "delete_credential"
	AuditLogListParamsOperationCreateExperimentViewOverride           AuditLogListParamsOperation = "create_experiment_view_override"
	AuditLogListParamsOperationUpdateExperimentViewOverride           AuditLogListParamsOperation = "update_experiment_view_override"
	AuditLogListParamsOperationDeleteExperimentViewOverride           AuditLogListParamsOperation = "delete_experiment_view_override"
	AuditLogListParamsOperationCreateAlertRule                        AuditLogListParamsOperation = "create_alert_rule"
	AuditLogListParamsOperationUpdateAlertRule                        AuditLogListParamsOperation = "update_alert_rule"
	AuditLogListParamsOperationDeleteAlertRule                        AuditLogListParamsOperation = "delete_alert_rule"
	AuditLogListParamsOperationTestAlertRule                          AuditLogListParamsOperation = "test_alert_rule"
	AuditLogListParamsOperationCreateForgeConfiguration               AuditLogListParamsOperation = "create_forge_configuration"
	AuditLogListParamsOperationUpdateForgeConfiguration               AuditLogListParamsOperation = "update_forge_configuration"
	AuditLogListParamsOperationDeleteForgeConfiguration               AuditLogListParamsOperation = "delete_forge_configuration"
	AuditLogListParamsOperationTriggerForgeConfiguration              AuditLogListParamsOperation = "trigger_forge_configuration"
	AuditLogListParamsOperationAddAnnotationQueueReviewer             AuditLogListParamsOperation = "add_annotation_queue_reviewer"
	AuditLogListParamsOperationRemoveAnnotationQueueReviewer          AuditLogListParamsOperation = "remove_annotation_queue_reviewer"
	AuditLogListParamsOperationGetAnnotationQueueReviewers            AuditLogListParamsOperation = "get_annotation_queue_reviewers"
	AuditLogListParamsOperationCreateCustomView                       AuditLogListParamsOperation = "create_custom_view"
	AuditLogListParamsOperationUpdateCustomView                       AuditLogListParamsOperation = "update_custom_view"
	AuditLogListParamsOperationDeleteCustomView                       AuditLogListParamsOperation = "delete_custom_view"
	AuditLogListParamsOperationAddItemsToAnnotationQueue              AuditLogListParamsOperation = "add_items_to_annotation_queue"
	AuditLogListParamsOperationDeleteAnnotationQueueItem              AuditLogListParamsOperation = "delete_annotation_queue_item"
	AuditLogListParamsOperationUpdateAnnotationQueueItem              AuditLogListParamsOperation = "update_annotation_queue_item"
	AuditLogListParamsOperationSetAnnotationQueueItemFinal            AuditLogListParamsOperation = "set_annotation_queue_item_final"
	AuditLogListParamsOperationClearAnnotationQueueItemFinal          AuditLogListParamsOperation = "clear_annotation_queue_item_final"
	AuditLogListParamsOperationUpdateAnnotationQueueItemReview        AuditLogListParamsOperation = "update_annotation_queue_item_review"
	AuditLogListParamsOperationGetAnnotationQueueItemReviews          AuditLogListParamsOperation = "get_annotation_queue_item_reviews"
	AuditLogListParamsOperationGetAnnotationQueueItems                AuditLogListParamsOperation = "get_annotation_queue_items"
	AuditLogListParamsOperationSubmitNpsResponse                      AuditLogListParamsOperation = "submit_nps_response"
	AuditLogListParamsOperationSubmitProductFeedback                  AuditLogListParamsOperation = "submit_product_feedback"
	AuditLogListParamsOperationUpdateTraceFlightScore                 AuditLogListParamsOperation = "update_trace_flight_score"
	AuditLogListParamsOperationCreateResourceGrant                    AuditLogListParamsOperation = "create_resource_grant"
	AuditLogListParamsOperationUpdateResourceGrant                    AuditLogListParamsOperation = "update_resource_grant"
	AuditLogListParamsOperationDeleteResourceGrant                    AuditLogListParamsOperation = "delete_resource_grant"
	AuditLogListParamsOperationPromoteOrgResource                     AuditLogListParamsOperation = "promote_org_resource"
	AuditLogListParamsOperationListOrgResources                       AuditLogListParamsOperation = "list_org_resources"
	AuditLogListParamsOperationRemoveOrgResource                      AuditLogListParamsOperation = "remove_org_resource"
	AuditLogListParamsOperationCreateApprovalRule                     AuditLogListParamsOperation = "create_approval_rule"
	AuditLogListParamsOperationUpdateApprovalRule                     AuditLogListParamsOperation = "update_approval_rule"
	AuditLogListParamsOperationDeleteApprovalRule                     AuditLogListParamsOperation = "delete_approval_rule"
	AuditLogListParamsOperationDecideApprovalRequest                  AuditLogListParamsOperation = "decide_approval_request"
	AuditLogListParamsOperationCreateSnowflakeInstallation            AuditLogListParamsOperation = "create_snowflake_installation"
	AuditLogListParamsOperationDisableSnowflakeInstallation           AuditLogListParamsOperation = "disable_snowflake_installation"
	AuditLogListParamsOperationCreateMcpServer                        AuditLogListParamsOperation = "create_mcp_server"
	AuditLogListParamsOperationUpdateMcpServer                        AuditLogListParamsOperation = "update_mcp_server"
	AuditLogListParamsOperationDeleteMcpServer                        AuditLogListParamsOperation = "delete_mcp_server"
	AuditLogListParamsOperationRegisterMcpServerOAuth                 AuditLogListParamsOperation = "register_mcp_server_oauth"
	AuditLogListParamsOperationCreateMcpCredentialSession             AuditLogListParamsOperation = "create_mcp_credential_session"
	AuditLogListParamsOperationInvokeMcpServer                        AuditLogListParamsOperation = "invoke_mcp_server"
	AuditLogListParamsOperationInvokeMcpGateway                       AuditLogListParamsOperation = "invoke_mcp_gateway"
	AuditLogListParamsOperationCreateMcpGateway                       AuditLogListParamsOperation = "create_mcp_gateway"
	AuditLogListParamsOperationUpdateMcpGateway                       AuditLogListParamsOperation = "update_mcp_gateway"
	AuditLogListParamsOperationDeleteMcpGateway                       AuditLogListParamsOperation = "delete_mcp_gateway"
	AuditLogListParamsOperationRefreshMcpGatewayTools                 AuditLogListParamsOperation = "refresh_mcp_gateway_tools"
	AuditLogListParamsOperationUpdateMcpOidcConnection                AuditLogListParamsOperation = "update_mcp_oidc_connection"
	AuditLogListParamsOperationDeleteMcpOidcConnection                AuditLogListParamsOperation = "delete_mcp_oidc_connection"
	AuditLogListParamsOperationCreateMcpProfile                       AuditLogListParamsOperation = "create_mcp_profile"
	AuditLogListParamsOperationUpdateMcpProfile                       AuditLogListParamsOperation = "update_mcp_profile"
	AuditLogListParamsOperationDeleteMcpProfile                       AuditLogListParamsOperation = "delete_mcp_profile"
	AuditLogListParamsOperationCreateAgentPolicy                      AuditLogListParamsOperation = "create_agent_policy"
	AuditLogListParamsOperationUpdateAgentPolicy                      AuditLogListParamsOperation = "update_agent_policy"
	AuditLogListParamsOperationDeleteAgentPolicy                      AuditLogListParamsOperation = "delete_agent_policy"
	AuditLogListParamsOperationCreateCredential                       AuditLogListParamsOperation = "create_credential"
	AuditLogListParamsOperationReadCredentialSecret                   AuditLogListParamsOperation = "read_credential_secret"
	AuditLogListParamsOperationReadCredentialOauth2                   AuditLogListParamsOperation = "read_credential_oauth2"
	AuditLogListParamsOperationCreateOAuthProvider                    AuditLogListParamsOperation = "create_oauth_provider"
	AuditLogListParamsOperationUpdateOAuthProvider                    AuditLogListParamsOperation = "update_oauth_provider"
	AuditLogListParamsOperationDeleteOAuthProvider                    AuditLogListParamsOperation = "delete_oauth_provider"
	AuditLogListParamsOperationStartOAuthConnection                   AuditLogListParamsOperation = "start_oauth_connection"
	AuditLogListParamsOperationConfirmOAuthConnection                 AuditLogListParamsOperation = "confirm_oauth_connection"
	AuditLogListParamsOperationCompleteOAuthConnection                AuditLogListParamsOperation = "complete_oauth_connection"
	AuditLogListParamsOperationStartAgentAuthSecretInput              AuditLogListParamsOperation = "start_agent_auth_secret_input"
	AuditLogListParamsOperationCreateAgentAuthConnection              AuditLogListParamsOperation = "create_agent_auth_connection"
	AuditLogListParamsOperationUpdateAgentAuthConnection              AuditLogListParamsOperation = "update_agent_auth_connection"
	AuditLogListParamsOperationDeleteAgentAuthConnection              AuditLogListParamsOperation = "delete_agent_auth_connection"
	AuditLogListParamsOperationUpdateAgentAuthApp                     AuditLogListParamsOperation = "update_agent_auth_app"
	AuditLogListParamsOperationDeleteAgentAuthApp                     AuditLogListParamsOperation = "delete_agent_auth_app"
	AuditLogListParamsOperationCreateAgentAuthAppInstallation         AuditLogListParamsOperation = "create_agent_auth_app_installation"
	AuditLogListParamsOperationDeleteAgentAuthAppInstallation         AuditLogListParamsOperation = "delete_agent_auth_app_installation"
	AuditLogListParamsOperationCreateAgentAuthOidcIntegration         AuditLogListParamsOperation = "create_agent_auth_oidc_integration"
	AuditLogListParamsOperationUpdateAgentAuthOidcIntegration         AuditLogListParamsOperation = "update_agent_auth_oidc_integration"
	AuditLogListParamsOperationDeleteAgentAuthOidcIntegration         AuditLogListParamsOperation = "delete_agent_auth_oidc_integration"
	AuditLogListParamsOperationCreateAgentAuthOutboundIdentity        AuditLogListParamsOperation = "create_agent_auth_outbound_identity"
	AuditLogListParamsOperationUpdateAgentAuthOutboundIdentity        AuditLogListParamsOperation = "update_agent_auth_outbound_identity"
	AuditLogListParamsOperationDeleteAgentAuthOutboundIdentity        AuditLogListParamsOperation = "delete_agent_auth_outbound_identity"
	AuditLogListParamsOperationIssueAgentAuthOutboundIdentityToken    AuditLogListParamsOperation = "issue_agent_auth_outbound_identity_token"
	AuditLogListParamsOperationExchangeAgentAuthOutboundIdentityToken AuditLogListParamsOperation = "exchange_agent_auth_outbound_identity_token"
	AuditLogListParamsOperationUpdateAgentAuthSettings                AuditLogListParamsOperation = "update_agent_auth_settings"
	AuditLogListParamsOperationResolveAgentAuthAgent                  AuditLogListParamsOperation = "resolve_agent_auth_agent"
	AuditLogListParamsOperationLinkAgentAuthPrincipalIdentity         AuditLogListParamsOperation = "link_agent_auth_principal_identity"
	AuditLogListParamsOperationUnlinkAgentAuthPrincipalIdentity       AuditLogListParamsOperation = "unlink_agent_auth_principal_identity"
	AuditLogListParamsOperationCreateAgentAuthApp                     AuditLogListParamsOperation = "create_agent_auth_app"
	AuditLogListParamsOperationCreateDeploymentsGitHubRepository      AuditLogListParamsOperation = "create_deployments_github_repository"
	AuditLogListParamsOperationMintAgentAccessToken                   AuditLogListParamsOperation = "mint_agent_access_token"
	AuditLogListParamsOperationExchangeWorkloadToken                  AuditLogListParamsOperation = "exchange_workload_token"
	AuditLogListParamsOperationAccessResourceWithOversight            AuditLogListParamsOperation = "access_resource_with_oversight"
	AuditLogListParamsOperationCreateChannelSubscription              AuditLogListParamsOperation = "create_channel_subscription"
	AuditLogListParamsOperationDeleteChannelSubscription              AuditLogListParamsOperation = "delete_channel_subscription"
	AuditLogListParamsOperationCreateTool                             AuditLogListParamsOperation = "create_tool"
	AuditLogListParamsOperationUpdateTool                             AuditLogListParamsOperation = "update_tool"
	AuditLogListParamsOperationDeleteTool                             AuditLogListParamsOperation = "delete_tool"
	AuditLogListParamsOperationCreateConnection                       AuditLogListParamsOperation = "create_connection"
	AuditLogListParamsOperationUpdateConnection                       AuditLogListParamsOperation = "update_connection"
	AuditLogListParamsOperationDeleteConnection                       AuditLogListParamsOperation = "delete_connection"
	AuditLogListParamsOperationCreateMcpVendorSettings                AuditLogListParamsOperation = "create_mcp_vendor_settings"
	AuditLogListParamsOperationUpdateMcpVendorSettings                AuditLogListParamsOperation = "update_mcp_vendor_settings"
	AuditLogListParamsOperationDeleteMcpVendorSettings                AuditLogListParamsOperation = "delete_mcp_vendor_settings"
	AuditLogListParamsOperationCreateEvaluator                        AuditLogListParamsOperation = "create_evaluator"
	AuditLogListParamsOperationUpdateEvaluator                        AuditLogListParamsOperation = "update_evaluator"
	AuditLogListParamsOperationDeleteEvaluator                        AuditLogListParamsOperation = "delete_evaluator"
	AuditLogListParamsOperationBulkDeleteEvaluators                   AuditLogListParamsOperation = "bulk_delete_evaluators"
	AuditLogListParamsOperationTestEvaluator                          AuditLogListParamsOperation = "test_evaluator"
	AuditLogListParamsOperationUpsertFeatureDefaultModel              AuditLogListParamsOperation = "upsert_feature_default_model"
	AuditLogListParamsOperationDeleteFeatureDefaultModel              AuditLogListParamsOperation = "delete_feature_default_model"
	AuditLogListParamsOperationUpsertFeatureDisabledModel             AuditLogListParamsOperation = "upsert_feature_disabled_model"
	AuditLogListParamsOperationDeleteFeatureDisabledModel             AuditLogListParamsOperation = "delete_feature_disabled_model"
	AuditLogListParamsOperationCreateFleetWebhook                     AuditLogListParamsOperation = "create_fleet_webhook"
	AuditLogListParamsOperationUpdateFleetWebhook                     AuditLogListParamsOperation = "update_fleet_webhook"
	AuditLogListParamsOperationDeleteFleetWebhook                     AuditLogListParamsOperation = "delete_fleet_webhook"
	AuditLogListParamsOperationTestFleetWebhook                       AuditLogListParamsOperation = "test_fleet_webhook"
	AuditLogListParamsOperationCreateWebhookDestination               AuditLogListParamsOperation = "create_webhook_destination"
	AuditLogListParamsOperationUpdateWebhookDestination               AuditLogListParamsOperation = "update_webhook_destination"
	AuditLogListParamsOperationDeleteWebhookDestination               AuditLogListParamsOperation = "delete_webhook_destination"
	AuditLogListParamsOperationTestWebhookDestination                 AuditLogListParamsOperation = "test_webhook_destination"
	AuditLogListParamsOperationCreateCommit                           AuditLogListParamsOperation = "create_commit"
	AuditLogListParamsOperationCreateHubEnvironment                   AuditLogListParamsOperation = "create_hub_environment"
	AuditLogListParamsOperationUpdateHubEnvironment                   AuditLogListParamsOperation = "update_hub_environment"
	AuditLogListParamsOperationDeleteHubEnvironment                   AuditLogListParamsOperation = "delete_hub_environment"
	AuditLogListParamsOperationCreateDirectoryCommit                  AuditLogListParamsOperation = "create_directory_commit"
	AuditLogListParamsOperationDeleteDirectory                        AuditLogListParamsOperation = "delete_directory"
	AuditLogListParamsOperationCreateGatewayPolicy                    AuditLogListParamsOperation = "create_gateway_policy"
	AuditLogListParamsOperationUpdateGatewayPolicy                    AuditLogListParamsOperation = "update_gateway_policy"
	AuditLogListParamsOperationDeleteGatewayPolicy                    AuditLogListParamsOperation = "delete_gateway_policy"
	AuditLogListParamsOperationConnectGatewayVendorAdminKey           AuditLogListParamsOperation = "connect_gateway_vendor_admin_key"
	AuditLogListParamsOperationDisconnectGatewayVendorAdminKey        AuditLogListParamsOperation = "disconnect_gateway_vendor_admin_key"
	AuditLogListParamsOperationInvokeGateway                          AuditLogListParamsOperation = "invoke_gateway"
	AuditLogListParamsOperationPurchasePrepaidGatewayProviderCredits  AuditLogListParamsOperation = "purchase_prepaid_gateway_provider_credits"
	AuditLogListParamsOperationCreateSandboxProxyProfile              AuditLogListParamsOperation = "create_sandbox_proxy_profile"
	AuditLogListParamsOperationUpdateSandboxProxyProfile              AuditLogListParamsOperation = "update_sandbox_proxy_profile"
	AuditLogListParamsOperationDeleteSandboxProxyProfile              AuditLogListParamsOperation = "delete_sandbox_proxy_profile"
	AuditLogListParamsOperationCreateSandboxPolicy                    AuditLogListParamsOperation = "create_sandbox_policy"
	AuditLogListParamsOperationUpdateSandboxPolicy                    AuditLogListParamsOperation = "update_sandbox_policy"
	AuditLogListParamsOperationDeleteSandboxPolicy                    AuditLogListParamsOperation = "delete_sandbox_policy"
	AuditLogListParamsOperationCreateComputerEnvironment              AuditLogListParamsOperation = "create_computer_environment"
	AuditLogListParamsOperationUpdateComputerEnvironment              AuditLogListParamsOperation = "update_computer_environment"
	AuditLogListParamsOperationArchiveComputerEnvironment             AuditLogListParamsOperation = "archive_computer_environment"
	AuditLogListParamsOperationUpdateFleetFeedback                    AuditLogListParamsOperation = "update_fleet_feedback"
	AuditLogListParamsOperationDeleteFleetFeedback                    AuditLogListParamsOperation = "delete_fleet_feedback"
	AuditLogListParamsOperationTriggerFleetManagedToolsMigration      AuditLogListParamsOperation = "trigger_fleet_managed_tools_migration"
	AuditLogListParamsOperationListSandboxClaims                      AuditLogListParamsOperation = "list_sandbox_claims"
	AuditLogListParamsOperationGetSandboxClaim                        AuditLogListParamsOperation = "get_sandbox_claim"
	AuditLogListParamsOperationGetSandboxClaimStatus                  AuditLogListParamsOperation = "get_sandbox_claim_status"
	AuditLogListParamsOperationCreateSandboxClaim                     AuditLogListParamsOperation = "create_sandbox_claim"
	AuditLogListParamsOperationUpdateSandboxClaim                     AuditLogListParamsOperation = "update_sandbox_claim"
	AuditLogListParamsOperationDeleteSandboxClaim                     AuditLogListParamsOperation = "delete_sandbox_claim"
	AuditLogListParamsOperationBatchDeleteSandboxClaims               AuditLogListParamsOperation = "batch_delete_sandbox_claims"
	AuditLogListParamsOperationStartSandboxClaim                      AuditLogListParamsOperation = "start_sandbox_claim"
	AuditLogListParamsOperationStopSandboxClaim                       AuditLogListParamsOperation = "stop_sandbox_claim"
	AuditLogListParamsOperationGenerateSandboxServiceURL              AuditLogListParamsOperation = "generate_sandbox_service_url"
	AuditLogListParamsOperationGenerateSandboxDownloadURL             AuditLogListParamsOperation = "generate_sandbox_download_url"
	AuditLogListParamsOperationCaptureSandboxSnapshot                 AuditLogListParamsOperation = "capture_sandbox_snapshot"
	AuditLogListParamsOperationListSandboxSnapshots                   AuditLogListParamsOperation = "list_sandbox_snapshots"
	AuditLogListParamsOperationGetSandboxSnapshot                     AuditLogListParamsOperation = "get_sandbox_snapshot"
	AuditLogListParamsOperationCreateSandboxSnapshot                  AuditLogListParamsOperation = "create_sandbox_snapshot"
	AuditLogListParamsOperationTagSandboxSnapshot                     AuditLogListParamsOperation = "tag_sandbox_snapshot"
	AuditLogListParamsOperationDeleteSandboxSnapshot                  AuditLogListParamsOperation = "delete_sandbox_snapshot"
	AuditLogListParamsOperationListSandboxVolumes                     AuditLogListParamsOperation = "list_sandbox_volumes"
	AuditLogListParamsOperationGetSandboxVolume                       AuditLogListParamsOperation = "get_sandbox_volume"
	AuditLogListParamsOperationCreateSandboxVolume                    AuditLogListParamsOperation = "create_sandbox_volume"
	AuditLogListParamsOperationCloneSandboxVolume                     AuditLogListParamsOperation = "clone_sandbox_volume"
	AuditLogListParamsOperationUpdateSandboxVolume                    AuditLogListParamsOperation = "update_sandbox_volume"
	AuditLogListParamsOperationDeleteSandboxVolume                    AuditLogListParamsOperation = "delete_sandbox_volume"
	AuditLogListParamsOperationListSandboxRegistries                  AuditLogListParamsOperation = "list_sandbox_registries"
	AuditLogListParamsOperationGetSandboxRegistry                     AuditLogListParamsOperation = "get_sandbox_registry"
	AuditLogListParamsOperationCreateSandboxRegistry                  AuditLogListParamsOperation = "create_sandbox_registry"
	AuditLogListParamsOperationUpdateSandboxRegistry                  AuditLogListParamsOperation = "update_sandbox_registry"
	AuditLogListParamsOperationDeleteSandboxRegistry                  AuditLogListParamsOperation = "delete_sandbox_registry"
	AuditLogListParamsOperationListSandboxFunctions                   AuditLogListParamsOperation = "list_sandbox_functions"
	AuditLogListParamsOperationGetSandboxFunction                     AuditLogListParamsOperation = "get_sandbox_function"
	AuditLogListParamsOperationCreateSandboxFunction                  AuditLogListParamsOperation = "create_sandbox_function"
	AuditLogListParamsOperationUpdateSandboxFunction                  AuditLogListParamsOperation = "update_sandbox_function"
	AuditLogListParamsOperationDeploySandboxFunction                  AuditLogListParamsOperation = "deploy_sandbox_function"
	AuditLogListParamsOperationDeleteSandboxFunction                  AuditLogListParamsOperation = "delete_sandbox_function"
	AuditLogListParamsOperationGenerateSandboxFunctionToken           AuditLogListParamsOperation = "generate_sandbox_function_token"
	AuditLogListParamsOperationGetSandboxFunctionLogs                 AuditLogListParamsOperation = "get_sandbox_function_logs"
	AuditLogListParamsOperationActivateSandboxCluster                 AuditLogListParamsOperation = "activate_sandbox_cluster"
	AuditLogListParamsOperationCordonSandboxCluster                   AuditLogListParamsOperation = "cordon_sandbox_cluster"
	AuditLogListParamsOperationRetireSandboxCluster                   AuditLogListParamsOperation = "retire_sandbox_cluster"
	AuditLogListParamsOperationUpdateSandboxClusterVolumeUuid         AuditLogListParamsOperation = "update_sandbox_cluster_volume_uuid"
	AuditLogListParamsOperationUpdateSandboxRecreateRefusal           AuditLogListParamsOperation = "update_sandbox_recreate_refusal"
	AuditLogListParamsOperationMapSandboxWorkspaceCluster             AuditLogListParamsOperation = "map_sandbox_workspace_cluster"
	AuditLogListParamsOperationUnmapSandboxWorkspaceCluster           AuditLogListParamsOperation = "unmap_sandbox_workspace_cluster"
	AuditLogListParamsOperationRegisterSandboxCluster                 AuditLogListParamsOperation = "register_sandbox_cluster"
	AuditLogListParamsOperationRotateSandboxClusterSecret             AuditLogListParamsOperation = "rotate_sandbox_cluster_secret"
	AuditLogListParamsOperationFinishSandboxClusterRotation           AuditLogListParamsOperation = "finish_sandbox_cluster_rotation"
	AuditLogListParamsOperationSetSandboxClusterDefault               AuditLogListParamsOperation = "set_sandbox_cluster_default"
	AuditLogListParamsOperationForgetSandboxCluster                   AuditLogListParamsOperation = "forget_sandbox_cluster"
	AuditLogListParamsOperationCreateDataPlane                        AuditLogListParamsOperation = "create_data_plane"
	AuditLogListParamsOperationDeleteDataPlane                        AuditLogListParamsOperation = "delete_data_plane"
	AuditLogListParamsOperationUpdateDataPlane                        AuditLogListParamsOperation = "update_data_plane"
	AuditLogListParamsOperationCreateAnnotationQueue                  AuditLogListParamsOperation = "create_annotation_queue"
	AuditLogListParamsOperationPopulateAnnotationQueue                AuditLogListParamsOperation = "populate_annotation_queue"
	AuditLogListParamsOperationDeleteAnnotationQueue                  AuditLogListParamsOperation = "delete_annotation_queue"
	AuditLogListParamsOperationDeleteAnnotationQueues                 AuditLogListParamsOperation = "delete_annotation_queues"
	AuditLogListParamsOperationUpdateAnnotationQueue                  AuditLogListParamsOperation = "update_annotation_queue"
	AuditLogListParamsOperationAddRunsToAnnotationQueue               AuditLogListParamsOperation = "add_runs_to_annotation_queue"
	AuditLogListParamsOperationExportAnnotationQueue                  AuditLogListParamsOperation = "export_annotation_queue"
	AuditLogListParamsOperationUpdateAnnotationQueueRun               AuditLogListParamsOperation = "update_annotation_queue_run"
	AuditLogListParamsOperationDeleteAnnotationQueueRun               AuditLogListParamsOperation = "delete_annotation_queue_run"
	AuditLogListParamsOperationDeleteAnnotationQueueRuns              AuditLogListParamsOperation = "delete_annotation_queue_runs"
	AuditLogListParamsOperationCreateAnnotationQueueRunStatus         AuditLogListParamsOperation = "create_annotation_queue_run_status"
	AuditLogListParamsOperationCreateAnnotationQueueItemStatus        AuditLogListParamsOperation = "create_annotation_queue_item_status"
	AuditLogListParamsOperationLogin                                  AuditLogListParamsOperation = "login"
	AuditLogListParamsOperationSendSSOEmailConfirmation               AuditLogListParamsOperation = "send_sso_email_confirmation"
	AuditLogListParamsOperationConfirmSSOUserEmail                    AuditLogListParamsOperation = "confirm_sso_user_email"
	AuditLogListParamsOperationProvisionSSOUser                       AuditLogListParamsOperation = "provision_sso_user"
	AuditLogListParamsOperationExecuteCustomCode                      AuditLogListParamsOperation = "execute_custom_code"
	AuditLogListParamsOperationGenerateDataset                        AuditLogListParamsOperation = "generate_dataset"
	AuditLogListParamsOperationEvaluateExperiment                     AuditLogListParamsOperation = "evaluate_experiment"
	AuditLogListParamsOperationCreateFeedback                         AuditLogListParamsOperation = "create_feedback"
	AuditLogListParamsOperationCreateFeedbackFormula                  AuditLogListParamsOperation = "create_feedback_formula"
	AuditLogListParamsOperationUpdateFeedbackFormula                  AuditLogListParamsOperation = "update_feedback_formula"
	AuditLogListParamsOperationDeleteFeedbackFormula                  AuditLogListParamsOperation = "delete_feedback_formula"
	AuditLogListParamsOperationCreateFeedbackConfig                   AuditLogListParamsOperation = "create_feedback_config"
	AuditLogListParamsOperationUpdateFeedbackConfig                   AuditLogListParamsOperation = "update_feedback_config"
	AuditLogListParamsOperationDeleteFeedbackConfig                   AuditLogListParamsOperation = "delete_feedback_config"
	AuditLogListParamsOperationInvalidateMcpToolsCache                AuditLogListParamsOperation = "invalidate_mcp_tools_cache"
	AuditLogListParamsOperationMcpProxy                               AuditLogListParamsOperation = "mcp_proxy"
	AuditLogListParamsOperationCreateOnboardingState                  AuditLogListParamsOperation = "create_onboarding_state"
	AuditLogListParamsOperationUpdateOnboardingState                  AuditLogListParamsOperation = "update_onboarding_state"
	AuditLogListParamsOperationCreateOrganization                     AuditLogListParamsOperation = "create_organization"
	AuditLogListParamsOperationDeleteOrganization                     AuditLogListParamsOperation = "delete_organization"
	AuditLogListParamsOperationDeletePendingOrganizationInvite        AuditLogListParamsOperation = "delete_pending_organization_invite"
	AuditLogListParamsOperationClaimPendingOrganizationInvite         AuditLogListParamsOperation = "claim_pending_organization_invite"
	AuditLogListParamsOperationCreatePlaygroundSettings               AuditLogListParamsOperation = "create_playground_settings"
	AuditLogListParamsOperationUpdatePlaygroundSettings               AuditLogListParamsOperation = "update_playground_settings"
	AuditLogListParamsOperationDeletePlaygroundSettings               AuditLogListParamsOperation = "delete_playground_settings"
	AuditLogListParamsOperationCreateServiceAccount                   AuditLogListParamsOperation = "create_service_account"
	AuditLogListParamsOperationUpdateServiceAccount                   AuditLogListParamsOperation = "update_service_account"
	AuditLogListParamsOperationDeleteServiceAccount                   AuditLogListParamsOperation = "delete_service_account"
	AuditLogListParamsOperationCreateTenant                           AuditLogListParamsOperation = "create_tenant"
	AuditLogListParamsOperationCreateFilterView                       AuditLogListParamsOperation = "create_filter_view"
	AuditLogListParamsOperationUpdateFilterView                       AuditLogListParamsOperation = "update_filter_view"
	AuditLogListParamsOperationRenameFilterView                       AuditLogListParamsOperation = "rename_filter_view"
	AuditLogListParamsOperationDeleteFilterView                       AuditLogListParamsOperation = "delete_filter_view"
	AuditLogListParamsOperationCreateRedactionRule                    AuditLogListParamsOperation = "create_redaction_rule"
	AuditLogListParamsOperationUpdateRedactionRule                    AuditLogListParamsOperation = "update_redaction_rule"
	AuditLogListParamsOperationDeleteRedactionRule                    AuditLogListParamsOperation = "delete_redaction_rule"
	AuditLogListParamsOperationUpdateRedactionSettings                AuditLogListParamsOperation = "update_redaction_settings"
	AuditLogListParamsOperationCreateInsightsJob                      AuditLogListParamsOperation = "create_insights_job"
	AuditLogListParamsOperationCreateInsightsJobConfig                AuditLogListParamsOperation = "create_insights_job_config"
	AuditLogListParamsOperationUpdateInsightsJobConfig                AuditLogListParamsOperation = "update_insights_job_config"
	AuditLogListParamsOperationDeleteInsightsJobConfig                AuditLogListParamsOperation = "delete_insights_job_config"
	AuditLogListParamsOperationUpdateInsightsJob                      AuditLogListParamsOperation = "update_insights_job"
	AuditLogListParamsOperationDeleteInsightsJob                      AuditLogListParamsOperation = "delete_insights_job"
	AuditLogListParamsOperationReadCharts                             AuditLogListParamsOperation = "read_charts"
	AuditLogListParamsOperationReadChartPreview                       AuditLogListParamsOperation = "read_chart_preview"
	AuditLogListParamsOperationReadChart                              AuditLogListParamsOperation = "read_chart"
	AuditLogListParamsOperationReadChartSection                       AuditLogListParamsOperation = "read_chart_section"
	AuditLogListParamsOperationValidateExample                        AuditLogListParamsOperation = "validate_example"
	AuditLogListParamsOperationValidateExamples                       AuditLogListParamsOperation = "validate_examples"
	AuditLogListParamsOperationReadSharedDelta                        AuditLogListParamsOperation = "read_shared_delta"
	AuditLogListParamsOperationReadSharedDeltaStream                  AuditLogListParamsOperation = "read_shared_delta_stream"
	AuditLogListParamsOperationGenerateSharedDatasetQuery             AuditLogListParamsOperation = "generate_shared_dataset_query"
	AuditLogListParamsOperationGenerateRunsQuery                      AuditLogListParamsOperation = "generate_runs_query"
	AuditLogListParamsOperationReadTracingDashboard                   AuditLogListParamsOperation = "read_tracing_dashboard"
	AuditLogListParamsOperationGenerateInsightsJobConfig              AuditLogListParamsOperation = "generate_insights_job_config"
	AuditLogListParamsOperationReadDatasetDelta                       AuditLogListParamsOperation = "read_dataset_delta"
	AuditLogListParamsOperationDeletePendingWorkspaceInvite           AuditLogListParamsOperation = "delete_pending_workspace_invite"
	AuditLogListParamsOperationClaimPendingWorkspaceInvite            AuditLogListParamsOperation = "claim_pending_workspace_invite"
	AuditLogListParamsOperationListAnnotationQueues                   AuditLogListParamsOperation = "list_annotation_queues"
	AuditLogListParamsOperationGetAnnotationQueue                     AuditLogListParamsOperation = "get_annotation_queue"
	AuditLogListParamsOperationGetAnnotationQueueRuns                 AuditLogListParamsOperation = "get_annotation_queue_runs"
	AuditLogListParamsOperationGetAnnotationQueueRun                  AuditLogListParamsOperation = "get_annotation_queue_run"
	AuditLogListParamsOperationGetAnnotationQueuesForRun              AuditLogListParamsOperation = "get_annotation_queues_for_run"
	AuditLogListParamsOperationGetAnnotationQueueSize                 AuditLogListParamsOperation = "get_annotation_queue_size"
	AuditLogListParamsOperationGetAnnotationQueueArchivedSize         AuditLogListParamsOperation = "get_annotation_queue_archived_size"
	AuditLogListParamsOperationGetAnnotationQueueTotalSize            AuditLogListParamsOperation = "get_annotation_queue_total_size"
	AuditLogListParamsOperationResolveAnnotationQueueRun              AuditLogListParamsOperation = "resolve_annotation_queue_run"
	AuditLogListParamsOperationGetAuditLogs                           AuditLogListParamsOperation = "get_audit_logs"
	AuditLogListParamsOperationGetSSOSettings                         AuditLogListParamsOperation = "get_sso_settings"
	AuditLogListParamsOperationListBulkExports                        AuditLogListParamsOperation = "list_bulk_exports"
	AuditLogListParamsOperationListBulkExportDestinations             AuditLogListParamsOperation = "list_bulk_export_destinations"
	AuditLogListParamsOperationGetBulkExport                          AuditLogListParamsOperation = "get_bulk_export"
	AuditLogListParamsOperationGetBulkExportRuns                      AuditLogListParamsOperation = "get_bulk_export_runs"
	AuditLogListParamsOperationGetBulkExportRun                       AuditLogListParamsOperation = "get_bulk_export_run"
	AuditLogListParamsOperationGetBulkExportRunsFiltered              AuditLogListParamsOperation = "get_bulk_export_runs_filtered"
	AuditLogListParamsOperationListChartSections                      AuditLogListParamsOperation = "list_chart_sections"
	AuditLogListParamsOperationGetDatasetVersions                     AuditLogListParamsOperation = "get_dataset_versions"
	AuditLogListParamsOperationDiffDatasetVersions                    AuditLogListParamsOperation = "diff_dataset_versions"
	AuditLogListParamsOperationGetDatasetVersion                      AuditLogListParamsOperation = "get_dataset_version"
	AuditLogListParamsOperationReadDatasetShareState                  AuditLogListParamsOperation = "read_dataset_share_state"
	AuditLogListParamsOperationCountExamples                          AuditLogListParamsOperation = "count_examples"
	AuditLogListParamsOperationListFeedbackFormulas                   AuditLogListParamsOperation = "list_feedback_formulas"
	AuditLogListParamsOperationGetFeedbackFormula                     AuditLogListParamsOperation = "get_feedback_formula"
	AuditLogListParamsOperationListFeedbackConfigs                    AuditLogListParamsOperation = "list_feedback_configs"
	AuditLogListParamsOperationGetMcpTools                            AuditLogListParamsOperation = "get_mcp_tools"
	AuditLogListParamsOperationMcpProxyGet                            AuditLogListParamsOperation = "mcp_proxy_get"
	AuditLogListParamsOperationGetOnboardingState                     AuditLogListParamsOperation = "get_onboarding_state"
	AuditLogListParamsOperationReadModelPriceMap                      AuditLogListParamsOperation = "read_model_price_map"
	AuditLogListParamsOperationListOrganizations                      AuditLogListParamsOperation = "list_organizations"
	AuditLogListParamsOperationGetOrganizationInfo                    AuditLogListParamsOperation = "get_organization_info"
	AuditLogListParamsOperationGetOrganizationBillingInfo             AuditLogListParamsOperation = "get_organization_billing_info"
	AuditLogListParamsOperationGetOrgDashboard                        AuditLogListParamsOperation = "get_org_dashboard"
	AuditLogListParamsOperationGetCompanyInfo                         AuditLogListParamsOperation = "get_company_info"
	AuditLogListParamsOperationListOrganizationRoles                  AuditLogListParamsOperation = "list_organization_roles"
	AuditLogListParamsOperationListPermissions                        AuditLogListParamsOperation = "list_permissions"
	AuditLogListParamsOperationListPendingOrganizationInvites         AuditLogListParamsOperation = "list_pending_organization_invites"
	AuditLogListParamsOperationListOrgMembers                         AuditLogListParamsOperation = "list_org_members"
	AuditLogListParamsOperationGetOrgUsage                            AuditLogListParamsOperation = "get_org_usage"
	AuditLogListParamsOperationGetGranularUsageTraces                 AuditLogListParamsOperation = "get_granular_usage_traces"
	AuditLogListParamsOperationExportGranularUsageTracesCsv           AuditLogListParamsOperation = "export_granular_usage_traces_csv"
	AuditLogListParamsOperationGetGranularUsageDeployments            AuditLogListParamsOperation = "get_granular_usage_deployments"
	AuditLogListParamsOperationExportGranularUsageDeploymentsCsv      AuditLogListParamsOperation = "export_granular_usage_deployments_csv"
	AuditLogListParamsOperationExportUsageBackfillCsv                 AuditLogListParamsOperation = "export_usage_backfill_csv"
	AuditLogListParamsOperationGetLoginMethods                        AuditLogListParamsOperation = "get_login_methods"
	AuditLogListParamsOperationGetSSOSettingsCurrent                  AuditLogListParamsOperation = "get_sso_settings_current"
	AuditLogListParamsOperationListOrgServiceKeys                     AuditLogListParamsOperation = "list_org_service_keys"
	AuditLogListParamsOperationListOrgPersonalAccessTokens            AuditLogListParamsOperation = "list_org_personal_access_tokens"
	AuditLogListParamsOperationListAllOrgPersonalAccessTokens         AuditLogListParamsOperation = "list_all_org_personal_access_tokens"
	AuditLogListParamsOperationListServiceAccounts                    AuditLogListParamsOperation = "list_service_accounts"
	AuditLogListParamsOperationGetServiceAccount                      AuditLogListParamsOperation = "get_service_account"
	AuditLogListParamsOperationListFilterViews                        AuditLogListParamsOperation = "list_filter_views"
	AuditLogListParamsOperationGetFilterView                          AuditLogListParamsOperation = "get_filter_view"
	AuditLogListParamsOperationListInsightsJobs                       AuditLogListParamsOperation = "list_insights_jobs"
	AuditLogListParamsOperationListInsightsJobConfigs                 AuditLogListParamsOperation = "list_insights_job_configs"
	AuditLogListParamsOperationGetInsightsJob                         AuditLogListParamsOperation = "get_insights_job"
	AuditLogListParamsOperationGetInsightsJobRuns                     AuditLogListParamsOperation = "get_insights_job_runs"
	AuditLogListParamsOperationGetRunCluster                          AuditLogListParamsOperation = "get_run_cluster"
	AuditLogListParamsOperationGetUsageLimits                         AuditLogListParamsOperation = "get_usage_limits"
	AuditLogListParamsOperationGetOrgUsageLimits                      AuditLogListParamsOperation = "get_org_usage_limits"
	AuditLogListParamsOperationListWorkspaces                         AuditLogListParamsOperation = "list_workspaces"
	AuditLogListParamsOperationListPendingWorkspaceInvites            AuditLogListParamsOperation = "list_pending_workspace_invites"
	AuditLogListParamsOperationGetWorkspaceStats                      AuditLogListParamsOperation = "get_workspace_stats"
	AuditLogListParamsOperationListWorkspaceMembers                   AuditLogListParamsOperation = "list_workspace_members"
	AuditLogListParamsOperationGetSharedTokens                        AuditLogListParamsOperation = "get_shared_tokens"
	AuditLogListParamsOperationGetWorkspaceUsageLimitsInfo            AuditLogListParamsOperation = "get_workspace_usage_limits_info"
	AuditLogListParamsOperationListTagKeys                            AuditLogListParamsOperation = "list_tag_keys"
	AuditLogListParamsOperationGetTagKey                              AuditLogListParamsOperation = "get_tag_key"
	AuditLogListParamsOperationListTagValues                          AuditLogListParamsOperation = "list_tag_values"
	AuditLogListParamsOperationGetTagValue                            AuditLogListParamsOperation = "get_tag_value"
	AuditLogListParamsOperationListTags                               AuditLogListParamsOperation = "list_tags"
	AuditLogListParamsOperationListTagsForResource                    AuditLogListParamsOperation = "list_tags_for_resource"
	AuditLogListParamsOperationListTaggings                           AuditLogListParamsOperation = "list_taggings"
	AuditLogListParamsOperationGetSharedExamplesCount                 AuditLogListParamsOperation = "get_shared_examples_count"
	AuditLogListParamsOperationListDatasets                           AuditLogListParamsOperation = "list_datasets"
	AuditLogListParamsOperationListDatasetVersions                    AuditLogListParamsOperation = "list_dataset_versions"
	AuditLogListParamsOperationListExamples                           AuditLogListParamsOperation = "list_examples"
	AuditLogListParamsOperationGetExample                             AuditLogListParamsOperation = "get_example"
	AuditLogListParamsOperationGetExperimentViewOverrides             AuditLogListParamsOperation = "get_experiment_view_overrides"
	AuditLogListParamsOperationGetExperimentViewOverride              AuditLogListParamsOperation = "get_experiment_view_override"
	AuditLogListParamsOperationGetDatasetComparisonView               AuditLogListParamsOperation = "get_dataset_comparison_view"
	AuditLogListParamsOperationStreamDatasetComparisonView            AuditLogListParamsOperation = "stream_dataset_comparison_view"
	AuditLogListParamsOperationStreamFeedbackDelta                    AuditLogListParamsOperation = "stream_feedback_delta"
	AuditLogListParamsOperationReadComparativeExperiments             AuditLogListParamsOperation = "read_comparative_experiments"
	AuditLogListParamsOperationStreamGroupedExperiments               AuditLogListParamsOperation = "stream_grouped_experiments"
	AuditLogListParamsOperationReadTracerSession                      AuditLogListParamsOperation = "read_tracer_session"
	AuditLogListParamsOperationGetRunURL                              AuditLogListParamsOperation = "get_run_url"
	AuditLogListParamsOperationQueryRun                               AuditLogListParamsOperation = "query_run"
	AuditLogListParamsOperationQueryRuns                              AuditLogListParamsOperation = "query_runs"
	AuditLogListParamsOperationBatchQueryRuns                         AuditLogListParamsOperation = "batch_query_runs"
	AuditLogListParamsOperationQueryTrace                             AuditLogListParamsOperation = "query_trace"
	AuditLogListParamsOperationQueryTraces                            AuditLogListParamsOperation = "query_traces"
	AuditLogListParamsOperationQueryTraceMessages                     AuditLogListParamsOperation = "query_trace_messages"
	AuditLogListParamsOperationBatchQueryTraceMessages                AuditLogListParamsOperation = "batch_query_trace_messages"
	AuditLogListParamsOperationQueryThreadMessages                    AuditLogListParamsOperation = "query_thread_messages"
	AuditLogListParamsOperationQuerySingleThreadStats                 AuditLogListParamsOperation = "query_single_thread_stats"
	AuditLogListParamsOperationQueryThreadStats                       AuditLogListParamsOperation = "query_thread_stats"
	AuditLogListParamsOperationQueryThreadTraces                      AuditLogListParamsOperation = "query_thread_traces"
	AuditLogListParamsOperationQueryThreads                           AuditLogListParamsOperation = "query_threads"
	AuditLogListParamsOperationListGitHubThreadOutcomes               AuditLogListParamsOperation = "list_github_thread_outcomes"
	AuditLogListParamsOperationQueryGitHubThreadOutcomes              AuditLogListParamsOperation = "query_github_thread_outcomes"
	AuditLogListParamsOperationListPairwiseQueues                     AuditLogListParamsOperation = "list_pairwise_queues"
	AuditLogListParamsOperationGetPairwiseQueue                       AuditLogListParamsOperation = "get_pairwise_queue"
	AuditLogListParamsOperationListPairwiseEntries                    AuditLogListParamsOperation = "list_pairwise_entries"
	AuditLogListParamsOperationReadRun                                AuditLogListParamsOperation = "read_run"
	AuditLogListParamsOperationReadRuns                               AuditLogListParamsOperation = "read_runs"
	AuditLogListParamsOperationReadExample                            AuditLogListParamsOperation = "read_example"
	AuditLogListParamsOperationReadExamples                           AuditLogListParamsOperation = "read_examples"
	AuditLogListParamsOperationReadFeedback                           AuditLogListParamsOperation = "read_feedback"
	AuditLogListParamsOperationReadFeedbacks                          AuditLogListParamsOperation = "read_feedbacks"
	AuditLogListParamsOperationCreateLicenseShareLink                 AuditLogListParamsOperation = "create_license_share_link"
	AuditLogListParamsOperationCreateProvisionedSaasOrg               AuditLogListParamsOperation = "create_provisioned_saas_org"
	AuditLogListParamsOperationMintSelfHostedLicense                  AuditLogListParamsOperation = "mint_self_hosted_license"
	AuditLogListParamsOperationInviteProvisionedOrgMember             AuditLogListParamsOperation = "invite_provisioned_org_member"
	AuditLogListParamsOperationCreateSelfHostedCustomer               AuditLogListParamsOperation = "create_self_hosted_customer"
	AuditLogListParamsOperationUpdateSelfHostedCustomer               AuditLogListParamsOperation = "update_self_hosted_customer"
	AuditLogListParamsOperationUpdateSelfHostedLicense                AuditLogListParamsOperation = "update_self_hosted_license"
	AuditLogListParamsOperationGetSelfHostedCustomer                  AuditLogListParamsOperation = "get_self_hosted_customer"
	AuditLogListParamsOperationGetProvisionedSaasOrg                  AuditLogListParamsOperation = "get_provisioned_saas_org"
	AuditLogListParamsOperationUpdateProvisionedSaasOrg               AuditLogListParamsOperation = "update_provisioned_saas_org"
	AuditLogListParamsOperationGetEntitlements                        AuditLogListParamsOperation = "get_entitlements"
	AuditLogListParamsOperationUpdateEntitlements                     AuditLogListParamsOperation = "update_entitlements"
	AuditLogListParamsOperationDeleteEntitlements                     AuditLogListParamsOperation = "delete_entitlements"
	AuditLogListParamsOperationCreateOAuthClient                      AuditLogListParamsOperation = "create_oauth_client"
	AuditLogListParamsOperationUpdateOAuthClient                      AuditLogListParamsOperation = "update_oauth_client"
	AuditLogListParamsOperationDeleteOAuthClient                      AuditLogListParamsOperation = "delete_oauth_client"
	AuditLogListParamsOperationRotateOAuthClientSecret                AuditLogListParamsOperation = "rotate_oauth_client_secret"
	AuditLogListParamsOperationRevokeOAuthGrant                       AuditLogListParamsOperation = "revoke_oauth_grant"
	AuditLogListParamsOperationCreateCustomApp                        AuditLogListParamsOperation = "create_custom_app"
	AuditLogListParamsOperationListCustomApps                         AuditLogListParamsOperation = "list_custom_apps"
	AuditLogListParamsOperationUpdateCustomApp                        AuditLogListParamsOperation = "update_custom_app"
	AuditLogListParamsOperationDeleteCustomApp                        AuditLogListParamsOperation = "delete_custom_app"
	AuditLogListParamsOperationBulkDeleteCustomApps                   AuditLogListParamsOperation = "bulk_delete_custom_apps"
	AuditLogListParamsOperationUpdateCustomAppShare                   AuditLogListParamsOperation = "update_custom_app_share"
	AuditLogListParamsOperationUpdateCustomAppClaim                   AuditLogListParamsOperation = "update_custom_app_claim"
	AuditLogListParamsOperationDownloadCustomAppSource                AuditLogListParamsOperation = "download_custom_app_source"
	AuditLogListParamsOperationCreateCustomAppEditingCredential       AuditLogListParamsOperation = "create_custom_app_editing_credential"
	AuditLogListParamsOperationCreateCustomAppEditingSandbox          AuditLogListParamsOperation = "create_custom_app_editing_sandbox"
	AuditLogListParamsOperationDeleteCustomAppEditingSandbox          AuditLogListParamsOperation = "delete_custom_app_editing_sandbox"
	AuditLogListParamsOperationCreateTaskset                          AuditLogListParamsOperation = "create_taskset"
	AuditLogListParamsOperationUpdateTaskset                          AuditLogListParamsOperation = "update_taskset"
	AuditLogListParamsOperationDeleteTaskset                          AuditLogListParamsOperation = "delete_taskset"
	AuditLogListParamsOperationCreateTasksetVersion                   AuditLogListParamsOperation = "create_taskset_version"
	AuditLogListParamsOperationDownloadTasksetBundle                  AuditLogListParamsOperation = "download_taskset_bundle"
	AuditLogListParamsOperationCreateTasksetTask                      AuditLogListParamsOperation = "create_taskset_task"
	AuditLogListParamsOperationCreateTasksetTaskVersion               AuditLogListParamsOperation = "create_taskset_task_version"
	AuditLogListParamsOperationDeleteTasksetTask                      AuditLogListParamsOperation = "delete_taskset_task"
	AuditLogListParamsOperationGetTasksetTaskFileContent              AuditLogListParamsOperation = "get_taskset_task_file_content"
	AuditLogListParamsOperationCreateTasksetWorld                     AuditLogListParamsOperation = "create_taskset_world"
	AuditLogListParamsOperationCreateTasksetWorldVersion              AuditLogListParamsOperation = "create_taskset_world_version"
	AuditLogListParamsOperationGetTasksetWorldFileContent             AuditLogListParamsOperation = "get_taskset_world_file_content"
	AuditLogListParamsOperationCreateTasksetRun                       AuditLogListParamsOperation = "create_taskset_run"
	AuditLogListParamsOperationCancelTasksetRun                       AuditLogListParamsOperation = "cancel_taskset_run"
	AuditLogListParamsOperationUploadTasksetRunArtifacts              AuditLogListParamsOperation = "upload_taskset_run_artifacts"
	AuditLogListParamsOperationDownloadTasksetRunArtifacts            AuditLogListParamsOperation = "download_taskset_run_artifacts"
	AuditLogListParamsOperationCreateTasksetBuildReply                AuditLogListParamsOperation = "create_taskset_build_reply"
	AuditLogListParamsOperationCancelTasksetBuild                     AuditLogListParamsOperation = "cancel_taskset_build"
	AuditLogListParamsOperationResolveTasksetBuildFlag                AuditLogListParamsOperation = "resolve_taskset_build_flag"
	AuditLogListParamsOperationResolveTasksetBuildBlocker             AuditLogListParamsOperation = "resolve_taskset_build_blocker"
	AuditLogListParamsOperationCreateSimulation                       AuditLogListParamsOperation = "create_simulation"
	AuditLogListParamsOperationUpdateSimulation                       AuditLogListParamsOperation = "update_simulation"
	AuditLogListParamsOperationDeleteSimulation                       AuditLogListParamsOperation = "delete_simulation"
	AuditLogListParamsOperationGetSimulationFileContent               AuditLogListParamsOperation = "get_simulation_file_content"
	AuditLogListParamsOperationDownloadSimulationBundle               AuditLogListParamsOperation = "download_simulation_bundle"
	AuditLogListParamsOperationUploadSimulationWorld                  AuditLogListParamsOperation = "upload_simulation_world"
	AuditLogListParamsOperationUploadSimulationAgentServiceGraph      AuditLogListParamsOperation = "upload_simulation_agent_service_graph"
	AuditLogListParamsOperationUploadSimulationTask                   AuditLogListParamsOperation = "upload_simulation_task"
	AuditLogListParamsOperationDeleteSimulationTask                   AuditLogListParamsOperation = "delete_simulation_task"
	AuditLogListParamsOperationCreateSimulationVersion                AuditLogListParamsOperation = "create_simulation_version"
	AuditLogListParamsOperationCreateSimulationBuildReply             AuditLogListParamsOperation = "create_simulation_build_reply"
	AuditLogListParamsOperationCancelSimulationBuild                  AuditLogListParamsOperation = "cancel_simulation_build"
	AuditLogListParamsOperationResumeSimulationBuild                  AuditLogListParamsOperation = "resume_simulation_build"
	AuditLogListParamsOperationPublishSimulationVersion               AuditLogListParamsOperation = "publish_simulation_version"
	AuditLogListParamsOperationCreateSimulationRun                    AuditLogListParamsOperation = "create_simulation_run"
	AuditLogListParamsOperationUploadSimulationRunWorld               AuditLogListParamsOperation = "upload_simulation_run_world"
	AuditLogListParamsOperationUploadSimulationRunAgentServiceGraph   AuditLogListParamsOperation = "upload_simulation_run_agent_service_graph"
	AuditLogListParamsOperationUploadSimulationRunTask                AuditLogListParamsOperation = "upload_simulation_run_task"
	AuditLogListParamsOperationDeleteSimulationRunTask                AuditLogListParamsOperation = "delete_simulation_run_task"
	AuditLogListParamsOperationStartSimulationRun                     AuditLogListParamsOperation = "start_simulation_run"
	AuditLogListParamsOperationCancelSimulationRun                    AuditLogListParamsOperation = "cancel_simulation_run"
	AuditLogListParamsOperationDownloadSimulationRunBundle            AuditLogListParamsOperation = "download_simulation_run_bundle"
	AuditLogListParamsOperationUploadSimulationRunArtifacts           AuditLogListParamsOperation = "upload_simulation_run_artifacts"
	AuditLogListParamsOperationDownloadSimulationRunArtifacts         AuditLogListParamsOperation = "download_simulation_run_artifacts"
	AuditLogListParamsOperationCreateSimulationFlagOrBlocker          AuditLogListParamsOperation = "create_simulation_flag_or_blocker"
	AuditLogListParamsOperationResolveSimulationFlagOrBlocker         AuditLogListParamsOperation = "resolve_simulation_flag_or_blocker"
	AuditLogListParamsOperationCreateRedTeamTarget                    AuditLogListParamsOperation = "create_red_team_target"
	AuditLogListParamsOperationCreateRedTeamRun                       AuditLogListParamsOperation = "create_red_team_run"
	AuditLogListParamsOperationCancelRedTeamRun                       AuditLogListParamsOperation = "cancel_red_team_run"
	AuditLogListParamsOperationUpdateRedTeamTarget                    AuditLogListParamsOperation = "update_red_team_target"
	AuditLogListParamsOperationUpdateRedTeamIssue                     AuditLogListParamsOperation = "update_red_team_issue"
	AuditLogListParamsOperationTestRedTeamConnection                  AuditLogListParamsOperation = "test_red_team_connection"
	AuditLogListParamsOperationRefreshRedTeamDiscovery                AuditLogListParamsOperation = "refresh_red_team_discovery"
	AuditLogListParamsOperationTestOpGeneric                          AuditLogListParamsOperation = "test_op_generic"
)

func (r AuditLogListParamsOperation) IsKnown() bool {
	switch r {
	case AuditLogListParamsOperationCreateAPIKey, AuditLogListParamsOperationDeleteAPIKey, AuditLogListParamsOperationCreatePersonalAccessToken, AuditLogListParamsOperationDeletePersonalAccessToken, AuditLogListParamsOperationRevokePersonalAccessToken, AuditLogListParamsOperationReinstatePersonalAccessToken, AuditLogListParamsOperationCreateServiceKey, AuditLogListParamsOperationDeleteServiceKey, AuditLogListParamsOperationUpdateServiceKey, AuditLogListParamsOperationCreateRole, AuditLogListParamsOperationUpdateRole, AuditLogListParamsOperationDeleteRole, AuditLogListParamsOperationUpsertRoleRestriction, AuditLogListParamsOperationInviteUserToOrg, AuditLogListParamsOperationInviteUsersToOrgBatch, AuditLogListParamsOperationAddBasicAuthUsersToOrg, AuditLogListParamsOperationUpdateBasicAuthUser, AuditLogListParamsOperationDeleteOrgPendingMember, AuditLogListParamsOperationUpdateOrgPendingMember, AuditLogListParamsOperationDeleteOrgMember, AuditLogListParamsOperationUpdateOrgMember, AuditLogListParamsOperationCreateSSOSettings, AuditLogListParamsOperationUpdateSSOSettings, AuditLogListParamsOperationDeleteSSOSettings, AuditLogListParamsOperationUpdateDefaultSSOProvisionOrganization, AuditLogListParamsOperationUpdateLoginMethods, AuditLogListParamsOperationCreateOidcIntegration, AuditLogListParamsOperationUpdateOidcIntegration, AuditLogListParamsOperationDeleteOidcIntegration, AuditLogListParamsOperationCreateFederationRule, AuditLogListParamsOperationUpdateFederationRule, AuditLogListParamsOperationDeleteFederationRule, AuditLogListParamsOperationCreateOidcSSOSettings, AuditLogListParamsOperationUpdateOidcSSOSettings, AuditLogListParamsOperationDeleteOidcSSOSettings, AuditLogListParamsOperationDeleteOidcSSOLoginMethod, AuditLogListParamsOperationUpdateSSOLoginProtocol, AuditLogListParamsOperationUpdateOrganizationInfo, AuditLogListParamsOperationUpdateBusinessInfo, AuditLogListParamsOperationUpdatePaymentPlan, AuditLogListParamsOperationUpdatePaymentMethod, AuditLogListParamsOperationCreatePaymentSetupIntent, AuditLogListParamsOperationCreatePaymentCheckoutSession, AuditLogListParamsOperationConfirmPaymentCheckoutSession, AuditLogListParamsOperationCreatePaymentAccountLink, AuditLogListParamsOperationCreateWorkspace, AuditLogListParamsOperationUpdateWorkspace, AuditLogListParamsOperationDeleteWorkspace, AuditLogListParamsOperationAddMemberToWorkspace, AuditLogListParamsOperationAddMembersToWorkspaceBatch, AuditLogListParamsOperationDeleteWorkspaceMember, AuditLogListParamsOperationUpdateWorkspaceMember, AuditLogListParamsOperationDeleteWorkspacePendingMember, AuditLogListParamsOperationUpdateWorkspacePendingMember, AuditLogListParamsOperationReadWorkspaceEncryptedSecrets, AuditLogListParamsOperationReadWorkspaceSecrets, AuditLogListParamsOperationUpdateWorkspaceSecrets, AuditLogListParamsOperationDeleteWorkspaceSecret, AuditLogListParamsOperationUpsertWorkspaceSecret, AuditLogListParamsOperationReadOrgEncryptedSecrets, AuditLogListParamsOperationUpdateOrgSecrets, AuditLogListParamsOperationUnshareEntities, AuditLogListParamsOperationUpsertSlackAppConfiguration, AuditLogListParamsOperationDeleteSlackAppConfiguration, AuditLogListParamsOperationUpsertGitHubAppConfiguration, AuditLogListParamsOperationUpdateGitHubAppConfiguration, AuditLogListParamsOperationDeleteGitHubAppConfiguration, AuditLogListParamsOperationUpsertBuiltinOAuthApp, AuditLogListParamsOperationDeleteBuiltinOAuthApp, AuditLogListParamsOperationUpsertGitlabConnection, AuditLogListParamsOperationDeleteGitlabConnection, AuditLogListParamsOperationSetTenantHandle, AuditLogListParamsOperationCreateTagKey, AuditLogListParamsOperationUpdateTagKey, AuditLogListParamsOperationDeleteTagKey, AuditLogListParamsOperationCreateTagValue, AuditLogListParamsOperationUpdateTagValue, AuditLogListParamsOperationDeleteTagValue, AuditLogListParamsOperationCreateTagging, AuditLogListParamsOperationDeleteTagging, AuditLogListParamsOperationCreateAgent, AuditLogListParamsOperationCreateAgentEnvironment, AuditLogListParamsOperationUpdateAgent, AuditLogListParamsOperationDeleteAgent, AuditLogListParamsOperationCreateAgentRuntimeBinding, AuditLogListParamsOperationUpdateAgentRuntime, AuditLogListParamsOperationCreateAgentEnvironmentAPIKey, AuditLogListParamsOperationDeleteAgentEnvironmentAPIKey, AuditLogListParamsOperationCreateAgentFederatedLogin, AuditLogListParamsOperationDeleteAgentFederatedLogin, AuditLogListParamsOperationDisableAgentEnvironment, AuditLogListParamsOperationEnableAgentEnvironment, AuditLogListParamsOperationCreateTracerSession, AuditLogListParamsOperationUpdateTracerSession, AuditLogListParamsOperationDeleteTracerSession, AuditLogListParamsOperationDeleteTracerSessions, AuditLogListParamsOperationListRules, AuditLogListParamsOperationDeleteRuns, AuditLogListParamsOperationShareRun, AuditLogListParamsOperationUnshareRun, AuditLogListParamsOperationShareThread, AuditLogListParamsOperationUnshareThread, AuditLogListParamsOperationCreateDataset, AuditLogListParamsOperationCreateCsvDataset, AuditLogListParamsOperationCreateExperimentViaUpload, AuditLogListParamsOperationCreatePlaygroundExperiment, AuditLogListParamsOperationCreateComparativeExperiment, AuditLogListParamsOperationDeleteComparativeExperiment, AuditLogListParamsOperationDeleteDataset, AuditLogListParamsOperationDeleteDatasets, AuditLogListParamsOperationUpdateDataset, AuditLogListParamsOperationUpdateDatasetVersion, AuditLogListParamsOperationUpdateDatasetSplits, AuditLogListParamsOperationShareDataset, AuditLogListParamsOperationUnshareDataset, AuditLogListParamsOperationCloneDataset, AuditLogListParamsOperationDownloadDataset, AuditLogListParamsOperationCreateExample, AuditLogListParamsOperationCreateExamples, AuditLogListParamsOperationUpdateExample, AuditLogListParamsOperationUpdateExamples, AuditLogListParamsOperationUpdateExamplesMetadata, AuditLogListParamsOperationSyncExamples, AuditLogListParamsOperationDeleteExample, AuditLogListParamsOperationDeleteExamples, AuditLogListParamsOperationCreateBulkExport, AuditLogListParamsOperationCancelBulkExport, AuditLogListParamsOperationReadBulkExportDestination, AuditLogListParamsOperationCreateBulkExportDestination, AuditLogListParamsOperationUpdateBulkExportDestination, AuditLogListParamsOperationDeleteBulkExportDestination, AuditLogListParamsOperationUpdateTtlSettings, AuditLogListParamsOperationUpdateWorkspacePatAccessPolicy, AuditLogListParamsOperationUpdateUsageLimit, AuditLogListParamsOperationDeleteUsageLimit, AuditLogListParamsOperationCreateModelPriceMap, AuditLogListParamsOperationUpdateModelPriceMap, AuditLogListParamsOperationDeleteModelPriceMap, AuditLogListParamsOperationCreateChart, AuditLogListParamsOperationUpdateChart, AuditLogListParamsOperationDeleteChart, AuditLogListParamsOperationCreateChartSection, AuditLogListParamsOperationUpdateChartSection, AuditLogListParamsOperationDeleteChartSection, AuditLogListParamsOperationCloneChartSection, AuditLogListParamsOperationCreateOrgChart, AuditLogListParamsOperationUpdateOrgChart, AuditLogListParamsOperationDeleteOrgChart, AuditLogListParamsOperationCreateOrgChartSection, AuditLogListParamsOperationUpdateOrgChartSection, AuditLogListParamsOperationDeleteOrgChartSection, AuditLogListParamsOperationCreatePromptWebhook, AuditLogListParamsOperationUpdatePromptWebhook, AuditLogListParamsOperationDeletePromptWebhook, AuditLogListParamsOperationTestPromptWebhook, AuditLogListParamsOperationCreateDeployment, AuditLogListParamsOperationUpdateDeployment, AuditLogListParamsOperationDeleteDeployment, AuditLogListParamsOperationCancelDeploymentRuns, AuditLogListParamsOperationRunDeploymentOnBehalfOf, AuditLogListParamsOperationActOnDeploymentOnBehalfOf, AuditLogListParamsOperationUpdateDeploymentRunOnBehalfOf, AuditLogListParamsOperationCreateAccessPolicy, AuditLogListParamsOperationDeleteAccessPolicy, AuditLogListParamsOperationListAccessPolicies, AuditLogListParamsOperationReadAccessPolicy, AuditLogListParamsOperationUpdateAccessPolicy, AuditLogListParamsOperationAttachAccessPolicies, AuditLogListParamsOperationDetachAccessPolicies, AuditLogListParamsOperationReadRoleAccessPolicies, AuditLogListParamsOperationReadTeamAccessPolicies, AuditLogListParamsOperationCreateTeam, AuditLogListParamsOperationUpdateTeam, AuditLogListParamsOperationDeleteTeam, AuditLogListParamsOperationAddTeamMembers, AuditLogListParamsOperationAttachTeamAccessPolicy, AuditLogListParamsOperationDetachTeamAccessPolicy, AuditLogListParamsOperationRemoveTeamMember, AuditLogListParamsOperationCreateTeamWorkspaceGrant, AuditLogListParamsOperationUpdateTeamWorkspaceGrant, AuditLogListParamsOperationDeleteTeamWorkspaceGrant, AuditLogListParamsOperationReadUserGroupAccessPolicies, AuditLogListParamsOperationCreateUserGroup, AuditLogListParamsOperationUpdateUserGroup, AuditLogListParamsOperationDeleteUserGroup, AuditLogListParamsOperationAddUserGroupMembers, AuditLogListParamsOperationAttachUserGroupAccessPolicy, AuditLogListParamsOperationDetachUserGroupAccessPolicy, AuditLogListParamsOperationRemoveUserGroupMember, AuditLogListParamsOperationCreateUserGroupWorkspaceGrant, AuditLogListParamsOperationUpdateUserGroupWorkspaceGrant, AuditLogListParamsOperationDeleteUserGroupWorkspaceGrant, AuditLogListParamsOperationCreateScimToken, AuditLogListParamsOperationUpdateScimToken, AuditLogListParamsOperationDeleteScimToken, AuditLogListParamsOperationCreateScimUser, AuditLogListParamsOperationUpdateScimUser, AuditLogListParamsOperationDeleteScimUser, AuditLogListParamsOperationCreateScimGroup, AuditLogListParamsOperationUpdateScimGroup, AuditLogListParamsOperationDeleteScimGroup, AuditLogListParamsOperationCreatePromptCanvasQuickAction, AuditLogListParamsOperationUpdatePromptCanvasQuickAction, AuditLogListParamsOperationDeletePromptCanvasQuickAction, AuditLogListParamsOperationCreateFleetUsageLimit, AuditLogListParamsOperationUpdateFleetUsageLimit, AuditLogListParamsOperationDeleteFleetUsageLimit, AuditLogListParamsOperationUpdateCredential, AuditLogListParamsOperationDeleteCredential, AuditLogListParamsOperationCreateExperimentViewOverride, AuditLogListParamsOperationUpdateExperimentViewOverride, AuditLogListParamsOperationDeleteExperimentViewOverride, AuditLogListParamsOperationCreateAlertRule, AuditLogListParamsOperationUpdateAlertRule, AuditLogListParamsOperationDeleteAlertRule, AuditLogListParamsOperationTestAlertRule, AuditLogListParamsOperationCreateForgeConfiguration, AuditLogListParamsOperationUpdateForgeConfiguration, AuditLogListParamsOperationDeleteForgeConfiguration, AuditLogListParamsOperationTriggerForgeConfiguration, AuditLogListParamsOperationAddAnnotationQueueReviewer, AuditLogListParamsOperationRemoveAnnotationQueueReviewer, AuditLogListParamsOperationGetAnnotationQueueReviewers, AuditLogListParamsOperationCreateCustomView, AuditLogListParamsOperationUpdateCustomView, AuditLogListParamsOperationDeleteCustomView, AuditLogListParamsOperationAddItemsToAnnotationQueue, AuditLogListParamsOperationDeleteAnnotationQueueItem, AuditLogListParamsOperationUpdateAnnotationQueueItem, AuditLogListParamsOperationSetAnnotationQueueItemFinal, AuditLogListParamsOperationClearAnnotationQueueItemFinal, AuditLogListParamsOperationUpdateAnnotationQueueItemReview, AuditLogListParamsOperationGetAnnotationQueueItemReviews, AuditLogListParamsOperationGetAnnotationQueueItems, AuditLogListParamsOperationSubmitNpsResponse, AuditLogListParamsOperationSubmitProductFeedback, AuditLogListParamsOperationUpdateTraceFlightScore, AuditLogListParamsOperationCreateResourceGrant, AuditLogListParamsOperationUpdateResourceGrant, AuditLogListParamsOperationDeleteResourceGrant, AuditLogListParamsOperationPromoteOrgResource, AuditLogListParamsOperationListOrgResources, AuditLogListParamsOperationRemoveOrgResource, AuditLogListParamsOperationCreateApprovalRule, AuditLogListParamsOperationUpdateApprovalRule, AuditLogListParamsOperationDeleteApprovalRule, AuditLogListParamsOperationDecideApprovalRequest, AuditLogListParamsOperationCreateSnowflakeInstallation, AuditLogListParamsOperationDisableSnowflakeInstallation, AuditLogListParamsOperationCreateMcpServer, AuditLogListParamsOperationUpdateMcpServer, AuditLogListParamsOperationDeleteMcpServer, AuditLogListParamsOperationRegisterMcpServerOAuth, AuditLogListParamsOperationCreateMcpCredentialSession, AuditLogListParamsOperationInvokeMcpServer, AuditLogListParamsOperationInvokeMcpGateway, AuditLogListParamsOperationCreateMcpGateway, AuditLogListParamsOperationUpdateMcpGateway, AuditLogListParamsOperationDeleteMcpGateway, AuditLogListParamsOperationRefreshMcpGatewayTools, AuditLogListParamsOperationUpdateMcpOidcConnection, AuditLogListParamsOperationDeleteMcpOidcConnection, AuditLogListParamsOperationCreateMcpProfile, AuditLogListParamsOperationUpdateMcpProfile, AuditLogListParamsOperationDeleteMcpProfile, AuditLogListParamsOperationCreateAgentPolicy, AuditLogListParamsOperationUpdateAgentPolicy, AuditLogListParamsOperationDeleteAgentPolicy, AuditLogListParamsOperationCreateCredential, AuditLogListParamsOperationReadCredentialSecret, AuditLogListParamsOperationReadCredentialOauth2, AuditLogListParamsOperationCreateOAuthProvider, AuditLogListParamsOperationUpdateOAuthProvider, AuditLogListParamsOperationDeleteOAuthProvider, AuditLogListParamsOperationStartOAuthConnection, AuditLogListParamsOperationConfirmOAuthConnection, AuditLogListParamsOperationCompleteOAuthConnection, AuditLogListParamsOperationStartAgentAuthSecretInput, AuditLogListParamsOperationCreateAgentAuthConnection, AuditLogListParamsOperationUpdateAgentAuthConnection, AuditLogListParamsOperationDeleteAgentAuthConnection, AuditLogListParamsOperationUpdateAgentAuthApp, AuditLogListParamsOperationDeleteAgentAuthApp, AuditLogListParamsOperationCreateAgentAuthAppInstallation, AuditLogListParamsOperationDeleteAgentAuthAppInstallation, AuditLogListParamsOperationCreateAgentAuthOidcIntegration, AuditLogListParamsOperationUpdateAgentAuthOidcIntegration, AuditLogListParamsOperationDeleteAgentAuthOidcIntegration, AuditLogListParamsOperationCreateAgentAuthOutboundIdentity, AuditLogListParamsOperationUpdateAgentAuthOutboundIdentity, AuditLogListParamsOperationDeleteAgentAuthOutboundIdentity, AuditLogListParamsOperationIssueAgentAuthOutboundIdentityToken, AuditLogListParamsOperationExchangeAgentAuthOutboundIdentityToken, AuditLogListParamsOperationUpdateAgentAuthSettings, AuditLogListParamsOperationResolveAgentAuthAgent, AuditLogListParamsOperationLinkAgentAuthPrincipalIdentity, AuditLogListParamsOperationUnlinkAgentAuthPrincipalIdentity, AuditLogListParamsOperationCreateAgentAuthApp, AuditLogListParamsOperationCreateDeploymentsGitHubRepository, AuditLogListParamsOperationMintAgentAccessToken, AuditLogListParamsOperationExchangeWorkloadToken, AuditLogListParamsOperationAccessResourceWithOversight, AuditLogListParamsOperationCreateChannelSubscription, AuditLogListParamsOperationDeleteChannelSubscription, AuditLogListParamsOperationCreateTool, AuditLogListParamsOperationUpdateTool, AuditLogListParamsOperationDeleteTool, AuditLogListParamsOperationCreateConnection, AuditLogListParamsOperationUpdateConnection, AuditLogListParamsOperationDeleteConnection, AuditLogListParamsOperationCreateMcpVendorSettings, AuditLogListParamsOperationUpdateMcpVendorSettings, AuditLogListParamsOperationDeleteMcpVendorSettings, AuditLogListParamsOperationCreateEvaluator, AuditLogListParamsOperationUpdateEvaluator, AuditLogListParamsOperationDeleteEvaluator, AuditLogListParamsOperationBulkDeleteEvaluators, AuditLogListParamsOperationTestEvaluator, AuditLogListParamsOperationUpsertFeatureDefaultModel, AuditLogListParamsOperationDeleteFeatureDefaultModel, AuditLogListParamsOperationUpsertFeatureDisabledModel, AuditLogListParamsOperationDeleteFeatureDisabledModel, AuditLogListParamsOperationCreateFleetWebhook, AuditLogListParamsOperationUpdateFleetWebhook, AuditLogListParamsOperationDeleteFleetWebhook, AuditLogListParamsOperationTestFleetWebhook, AuditLogListParamsOperationCreateWebhookDestination, AuditLogListParamsOperationUpdateWebhookDestination, AuditLogListParamsOperationDeleteWebhookDestination, AuditLogListParamsOperationTestWebhookDestination, AuditLogListParamsOperationCreateCommit, AuditLogListParamsOperationCreateHubEnvironment, AuditLogListParamsOperationUpdateHubEnvironment, AuditLogListParamsOperationDeleteHubEnvironment, AuditLogListParamsOperationCreateDirectoryCommit, AuditLogListParamsOperationDeleteDirectory, AuditLogListParamsOperationCreateGatewayPolicy, AuditLogListParamsOperationUpdateGatewayPolicy, AuditLogListParamsOperationDeleteGatewayPolicy, AuditLogListParamsOperationConnectGatewayVendorAdminKey, AuditLogListParamsOperationDisconnectGatewayVendorAdminKey, AuditLogListParamsOperationInvokeGateway, AuditLogListParamsOperationPurchasePrepaidGatewayProviderCredits, AuditLogListParamsOperationCreateSandboxProxyProfile, AuditLogListParamsOperationUpdateSandboxProxyProfile, AuditLogListParamsOperationDeleteSandboxProxyProfile, AuditLogListParamsOperationCreateSandboxPolicy, AuditLogListParamsOperationUpdateSandboxPolicy, AuditLogListParamsOperationDeleteSandboxPolicy, AuditLogListParamsOperationCreateComputerEnvironment, AuditLogListParamsOperationUpdateComputerEnvironment, AuditLogListParamsOperationArchiveComputerEnvironment, AuditLogListParamsOperationUpdateFleetFeedback, AuditLogListParamsOperationDeleteFleetFeedback, AuditLogListParamsOperationTriggerFleetManagedToolsMigration, AuditLogListParamsOperationListSandboxClaims, AuditLogListParamsOperationGetSandboxClaim, AuditLogListParamsOperationGetSandboxClaimStatus, AuditLogListParamsOperationCreateSandboxClaim, AuditLogListParamsOperationUpdateSandboxClaim, AuditLogListParamsOperationDeleteSandboxClaim, AuditLogListParamsOperationBatchDeleteSandboxClaims, AuditLogListParamsOperationStartSandboxClaim, AuditLogListParamsOperationStopSandboxClaim, AuditLogListParamsOperationGenerateSandboxServiceURL, AuditLogListParamsOperationGenerateSandboxDownloadURL, AuditLogListParamsOperationCaptureSandboxSnapshot, AuditLogListParamsOperationListSandboxSnapshots, AuditLogListParamsOperationGetSandboxSnapshot, AuditLogListParamsOperationCreateSandboxSnapshot, AuditLogListParamsOperationTagSandboxSnapshot, AuditLogListParamsOperationDeleteSandboxSnapshot, AuditLogListParamsOperationListSandboxVolumes, AuditLogListParamsOperationGetSandboxVolume, AuditLogListParamsOperationCreateSandboxVolume, AuditLogListParamsOperationCloneSandboxVolume, AuditLogListParamsOperationUpdateSandboxVolume, AuditLogListParamsOperationDeleteSandboxVolume, AuditLogListParamsOperationListSandboxRegistries, AuditLogListParamsOperationGetSandboxRegistry, AuditLogListParamsOperationCreateSandboxRegistry, AuditLogListParamsOperationUpdateSandboxRegistry, AuditLogListParamsOperationDeleteSandboxRegistry, AuditLogListParamsOperationListSandboxFunctions, AuditLogListParamsOperationGetSandboxFunction, AuditLogListParamsOperationCreateSandboxFunction, AuditLogListParamsOperationUpdateSandboxFunction, AuditLogListParamsOperationDeploySandboxFunction, AuditLogListParamsOperationDeleteSandboxFunction, AuditLogListParamsOperationGenerateSandboxFunctionToken, AuditLogListParamsOperationGetSandboxFunctionLogs, AuditLogListParamsOperationActivateSandboxCluster, AuditLogListParamsOperationCordonSandboxCluster, AuditLogListParamsOperationRetireSandboxCluster, AuditLogListParamsOperationUpdateSandboxClusterVolumeUuid, AuditLogListParamsOperationUpdateSandboxRecreateRefusal, AuditLogListParamsOperationMapSandboxWorkspaceCluster, AuditLogListParamsOperationUnmapSandboxWorkspaceCluster, AuditLogListParamsOperationRegisterSandboxCluster, AuditLogListParamsOperationRotateSandboxClusterSecret, AuditLogListParamsOperationFinishSandboxClusterRotation, AuditLogListParamsOperationSetSandboxClusterDefault, AuditLogListParamsOperationForgetSandboxCluster, AuditLogListParamsOperationCreateDataPlane, AuditLogListParamsOperationDeleteDataPlane, AuditLogListParamsOperationUpdateDataPlane, AuditLogListParamsOperationCreateAnnotationQueue, AuditLogListParamsOperationPopulateAnnotationQueue, AuditLogListParamsOperationDeleteAnnotationQueue, AuditLogListParamsOperationDeleteAnnotationQueues, AuditLogListParamsOperationUpdateAnnotationQueue, AuditLogListParamsOperationAddRunsToAnnotationQueue, AuditLogListParamsOperationExportAnnotationQueue, AuditLogListParamsOperationUpdateAnnotationQueueRun, AuditLogListParamsOperationDeleteAnnotationQueueRun, AuditLogListParamsOperationDeleteAnnotationQueueRuns, AuditLogListParamsOperationCreateAnnotationQueueRunStatus, AuditLogListParamsOperationCreateAnnotationQueueItemStatus, AuditLogListParamsOperationLogin, AuditLogListParamsOperationSendSSOEmailConfirmation, AuditLogListParamsOperationConfirmSSOUserEmail, AuditLogListParamsOperationProvisionSSOUser, AuditLogListParamsOperationExecuteCustomCode, AuditLogListParamsOperationGenerateDataset, AuditLogListParamsOperationEvaluateExperiment, AuditLogListParamsOperationCreateFeedback, AuditLogListParamsOperationCreateFeedbackFormula, AuditLogListParamsOperationUpdateFeedbackFormula, AuditLogListParamsOperationDeleteFeedbackFormula, AuditLogListParamsOperationCreateFeedbackConfig, AuditLogListParamsOperationUpdateFeedbackConfig, AuditLogListParamsOperationDeleteFeedbackConfig, AuditLogListParamsOperationInvalidateMcpToolsCache, AuditLogListParamsOperationMcpProxy, AuditLogListParamsOperationCreateOnboardingState, AuditLogListParamsOperationUpdateOnboardingState, AuditLogListParamsOperationCreateOrganization, AuditLogListParamsOperationDeleteOrganization, AuditLogListParamsOperationDeletePendingOrganizationInvite, AuditLogListParamsOperationClaimPendingOrganizationInvite, AuditLogListParamsOperationCreatePlaygroundSettings, AuditLogListParamsOperationUpdatePlaygroundSettings, AuditLogListParamsOperationDeletePlaygroundSettings, AuditLogListParamsOperationCreateServiceAccount, AuditLogListParamsOperationUpdateServiceAccount, AuditLogListParamsOperationDeleteServiceAccount, AuditLogListParamsOperationCreateTenant, AuditLogListParamsOperationCreateFilterView, AuditLogListParamsOperationUpdateFilterView, AuditLogListParamsOperationRenameFilterView, AuditLogListParamsOperationDeleteFilterView, AuditLogListParamsOperationCreateRedactionRule, AuditLogListParamsOperationUpdateRedactionRule, AuditLogListParamsOperationDeleteRedactionRule, AuditLogListParamsOperationUpdateRedactionSettings, AuditLogListParamsOperationCreateInsightsJob, AuditLogListParamsOperationCreateInsightsJobConfig, AuditLogListParamsOperationUpdateInsightsJobConfig, AuditLogListParamsOperationDeleteInsightsJobConfig, AuditLogListParamsOperationUpdateInsightsJob, AuditLogListParamsOperationDeleteInsightsJob, AuditLogListParamsOperationReadCharts, AuditLogListParamsOperationReadChartPreview, AuditLogListParamsOperationReadChart, AuditLogListParamsOperationReadChartSection, AuditLogListParamsOperationValidateExample, AuditLogListParamsOperationValidateExamples, AuditLogListParamsOperationReadSharedDelta, AuditLogListParamsOperationReadSharedDeltaStream, AuditLogListParamsOperationGenerateSharedDatasetQuery, AuditLogListParamsOperationGenerateRunsQuery, AuditLogListParamsOperationReadTracingDashboard, AuditLogListParamsOperationGenerateInsightsJobConfig, AuditLogListParamsOperationReadDatasetDelta, AuditLogListParamsOperationDeletePendingWorkspaceInvite, AuditLogListParamsOperationClaimPendingWorkspaceInvite, AuditLogListParamsOperationListAnnotationQueues, AuditLogListParamsOperationGetAnnotationQueue, AuditLogListParamsOperationGetAnnotationQueueRuns, AuditLogListParamsOperationGetAnnotationQueueRun, AuditLogListParamsOperationGetAnnotationQueuesForRun, AuditLogListParamsOperationGetAnnotationQueueSize, AuditLogListParamsOperationGetAnnotationQueueArchivedSize, AuditLogListParamsOperationGetAnnotationQueueTotalSize, AuditLogListParamsOperationResolveAnnotationQueueRun, AuditLogListParamsOperationGetAuditLogs, AuditLogListParamsOperationGetSSOSettings, AuditLogListParamsOperationListBulkExports, AuditLogListParamsOperationListBulkExportDestinations, AuditLogListParamsOperationGetBulkExport, AuditLogListParamsOperationGetBulkExportRuns, AuditLogListParamsOperationGetBulkExportRun, AuditLogListParamsOperationGetBulkExportRunsFiltered, AuditLogListParamsOperationListChartSections, AuditLogListParamsOperationGetDatasetVersions, AuditLogListParamsOperationDiffDatasetVersions, AuditLogListParamsOperationGetDatasetVersion, AuditLogListParamsOperationReadDatasetShareState, AuditLogListParamsOperationCountExamples, AuditLogListParamsOperationListFeedbackFormulas, AuditLogListParamsOperationGetFeedbackFormula, AuditLogListParamsOperationListFeedbackConfigs, AuditLogListParamsOperationGetMcpTools, AuditLogListParamsOperationMcpProxyGet, AuditLogListParamsOperationGetOnboardingState, AuditLogListParamsOperationReadModelPriceMap, AuditLogListParamsOperationListOrganizations, AuditLogListParamsOperationGetOrganizationInfo, AuditLogListParamsOperationGetOrganizationBillingInfo, AuditLogListParamsOperationGetOrgDashboard, AuditLogListParamsOperationGetCompanyInfo, AuditLogListParamsOperationListOrganizationRoles, AuditLogListParamsOperationListPermissions, AuditLogListParamsOperationListPendingOrganizationInvites, AuditLogListParamsOperationListOrgMembers, AuditLogListParamsOperationGetOrgUsage, AuditLogListParamsOperationGetGranularUsageTraces, AuditLogListParamsOperationExportGranularUsageTracesCsv, AuditLogListParamsOperationGetGranularUsageDeployments, AuditLogListParamsOperationExportGranularUsageDeploymentsCsv, AuditLogListParamsOperationExportUsageBackfillCsv, AuditLogListParamsOperationGetLoginMethods, AuditLogListParamsOperationGetSSOSettingsCurrent, AuditLogListParamsOperationListOrgServiceKeys, AuditLogListParamsOperationListOrgPersonalAccessTokens, AuditLogListParamsOperationListAllOrgPersonalAccessTokens, AuditLogListParamsOperationListServiceAccounts, AuditLogListParamsOperationGetServiceAccount, AuditLogListParamsOperationListFilterViews, AuditLogListParamsOperationGetFilterView, AuditLogListParamsOperationListInsightsJobs, AuditLogListParamsOperationListInsightsJobConfigs, AuditLogListParamsOperationGetInsightsJob, AuditLogListParamsOperationGetInsightsJobRuns, AuditLogListParamsOperationGetRunCluster, AuditLogListParamsOperationGetUsageLimits, AuditLogListParamsOperationGetOrgUsageLimits, AuditLogListParamsOperationListWorkspaces, AuditLogListParamsOperationListPendingWorkspaceInvites, AuditLogListParamsOperationGetWorkspaceStats, AuditLogListParamsOperationListWorkspaceMembers, AuditLogListParamsOperationGetSharedTokens, AuditLogListParamsOperationGetWorkspaceUsageLimitsInfo, AuditLogListParamsOperationListTagKeys, AuditLogListParamsOperationGetTagKey, AuditLogListParamsOperationListTagValues, AuditLogListParamsOperationGetTagValue, AuditLogListParamsOperationListTags, AuditLogListParamsOperationListTagsForResource, AuditLogListParamsOperationListTaggings, AuditLogListParamsOperationGetSharedExamplesCount, AuditLogListParamsOperationListDatasets, AuditLogListParamsOperationListDatasetVersions, AuditLogListParamsOperationListExamples, AuditLogListParamsOperationGetExample, AuditLogListParamsOperationGetExperimentViewOverrides, AuditLogListParamsOperationGetExperimentViewOverride, AuditLogListParamsOperationGetDatasetComparisonView, AuditLogListParamsOperationStreamDatasetComparisonView, AuditLogListParamsOperationStreamFeedbackDelta, AuditLogListParamsOperationReadComparativeExperiments, AuditLogListParamsOperationStreamGroupedExperiments, AuditLogListParamsOperationReadTracerSession, AuditLogListParamsOperationGetRunURL, AuditLogListParamsOperationQueryRun, AuditLogListParamsOperationQueryRuns, AuditLogListParamsOperationBatchQueryRuns, AuditLogListParamsOperationQueryTrace, AuditLogListParamsOperationQueryTraces, AuditLogListParamsOperationQueryTraceMessages, AuditLogListParamsOperationBatchQueryTraceMessages, AuditLogListParamsOperationQueryThreadMessages, AuditLogListParamsOperationQuerySingleThreadStats, AuditLogListParamsOperationQueryThreadStats, AuditLogListParamsOperationQueryThreadTraces, AuditLogListParamsOperationQueryThreads, AuditLogListParamsOperationListGitHubThreadOutcomes, AuditLogListParamsOperationQueryGitHubThreadOutcomes, AuditLogListParamsOperationListPairwiseQueues, AuditLogListParamsOperationGetPairwiseQueue, AuditLogListParamsOperationListPairwiseEntries, AuditLogListParamsOperationReadRun, AuditLogListParamsOperationReadRuns, AuditLogListParamsOperationReadExample, AuditLogListParamsOperationReadExamples, AuditLogListParamsOperationReadFeedback, AuditLogListParamsOperationReadFeedbacks, AuditLogListParamsOperationCreateLicenseShareLink, AuditLogListParamsOperationCreateProvisionedSaasOrg, AuditLogListParamsOperationMintSelfHostedLicense, AuditLogListParamsOperationInviteProvisionedOrgMember, AuditLogListParamsOperationCreateSelfHostedCustomer, AuditLogListParamsOperationUpdateSelfHostedCustomer, AuditLogListParamsOperationUpdateSelfHostedLicense, AuditLogListParamsOperationGetSelfHostedCustomer, AuditLogListParamsOperationGetProvisionedSaasOrg, AuditLogListParamsOperationUpdateProvisionedSaasOrg, AuditLogListParamsOperationGetEntitlements, AuditLogListParamsOperationUpdateEntitlements, AuditLogListParamsOperationDeleteEntitlements, AuditLogListParamsOperationCreateOAuthClient, AuditLogListParamsOperationUpdateOAuthClient, AuditLogListParamsOperationDeleteOAuthClient, AuditLogListParamsOperationRotateOAuthClientSecret, AuditLogListParamsOperationRevokeOAuthGrant, AuditLogListParamsOperationCreateCustomApp, AuditLogListParamsOperationListCustomApps, AuditLogListParamsOperationUpdateCustomApp, AuditLogListParamsOperationDeleteCustomApp, AuditLogListParamsOperationBulkDeleteCustomApps, AuditLogListParamsOperationUpdateCustomAppShare, AuditLogListParamsOperationUpdateCustomAppClaim, AuditLogListParamsOperationDownloadCustomAppSource, AuditLogListParamsOperationCreateCustomAppEditingCredential, AuditLogListParamsOperationCreateCustomAppEditingSandbox, AuditLogListParamsOperationDeleteCustomAppEditingSandbox, AuditLogListParamsOperationCreateTaskset, AuditLogListParamsOperationUpdateTaskset, AuditLogListParamsOperationDeleteTaskset, AuditLogListParamsOperationCreateTasksetVersion, AuditLogListParamsOperationDownloadTasksetBundle, AuditLogListParamsOperationCreateTasksetTask, AuditLogListParamsOperationCreateTasksetTaskVersion, AuditLogListParamsOperationDeleteTasksetTask, AuditLogListParamsOperationGetTasksetTaskFileContent, AuditLogListParamsOperationCreateTasksetWorld, AuditLogListParamsOperationCreateTasksetWorldVersion, AuditLogListParamsOperationGetTasksetWorldFileContent, AuditLogListParamsOperationCreateTasksetRun, AuditLogListParamsOperationCancelTasksetRun, AuditLogListParamsOperationUploadTasksetRunArtifacts, AuditLogListParamsOperationDownloadTasksetRunArtifacts, AuditLogListParamsOperationCreateTasksetBuildReply, AuditLogListParamsOperationCancelTasksetBuild, AuditLogListParamsOperationResolveTasksetBuildFlag, AuditLogListParamsOperationResolveTasksetBuildBlocker, AuditLogListParamsOperationCreateSimulation, AuditLogListParamsOperationUpdateSimulation, AuditLogListParamsOperationDeleteSimulation, AuditLogListParamsOperationGetSimulationFileContent, AuditLogListParamsOperationDownloadSimulationBundle, AuditLogListParamsOperationUploadSimulationWorld, AuditLogListParamsOperationUploadSimulationAgentServiceGraph, AuditLogListParamsOperationUploadSimulationTask, AuditLogListParamsOperationDeleteSimulationTask, AuditLogListParamsOperationCreateSimulationVersion, AuditLogListParamsOperationCreateSimulationBuildReply, AuditLogListParamsOperationCancelSimulationBuild, AuditLogListParamsOperationResumeSimulationBuild, AuditLogListParamsOperationPublishSimulationVersion, AuditLogListParamsOperationCreateSimulationRun, AuditLogListParamsOperationUploadSimulationRunWorld, AuditLogListParamsOperationUploadSimulationRunAgentServiceGraph, AuditLogListParamsOperationUploadSimulationRunTask, AuditLogListParamsOperationDeleteSimulationRunTask, AuditLogListParamsOperationStartSimulationRun, AuditLogListParamsOperationCancelSimulationRun, AuditLogListParamsOperationDownloadSimulationRunBundle, AuditLogListParamsOperationUploadSimulationRunArtifacts, AuditLogListParamsOperationDownloadSimulationRunArtifacts, AuditLogListParamsOperationCreateSimulationFlagOrBlocker, AuditLogListParamsOperationResolveSimulationFlagOrBlocker, AuditLogListParamsOperationCreateRedTeamTarget, AuditLogListParamsOperationCreateRedTeamRun, AuditLogListParamsOperationCancelRedTeamRun, AuditLogListParamsOperationUpdateRedTeamTarget, AuditLogListParamsOperationUpdateRedTeamIssue, AuditLogListParamsOperationTestRedTeamConnection, AuditLogListParamsOperationRefreshRedTeamDiscovery, AuditLogListParamsOperationTestOpGeneric:
		return true
	}
	return false
}
