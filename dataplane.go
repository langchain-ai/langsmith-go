// File generated from our OpenAPI spec by Stainless. See CONTRIBUTING.md for details.

package langsmith

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"

	"github.com/langchain-ai/langsmith-go/internal/apijson"
	"github.com/langchain-ai/langsmith-go/internal/apiquery"
	"github.com/langchain-ai/langsmith-go/internal/param"
	"github.com/langchain-ai/langsmith-go/internal/requestconfig"
	"github.com/langchain-ai/langsmith-go/option"
)

// DataPlaneService contains methods and other services that help with interacting
// with the langChain API.
//
// Note, unlike clients, this service does not read variables from the environment
// automatically. You should not instantiate this service directly, and instead use
// the [NewDataPlaneService] method instead.
type DataPlaneService struct {
	Options []option.RequestOption
}

// NewDataPlaneService generates a new service that applies the given options to
// each request. These options are applied after the parent client's options (if
// there is one), and before any request-specific options.
func NewDataPlaneService(opts ...option.RequestOption) (r *DataPlaneService) {
	r = &DataPlaneService{}
	r.Options = opts
	return
}

// Creates a new data plane object. Persists the rendered data plane spec, and
// returns 202 with the data plane in status=requested. Requires BYOC enabled org
// and org admin. The cloud of the control plane selects the AWS, the Azure, or the
// GCP request. For AWS, the control plane uses the organization's assigned
// external ID to assume the AWS role. Configure that ID in the role's trust policy
// before creating a data plane. For Azure, the control plane uses the Entra tenant
// and the resource group in the request. For GCP, the control plane impersonates
// the provisioner service account in the request. That service account must be in
// the request's project, and its description must be the organization's assigned
// external ID.
func (r *DataPlaneService) New(ctx context.Context, body DataPlaneNewParams, opts ...option.RequestOption) (res *DataPlane, err error) {
	opts = slices.Concat(r.Options, opts)
	path := "orgs/current/data-planes"
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodPost, path, body, &res, opts...)
	return res, err
}

// Returns a data plane and its saved provisioning settings in any lifecycle state.
// Requires BYOC and organization:infrastructure:read.
func (r *DataPlaneService) Get(ctx context.Context, id string, opts ...option.RequestOption) (res *DataPlane, err error) {
	opts = slices.Concat(r.Options, opts)
	if id == "" {
		err = errors.New("missing required id parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("id", id)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("orgs/current/data-planes/%s", pathParam0)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodGet, path, nil, &res, opts...)
	return res, err
}

// Update specific settings for a data plane owned by the caller's organization.
func (r *DataPlaneService) Update(ctx context.Context, id string, body DataPlaneUpdateParams, opts ...option.RequestOption) (res *DataPlane, err error) {
	opts = slices.Concat(r.Options, opts)
	if id == "" {
		err = errors.New("missing required id parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("id", id)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("orgs/current/data-planes/%s", pathParam0)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodPatch, path, body, &res, opts...)
	return res, err
}

// Returns up to 50 data planes owned by the caller's organization across all
// lifecycle states. Sorted by status priority (active first), then newest first.
// Requires BYOC to be enabled for the org. Omit view or use view=FULL for the full
// response (requires organization:infrastructure:read). view=SUMMARY returns only
// id, name, api_url, status, and workspaces and requires organization:read or
// organization:infrastructure:read. Without infrastructure read, workspace
// references are limited to the caller's memberships.
func (r *DataPlaneService) List(ctx context.Context, query DataPlaneListParams, opts ...option.RequestOption) (res *DataPlaneListResponse, err error) {
	opts = slices.Concat(r.Options, opts)
	path := "orgs/current/data-planes"
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodGet, path, query, &res, opts...)
	return res, err
}

// Verifies that the stored customer AWS role has delete permissions, that the
// stored Azure subscription is reachable, or that the stored GCP provisioner
// service account can be impersonated. Then removes linked workspaces and starts
// asynchronous deprovisioning for an active or provisioning_failed data plane
// owned by the caller's organization. Azure and GCP data planes can also be
// deleted while provisioning. Requires BYOC to be enabled for the org and
// organization:infrastructure:manage.
func (r *DataPlaneService) Delete(ctx context.Context, id string, opts ...option.RequestOption) (res *DataPlane, err error) {
	opts = slices.Concat(r.Options, opts)
	if id == "" {
		err = errors.New("missing required id parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("id", id)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("orgs/current/data-planes/%s", pathParam0)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodDelete, path, nil, &res, opts...)
	return res, err
}

type AwsDataPlaneCreateRequestParam struct {
	// Name is 1 to 24 lowercase letters, digits or hyphens, starting and ending with a
	// letter or digit, not starting with internal, and unique in the organization. On
	// GCP: at most 21 characters, starting with a letter.
	Name param.Field[string] `json:"name" api:"required"`
	// Region must be a region that this control plane allows. On AWS it needs at least
	// 2 availability zones.
	Region param.Field[string] `json:"region" api:"required"`
	// RoleARN is the customer IAM role that LangSmith assumes to create the data
	// plane: arn:aws:iam::<account ID>:role/<name>.
	RoleArn param.Field[string] `json:"role_arn" api:"required"`
	// AdditionalTags go on every AWS resource that LangSmith creates. At most 40, with
	// unique case-insensitive keys. Reserved keys such as Name, managed_by and aws:\*
	// are refused.
	AdditionalTags param.Field[[]AwsDataPlaneCreateRequestAdditionalTagParam] `json:"additional_tags"`
	// BYOIAM uses IAM roles from the LangSmith BYOIAM Terraform module instead of
	// roles that LangSmith creates. Off by default.
	Byoiam param.Field[AwsDataPlaneCreateRequestByoiamParam] `json:"byoiam"`
	// BYOVPC deploys into an existing customer VPC instead of creating one. vpc_cidr
	// must then be omitted.
	Byovpc param.Field[AwsDataPlaneCreateRequestByovpcParam] `json:"byovpc"`
	// CustomDomain serves the data plane at a customer hostname. It cannot change
	// after creation.
	CustomDomain param.Field[AwsDataPlaneCreateRequestCustomDomainParam] `json:"custom_domain"`
	// CustomerManagedKeys encrypts data plane storage with customer-managed KMS keys.
	CustomerManagedKeys param.Field[AwsDataPlaneCreateRequestCustomerManagedKeysParam] `json:"customer_managed_keys"`
	// Use a public EKS API endpoint restricted to LangSmith control-plane egress IPs
	// instead of creating a managed PrivateLink endpoint service. Defaults to false.
	EksAPIPrivatelinkDisabled param.Field[bool] `json:"eks_api_privatelink_disabled"`
	// Ingress restricts inbound access to the data plane load balancer.
	Ingress param.Field[AwsDataPlaneCreateRequestIngressParam] `json:"ingress"`
	// SandboxesEnabled turns on sandboxes when the data plane is created. Defaults to
	// false.
	IsSandboxesEnabled param.Field[bool] `json:"is_sandboxes_enabled"`
	// LoadBalancerType is NLB (default) or ALB. Choose ALB to attach your own AWS WAF
	// web ACL.
	LoadBalancerType param.Field[AwsDataPlaneCreateRequestLoadBalancerType] `json:"load_balancer_type"`
	// PublicLoadBalancer makes the load balancer internet-facing. Defaults to false.
	// When true on AWS with byovpc, public_subnet_ids is required.
	PublicLoadBalancer param.Field[bool] `json:"public_load_balancer"`
	// Tier selects the initial size and availability of the data plane. DEV is smaller
	// and not highly available. Defaults to PROD. The tier applies only at creation
	// and is not returned when the data plane is read.
	Tier param.Field[AwsDataPlaneCreateRequestTier] `json:"tier"`
	// TraceStorage selects the run and trace store. Defaults to SMITHDB.
	TraceStorage param.Field[AwsDataPlaneCreateRequestTraceStorage] `json:"trace_storage"`
	// VPCCIDR is the IPv4 range of the network that LangSmith creates: a /16 to /18
	// inside 10.0.0.0/8, 172.16.0.0/12 or 192.168.0.0/16. Required, except on AWS with
	// byovpc, where it must be omitted. On GCP a /18 must not overlap 192.168.0.0/18.
	VpcCidr param.Field[string] `json:"vpc_cidr"`
}

func (r AwsDataPlaneCreateRequestParam) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

func (r AwsDataPlaneCreateRequestParam) implementsDataPlaneNewParamsBodyUnion() {}

type AwsDataPlaneCreateRequestAdditionalTagParam struct {
	Key   param.Field[string] `json:"key" api:"required"`
	Value param.Field[string] `json:"value"`
}

func (r AwsDataPlaneCreateRequestAdditionalTagParam) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

// BYOIAM uses IAM roles from the LangSmith BYOIAM Terraform module instead of
// roles that LangSmith creates. Off by default.
type AwsDataPlaneCreateRequestByoiamParam struct {
	// Use customer-managed IAM roles created by the LangSmith BYOIAM Terraform module.
	IsEnabled param.Field[bool] `json:"is_enabled"`
	// Custom names of the customer-managed IAM resources. Requires is_enabled.
	ResourceNames param.Field[AwsDataPlaneCreateRequestByoiamResourceNamesParam] `json:"resource_names"`
}

func (r AwsDataPlaneCreateRequestByoiamParam) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

// Custom names of the customer-managed IAM resources. Requires is_enabled.
type AwsDataPlaneCreateRequestByoiamResourceNamesParam struct {
	// Name of the Karpenter node instance profile. Supply the module's
	// karpenter_instance_profile_name output.
	KarpenterInstanceProfileName param.Field[string] `json:"karpenter_instance_profile_name"`
	// Role names keyed by role, such as eks-cluster-role. Supply the module's
	// role_names output.
	RoleNames param.Field[map[string]string] `json:"role_names"`
}

func (r AwsDataPlaneCreateRequestByoiamResourceNamesParam) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

// BYOVPC deploys into an existing customer VPC instead of creating one. vpc_cidr
// must then be omitted.
type AwsDataPlaneCreateRequestByovpcParam struct {
	// PrivateAppSubnetIDs are 2 or 3 unique private subnets for application workloads.
	PrivateAppSubnetIDs param.Field[[]string] `json:"private_app_subnet_ids"`
	// PrivateDBSubnetIDs are 2 or 3 unique private subnets for databases. They may
	// repeat private_app_subnet_ids.
	PrivateDBSubnetIDs param.Field[[]string] `json:"private_db_subnet_ids"`
	// PublicSubnetIDs are up to 3 public subnets for an internet-facing load balancer,
	// required when public_load_balancer is true. They cannot also be private subnets.
	PublicSubnetIDs param.Field[[]string] `json:"public_subnet_ids"`
	// VPCID is the ID of the existing VPC, for example vpc-0123456789abcdef0.
	VpcID param.Field[string] `json:"vpc_id"`
}

func (r AwsDataPlaneCreateRequestByovpcParam) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

// CustomDomain serves the data plane at a customer hostname. It cannot change
// after creation.
type AwsDataPlaneCreateRequestCustomDomainParam struct {
	// CertificateARN is an ISSUED ACM certificate for hostname and \*.hostname, in the
	// data plane region and role_arn account, tagged managed_by=langsmith.
	CertificateArn param.Field[string] `json:"certificate_arn" api:"required"`
	// Hostname, such as langsmith.example.com. Point it and \*.hostname at the load
	// balancer. LangSmith creates no public DNS records.
	Hostname param.Field[string] `json:"hostname" api:"required"`
}

func (r AwsDataPlaneCreateRequestCustomDomainParam) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

// CustomerManagedKeys encrypts data plane storage with customer-managed KMS keys.
type AwsDataPlaneCreateRequestCustomerManagedKeysParam struct {
	// KMS key ARN that encrypts S3, EBS, EKS secrets, RDS, ElastiCache, and Secrets
	// Manager secrets. Must be in the data plane region.
	KeyArn param.Field[string] `json:"key_arn"`
	// KMS key ARNs keyed by service: s3, ebs, eks, rds, elasticache, or
	// secretsmanager. Each overrides key_arn for its service. Without key_arn,
	// services not listed keep AWS-managed encryption.
	ServiceKeyArns param.Field[map[string]string] `json:"service_key_arns"`
}

func (r AwsDataPlaneCreateRequestCustomerManagedKeysParam) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

// Ingress restricts inbound access to the data plane load balancer.
type AwsDataPlaneCreateRequestIngressParam struct {
	// IPv4 CIDR blocks allowed to reach the data plane load balancer on port 443.
	// Empty allows all sources. On AWS, a private load balancer also always allows the
	// data plane VPC CIDR. On GCP, the load balancer also always allows the cluster's
	// node and pod CIDRs.
	AllowedSourceCidrs param.Field[[]string] `json:"allowed_source_cidrs"`
}

func (r AwsDataPlaneCreateRequestIngressParam) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

// LoadBalancerType is NLB (default) or ALB. Choose ALB to attach your own AWS WAF
// web ACL.
type AwsDataPlaneCreateRequestLoadBalancerType string

const (
	AwsDataPlaneCreateRequestLoadBalancerTypeNlb AwsDataPlaneCreateRequestLoadBalancerType = "NLB"
	AwsDataPlaneCreateRequestLoadBalancerTypeAlb AwsDataPlaneCreateRequestLoadBalancerType = "ALB"
)

func (r AwsDataPlaneCreateRequestLoadBalancerType) IsKnown() bool {
	switch r {
	case AwsDataPlaneCreateRequestLoadBalancerTypeNlb, AwsDataPlaneCreateRequestLoadBalancerTypeAlb:
		return true
	}
	return false
}

// Tier selects the initial size and availability of the data plane. DEV is smaller
// and not highly available. Defaults to PROD. The tier applies only at creation
// and is not returned when the data plane is read.
type AwsDataPlaneCreateRequestTier string

const (
	AwsDataPlaneCreateRequestTierProd AwsDataPlaneCreateRequestTier = "PROD"
	AwsDataPlaneCreateRequestTierDev  AwsDataPlaneCreateRequestTier = "DEV"
)

func (r AwsDataPlaneCreateRequestTier) IsKnown() bool {
	switch r {
	case AwsDataPlaneCreateRequestTierProd, AwsDataPlaneCreateRequestTierDev:
		return true
	}
	return false
}

// TraceStorage selects the run and trace store. Defaults to SMITHDB.
type AwsDataPlaneCreateRequestTraceStorage string

const (
	AwsDataPlaneCreateRequestTraceStorageClickhouse AwsDataPlaneCreateRequestTraceStorage = "CLICKHOUSE"
	AwsDataPlaneCreateRequestTraceStorageSmithdb    AwsDataPlaneCreateRequestTraceStorage = "SMITHDB"
)

func (r AwsDataPlaneCreateRequestTraceStorage) IsKnown() bool {
	switch r {
	case AwsDataPlaneCreateRequestTraceStorageClickhouse, AwsDataPlaneCreateRequestTraceStorageSmithdb:
		return true
	}
	return false
}

type AzureDataPlaneCreateRequestParam struct {
	// EntraTenantID is the Microsoft Entra tenant of the resource group.
	AzureEntraTenantID param.Field[string] `json:"azure_entra_tenant_id" api:"required"`
	// Name is 1 to 24 lowercase letters, digits or hyphens, starting and ending with a
	// letter or digit, not starting with internal, and unique in the organization. On
	// GCP: at most 21 characters, starting with a letter.
	Name param.Field[string] `json:"name" api:"required"`
	// Region must be a region that this control plane allows. On AWS it needs at least
	// 2 availability zones.
	Region param.Field[string] `json:"region" api:"required"`
	// ResourceGroupID is /subscriptions/<subscription ID>/resourceGroups/<name>: the
	// group that the LangSmith BYOC Terraform module created for this data plane. It
	// must contain only the data plane Key Vault. LangSmith deletes the group when the
	// data plane is deleted.
	ResourceGroupID param.Field[string] `json:"resource_group_id" api:"required"`
	// VPCCIDR is the IPv4 range of the network that LangSmith creates: a /16 to /18
	// inside 10.0.0.0/8, 172.16.0.0/12 or 192.168.0.0/16. Required, except on AWS with
	// byovpc, where it must be omitted. On GCP a /18 must not overlap 192.168.0.0/18.
	VpcCidr param.Field[string] `json:"vpc_cidr" api:"required"`
	// AdditionalTags are added to every Azure resource that LangSmith creates. Azure
	// allows only 15 tags on DNS resources, so the limit is 14 plus the managed_by
	// system tag.
	AdditionalTags param.Field[[]AzureDataPlaneCreateRequestAdditionalTagParam] `json:"additional_tags"`
	// Use customer-managed identities created by the LangSmith BYOC Terraform module
	// with byo_iam = true. LangSmith then needs no User Access Administrator
	// assignment on the resource group.
	Byoiam param.Field[AzureDataPlaneCreateRequestByoiamParam] `json:"byoiam"`
	// CustomHostname is the data plane hostname, such as langsmith.example.com. Write
	// the certificate chain and the unencrypted PKCS#8 key as one PEM secret,
	// langsmith-tls, in the data plane Key Vault. Point the hostname and \*.hostname
	// at the ingress address. LangSmith makes no DNS records and no certificates for
	// it. It cannot change after creation. Omit it for
	// <data plane ID>.<LangSmith BYOC zone>.
	CustomHostname param.Field[string] `json:"custom_hostname"`
	// PrivateLink adds an Azure Private Link Service, so private endpoints in other
	// VNets reach the data plane without peering. Requires a private load balancer.
	// Defaults to false.
	PrivateLink param.Field[bool] `json:"private_link"`
	// PublicLoadBalancer makes the load balancer internet-facing. Defaults to false.
	// When true on AWS with byovpc, public_subnet_ids is required.
	PublicLoadBalancer param.Field[bool] `json:"public_load_balancer"`
	// SandboxesEnabled deploys LangSmith sandboxes in the data plane. Defaults to
	// false: an idle sandbox host is one node that runs all the time.
	SandboxesEnabled param.Field[bool] `json:"sandboxes_enabled"`
	// Tier selects the initial size and availability of the data plane. PROD adds a
	// zone-redundant PostgreSQL standby where the region supports it. DEV is smaller
	// and not highly available. Defaults to PROD. The tier applies only at creation
	// and is not returned when the data plane is read.
	Tier param.Field[AzureDataPlaneCreateRequestTier] `json:"tier"`
}

func (r AzureDataPlaneCreateRequestParam) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

func (r AzureDataPlaneCreateRequestParam) implementsDataPlaneNewParamsBodyUnion() {}

type AzureDataPlaneCreateRequestAdditionalTagParam struct {
	Key   param.Field[string] `json:"key" api:"required"`
	Value param.Field[string] `json:"value"`
}

func (r AzureDataPlaneCreateRequestAdditionalTagParam) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

// Use customer-managed identities created by the LangSmith BYOC Terraform module
// with byo_iam = true. LangSmith then needs no User Access Administrator
// assignment on the resource group.
type AzureDataPlaneCreateRequestByoiamParam struct {
	// True when the customer created the data plane IAM resources.
	IsEnabled param.Field[bool] `json:"is_enabled"`
}

func (r AzureDataPlaneCreateRequestByoiamParam) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

// Tier selects the initial size and availability of the data plane. PROD adds a
// zone-redundant PostgreSQL standby where the region supports it. DEV is smaller
// and not highly available. Defaults to PROD. The tier applies only at creation
// and is not returned when the data plane is read.
type AzureDataPlaneCreateRequestTier string

const (
	AzureDataPlaneCreateRequestTierProd AzureDataPlaneCreateRequestTier = "PROD"
	AzureDataPlaneCreateRequestTierDev  AzureDataPlaneCreateRequestTier = "DEV"
)

func (r AzureDataPlaneCreateRequestTier) IsKnown() bool {
	switch r {
	case AzureDataPlaneCreateRequestTierProd, AzureDataPlaneCreateRequestTierDev:
		return true
	}
	return false
}

type DataPlane struct {
	ID           string                `json:"id"`
	APIURL       string                `json:"api_url"`
	CreatedAt    string                `json:"created_at"`
	CustomDomain DataPlaneCustomDomain `json:"custom_domain"`
	Firewall     DataPlaneFirewall     `json:"firewall"`
	FleetOidc    DataPlaneFleetOidc    `json:"fleet_oidc"`
	// ImageRegistry is the customer's repository a GCP data plane pulls LangSmith's
	// images from. Omitted when it pulls them from LangSmith's registry.
	ImageRegistry        DataPlaneImageRegistry        `json:"image_registry"`
	Ingress              DataPlaneIngress              `json:"ingress"`
	MaintenanceWindow    string                        `json:"maintenance_window"`
	Name                 string                        `json:"name"`
	ProvisioningSettings DataPlaneProvisioningSettings `json:"provisioning_settings"`
	Region               string                        `json:"region"`
	// SandboxHosts sizes the pool of hosts that run sandboxes. AWS only; omitted when
	// sandboxes are off.
	SandboxHosts    DataPlaneSandboxHosts `json:"sandbox_hosts"`
	Status          DataPlaneStatus       `json:"status"`
	StatusUpdatedAt string                `json:"status_updated_at"`
	Ttl             DataPlaneTtl          `json:"ttl"`
	Workspaces      []DataPlaneWorkspace  `json:"workspaces"`
	JSON            dataPlaneJSON         `json:"-"`
}

// dataPlaneJSON contains the JSON metadata for the struct [DataPlane]
type dataPlaneJSON struct {
	ID                   apijson.Field
	APIURL               apijson.Field
	CreatedAt            apijson.Field
	CustomDomain         apijson.Field
	Firewall             apijson.Field
	FleetOidc            apijson.Field
	ImageRegistry        apijson.Field
	Ingress              apijson.Field
	MaintenanceWindow    apijson.Field
	Name                 apijson.Field
	ProvisioningSettings apijson.Field
	Region               apijson.Field
	SandboxHosts         apijson.Field
	Status               apijson.Field
	StatusUpdatedAt      apijson.Field
	Ttl                  apijson.Field
	Workspaces           apijson.Field
	raw                  string
	ExtraFields          map[string]apijson.Field
}

func (r *DataPlane) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r dataPlaneJSON) RawJSON() string {
	return r.raw
}

type DataPlaneCustomDomain struct {
	// CertificateSecretID is the Secret Manager secret with the customer's
	// certificate.
	CertificateSecretID string `json:"certificate_secret_id"`
	// DNSRecords are the records to add in the hostname's DNS zone. Each appears once
	// its value is known, so the list fills in during provisioning. Omitted when the
	// data plane's live state cannot be read.
	DNSRecords []DataPlaneCustomDomainDNSRecord `json:"dns_records"`
	// Hostname is the customer hostname, such as langsmith.example.com.
	Hostname string                    `json:"hostname"`
	JSON     dataPlaneCustomDomainJSON `json:"-"`
}

// dataPlaneCustomDomainJSON contains the JSON metadata for the struct
// [DataPlaneCustomDomain]
type dataPlaneCustomDomainJSON struct {
	CertificateSecretID apijson.Field
	DNSRecords          apijson.Field
	Hostname            apijson.Field
	raw                 string
	ExtraFields         map[string]apijson.Field
}

func (r *DataPlaneCustomDomain) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r dataPlaneCustomDomainJSON) RawJSON() string {
	return r.raw
}

type DataPlaneCustomDomainDNSRecord struct {
	// Name is the record's fully qualified name.
	Name string `json:"name"`
	// Type is the record type: A or CNAME.
	Type DataPlaneCustomDomainDNSRecordsType `json:"type"`
	// Value is the IP address of an A record, or the target of a CNAME record.
	Value string                             `json:"value"`
	JSON  dataPlaneCustomDomainDNSRecordJSON `json:"-"`
}

// dataPlaneCustomDomainDNSRecordJSON contains the JSON metadata for the struct
// [DataPlaneCustomDomainDNSRecord]
type dataPlaneCustomDomainDNSRecordJSON struct {
	Name        apijson.Field
	Type        apijson.Field
	Value       apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *DataPlaneCustomDomainDNSRecord) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r dataPlaneCustomDomainDNSRecordJSON) RawJSON() string {
	return r.raw
}

// Type is the record type: A or CNAME.
type DataPlaneCustomDomainDNSRecordsType string

const (
	DataPlaneCustomDomainDNSRecordsTypeA     DataPlaneCustomDomainDNSRecordsType = "A"
	DataPlaneCustomDomainDNSRecordsTypeCname DataPlaneCustomDomainDNSRecordsType = "CNAME"
)

func (r DataPlaneCustomDomainDNSRecordsType) IsKnown() bool {
	switch r {
	case DataPlaneCustomDomainDNSRecordsTypeA, DataPlaneCustomDomainDNSRecordsTypeCname:
		return true
	}
	return false
}

type DataPlaneFirewall struct {
	// AllowHTTP is whether outbound plain HTTP is allowed in addition to HTTPS.
	AllowHTTP bool `json:"allow_http" api:"required"`
	// AllowedCidrs maps each IPv4 CIDR that workloads may reach to the TCP ports
	// allowed on it.
	AllowedCidrs map[string][]int64 `json:"allowed_cidrs" api:"required"`
	// AllowedDomains are the domains that workloads may reach.
	AllowedDomains []string              `json:"allowed_domains" api:"required"`
	JSON           dataPlaneFirewallJSON `json:"-"`
}

// dataPlaneFirewallJSON contains the JSON metadata for the struct
// [DataPlaneFirewall]
type dataPlaneFirewallJSON struct {
	AllowHTTP      apijson.Field
	AllowedCidrs   apijson.Field
	AllowedDomains apijson.Field
	raw            string
	ExtraFields    map[string]apijson.Field
}

func (r *DataPlaneFirewall) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r dataPlaneFirewallJSON) RawJSON() string {
	return r.raw
}

type DataPlaneFleetOidc struct {
	// Audience is the audience that tokens must carry. Required when enabled.
	Audience string `json:"audience" api:"required"`
	// EmailClaim is the token claim that holds the user email. Defaults to email.
	EmailClaim string `json:"email_claim" api:"required"`
	// GroupsClaim is the token claim that holds the user groups. Defaults to groups.
	GroupsClaim string `json:"groups_claim" api:"required"`
	// Enabled is whether Fleet accepts tokens from the OIDC provider.
	IsEnabled bool `json:"is_enabled" api:"required"`
	// IssuerURL is the provider's HTTPS issuer URL, without credentials, query or
	// fragment. Required when enabled.
	IssuerURL string `json:"issuer_url" api:"required"`
	// Provider is a label for the identity provider. Defaults to custom-oidc.
	Provider string `json:"provider" api:"required"`
	// SubjectClaim is the token claim that identifies the user. Defaults to sub.
	SubjectClaim string `json:"subject_claim" api:"required"`
	// TenantClaim is the claim that selects a workspace through tenant_mappings.
	// Required when enabled with mappings.
	TenantClaim string `json:"tenant_claim" api:"required"`
	// TenantMappings maps tenant claim values to workspace UUIDs. At most 500
	// mappings.
	TenantMappings map[string]string      `json:"tenant_mappings" api:"required"`
	JSON           dataPlaneFleetOidcJSON `json:"-"`
}

// dataPlaneFleetOidcJSON contains the JSON metadata for the struct
// [DataPlaneFleetOidc]
type dataPlaneFleetOidcJSON struct {
	Audience       apijson.Field
	EmailClaim     apijson.Field
	GroupsClaim    apijson.Field
	IsEnabled      apijson.Field
	IssuerURL      apijson.Field
	Provider       apijson.Field
	SubjectClaim   apijson.Field
	TenantClaim    apijson.Field
	TenantMappings apijson.Field
	raw            string
	ExtraFields    map[string]apijson.Field
}

func (r *DataPlaneFleetOidc) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r dataPlaneFleetOidcJSON) RawJSON() string {
	return r.raw
}

// ImageRegistry is the customer's repository a GCP data plane pulls LangSmith's
// images from. Omitted when it pulls them from LangSmith's registry.
type DataPlaneImageRegistry struct {
	// Location is the repository's location, such as us-central1.
	Location string `json:"location" api:"required"`
	// RepositoryID is the repository's ID: 1 to 63 lowercase letters, digits or
	// hyphens, starting with a letter and ending with a letter or digit.
	RepositoryID string                     `json:"repository_id" api:"required"`
	JSON         dataPlaneImageRegistryJSON `json:"-"`
}

// dataPlaneImageRegistryJSON contains the JSON metadata for the struct
// [DataPlaneImageRegistry]
type dataPlaneImageRegistryJSON struct {
	Location     apijson.Field
	RepositoryID apijson.Field
	raw          string
	ExtraFields  map[string]apijson.Field
}

func (r *DataPlaneImageRegistry) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r dataPlaneImageRegistryJSON) RawJSON() string {
	return r.raw
}

type DataPlaneIngress struct {
	// IPv4 CIDR blocks allowed to reach the data plane load balancer on port 443.
	// Empty allows all sources. On AWS, a private load balancer also always allows the
	// data plane VPC CIDR. On GCP, the load balancer also always allows the cluster's
	// node and pod CIDRs.
	AllowedSourceCidrs []string             `json:"allowed_source_cidrs"`
	JSON               dataPlaneIngressJSON `json:"-"`
}

// dataPlaneIngressJSON contains the JSON metadata for the struct
// [DataPlaneIngress]
type dataPlaneIngressJSON struct {
	AllowedSourceCidrs apijson.Field
	raw                string
	ExtraFields        map[string]apijson.Field
}

func (r *DataPlaneIngress) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r dataPlaneIngressJSON) RawJSON() string {
	return r.raw
}

type DataPlaneProvisioningSettings struct {
	// AdditionalTags are the customer tags on the cloud resources. GCP data planes
	// have none.
	AdditionalTags map[string]string `json:"additional_tags"`
	// EntraTenantID is the Microsoft Entra tenant of the resource group.
	AzureEntraTenantID string `json:"azure_entra_tenant_id"`
	// BYOIAM reports customer-managed IAM on AWS and Azure data planes.
	Byoiam DataPlaneProvisioningSettingsByoiam `json:"byoiam"`
	// BYOVPC is the existing customer VPC that the data plane uses.
	Byovpc DataPlaneProvisioningSettingsByovpc `json:"byovpc"`
	// Cloud is the cloud provider of the data plane: AWS, AZURE or GCP.
	Cloud DataPlaneProvisioningSettingsCloud `json:"cloud"`
	// ProjectID is the customer project that hosts the data plane.
	GcpProjectID string `json:"gcp_project_id"`
	// IsEKSAPIPrivateLinkDisabled is true when the EKS API is public, limited to
	// LangSmith control-plane egress IPs, instead of PrivateLink.
	IsEksAPIPrivatelinkDisabled bool `json:"is_eks_api_privatelink_disabled"`
	// IsGCPBYOIAMEnabled is true when the customer created the data plane service
	// accounts. It has its own name because AWS has the byoiam object.
	IsGcpByoiamEnabled bool `json:"is_gcp_byoiam_enabled"`
	// IsPublicLoadBalancer is true when the data plane load balancer is
	// internet-facing.
	IsPublicLoadBalancer bool `json:"is_public_load_balancer"`
	// IsSandboxesEnabled is whether sandboxes are turned on.
	IsSandboxesEnabled bool `json:"is_sandboxes_enabled"`
	// LoadBalancerType is the load balancer in front of the data plane ingress.
	LoadBalancerType DataPlaneProvisioningSettingsLoadBalancerType `json:"load_balancer_type"`
	// ProvisionerServiceAccount is the customer service account that the control plane
	// impersonates.
	ProvisionerServiceAccount string `json:"provisioner_service_account"`
	// ResourceGroupID is /subscriptions/<subscription ID>/resourceGroups/<name>, the
	// group of the data plane.
	ResourceGroupID string `json:"resource_group_id"`
	// RoleARN is the customer IAM role that LangSmith assumes to manage the data
	// plane.
	RoleArn string `json:"role_arn"`
	// TraceStorage is the run and trace store. It is SMITHDB when SmithDB is enabled
	// and serves queries, and CLICKHOUSE otherwise, including for data planes created
	// before this setting existed.
	TraceStorage DataPlaneProvisioningSettingsTraceStorage `json:"trace_storage"`
	// VPCCIDR is the effective AWS VPC, Azure VNet, or GCP VPC network CIDR, including
	// for customer-managed VPCs.
	VpcCidr string                            `json:"vpc_cidr"`
	JSON    dataPlaneProvisioningSettingsJSON `json:"-"`
}

// dataPlaneProvisioningSettingsJSON contains the JSON metadata for the struct
// [DataPlaneProvisioningSettings]
type dataPlaneProvisioningSettingsJSON struct {
	AdditionalTags              apijson.Field
	AzureEntraTenantID          apijson.Field
	Byoiam                      apijson.Field
	Byovpc                      apijson.Field
	Cloud                       apijson.Field
	GcpProjectID                apijson.Field
	IsEksAPIPrivatelinkDisabled apijson.Field
	IsGcpByoiamEnabled          apijson.Field
	IsPublicLoadBalancer        apijson.Field
	IsSandboxesEnabled          apijson.Field
	LoadBalancerType            apijson.Field
	ProvisionerServiceAccount   apijson.Field
	ResourceGroupID             apijson.Field
	RoleArn                     apijson.Field
	TraceStorage                apijson.Field
	VpcCidr                     apijson.Field
	raw                         string
	ExtraFields                 map[string]apijson.Field
}

func (r *DataPlaneProvisioningSettings) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r dataPlaneProvisioningSettingsJSON) RawJSON() string {
	return r.raw
}

// BYOIAM reports customer-managed IAM on AWS and Azure data planes.
type DataPlaneProvisioningSettingsByoiam struct {
	// True when the customer created the data plane IAM resources.
	IsEnabled bool                                    `json:"is_enabled"`
	JSON      dataPlaneProvisioningSettingsByoiamJSON `json:"-"`
}

// dataPlaneProvisioningSettingsByoiamJSON contains the JSON metadata for the
// struct [DataPlaneProvisioningSettingsByoiam]
type dataPlaneProvisioningSettingsByoiamJSON struct {
	IsEnabled   apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *DataPlaneProvisioningSettingsByoiam) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r dataPlaneProvisioningSettingsByoiamJSON) RawJSON() string {
	return r.raw
}

// BYOVPC is the existing customer VPC that the data plane uses.
type DataPlaneProvisioningSettingsByovpc struct {
	// PrivateAppSubnetIDs are 2 or 3 unique private subnets for application workloads.
	PrivateAppSubnetIDs []string `json:"private_app_subnet_ids"`
	// PrivateDBSubnetIDs are 2 or 3 unique private subnets for databases. They may
	// repeat private_app_subnet_ids.
	PrivateDBSubnetIDs []string `json:"private_db_subnet_ids"`
	// PublicSubnetIDs are up to 3 public subnets for an internet-facing load balancer,
	// required when public_load_balancer is true. They cannot also be private subnets.
	PublicSubnetIDs []string `json:"public_subnet_ids"`
	// VPCID is the ID of the existing VPC, for example vpc-0123456789abcdef0.
	VpcID string                                  `json:"vpc_id"`
	JSON  dataPlaneProvisioningSettingsByovpcJSON `json:"-"`
}

// dataPlaneProvisioningSettingsByovpcJSON contains the JSON metadata for the
// struct [DataPlaneProvisioningSettingsByovpc]
type dataPlaneProvisioningSettingsByovpcJSON struct {
	PrivateAppSubnetIDs apijson.Field
	PrivateDBSubnetIDs  apijson.Field
	PublicSubnetIDs     apijson.Field
	VpcID               apijson.Field
	raw                 string
	ExtraFields         map[string]apijson.Field
}

func (r *DataPlaneProvisioningSettingsByovpc) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r dataPlaneProvisioningSettingsByovpcJSON) RawJSON() string {
	return r.raw
}

// Cloud is the cloud provider of the data plane: AWS, AZURE or GCP.
type DataPlaneProvisioningSettingsCloud string

const (
	DataPlaneProvisioningSettingsCloudAws   DataPlaneProvisioningSettingsCloud = "AWS"
	DataPlaneProvisioningSettingsCloudAzure DataPlaneProvisioningSettingsCloud = "AZURE"
	DataPlaneProvisioningSettingsCloudGcp   DataPlaneProvisioningSettingsCloud = "GCP"
)

func (r DataPlaneProvisioningSettingsCloud) IsKnown() bool {
	switch r {
	case DataPlaneProvisioningSettingsCloudAws, DataPlaneProvisioningSettingsCloudAzure, DataPlaneProvisioningSettingsCloudGcp:
		return true
	}
	return false
}

// LoadBalancerType is the load balancer in front of the data plane ingress.
type DataPlaneProvisioningSettingsLoadBalancerType string

const (
	DataPlaneProvisioningSettingsLoadBalancerTypeNlb DataPlaneProvisioningSettingsLoadBalancerType = "NLB"
	DataPlaneProvisioningSettingsLoadBalancerTypeAlb DataPlaneProvisioningSettingsLoadBalancerType = "ALB"
)

func (r DataPlaneProvisioningSettingsLoadBalancerType) IsKnown() bool {
	switch r {
	case DataPlaneProvisioningSettingsLoadBalancerTypeNlb, DataPlaneProvisioningSettingsLoadBalancerTypeAlb:
		return true
	}
	return false
}

// TraceStorage is the run and trace store. It is SMITHDB when SmithDB is enabled
// and serves queries, and CLICKHOUSE otherwise, including for data planes created
// before this setting existed.
type DataPlaneProvisioningSettingsTraceStorage string

const (
	DataPlaneProvisioningSettingsTraceStorageClickhouse DataPlaneProvisioningSettingsTraceStorage = "CLICKHOUSE"
	DataPlaneProvisioningSettingsTraceStorageSmithdb    DataPlaneProvisioningSettingsTraceStorage = "SMITHDB"
)

func (r DataPlaneProvisioningSettingsTraceStorage) IsKnown() bool {
	switch r {
	case DataPlaneProvisioningSettingsTraceStorageClickhouse, DataPlaneProvisioningSettingsTraceStorageSmithdb:
		return true
	}
	return false
}

// SandboxHosts sizes the pool of hosts that run sandboxes. AWS only; omitted when
// sandboxes are off.
type DataPlaneSandboxHosts struct {
	// HeadroomHosts is how many empty hosts are kept ready above current need.
	HeadroomHosts int64 `json:"headroom_hosts" api:"required"`
	// MaxHosts is the most sandbox hosts the pool scales up to.
	MaxHosts int64 `json:"max_hosts" api:"required"`
	// MaxHostsLimit is the highest max_hosts this data plane accepts. Contact
	// LangChain to raise it.
	MaxHostsLimit int64 `json:"max_hosts_limit" api:"required"`
	// MinHosts is the fewest sandbox hosts kept running, even when no sandboxes run.
	// Raise it before a large burst so sandboxes start without waiting for new hosts.
	MinHosts int64                     `json:"min_hosts" api:"required"`
	JSON     dataPlaneSandboxHostsJSON `json:"-"`
}

// dataPlaneSandboxHostsJSON contains the JSON metadata for the struct
// [DataPlaneSandboxHosts]
type dataPlaneSandboxHostsJSON struct {
	HeadroomHosts apijson.Field
	MaxHosts      apijson.Field
	MaxHostsLimit apijson.Field
	MinHosts      apijson.Field
	raw           string
	ExtraFields   map[string]apijson.Field
}

func (r *DataPlaneSandboxHosts) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r dataPlaneSandboxHostsJSON) RawJSON() string {
	return r.raw
}

type DataPlaneStatus string

const (
	DataPlaneStatusRequested          DataPlaneStatus = "requested"
	DataPlaneStatusProvisioning       DataPlaneStatus = "provisioning"
	DataPlaneStatusProvisioningFailed DataPlaneStatus = "provisioning_failed"
	DataPlaneStatusActive             DataPlaneStatus = "active"
	DataPlaneStatusUpdating           DataPlaneStatus = "updating"
	DataPlaneStatusInactive           DataPlaneStatus = "inactive"
	DataPlaneStatusDeprovisioning     DataPlaneStatus = "deprovisioning"
	DataPlaneStatusDeleted            DataPlaneStatus = "deleted"
	DataPlaneStatusRevoked            DataPlaneStatus = "revoked"
)

func (r DataPlaneStatus) IsKnown() bool {
	switch r {
	case DataPlaneStatusRequested, DataPlaneStatusProvisioning, DataPlaneStatusProvisioningFailed, DataPlaneStatusActive, DataPlaneStatusUpdating, DataPlaneStatusInactive, DataPlaneStatusDeprovisioning, DataPlaneStatusDeleted, DataPlaneStatusRevoked:
		return true
	}
	return false
}

type DataPlaneTtl struct {
	// Enabled is whether blob retention applies.
	Enabled bool `json:"enabled" api:"required"`
	// LongDays is the long blob retention period in days.
	LongDays int64 `json:"long_days" api:"required"`
	// ShortDays is the short blob retention period in days.
	ShortDays int64            `json:"short_days" api:"required"`
	JSON      dataPlaneTtlJSON `json:"-"`
}

// dataPlaneTtlJSON contains the JSON metadata for the struct [DataPlaneTtl]
type dataPlaneTtlJSON struct {
	Enabled     apijson.Field
	LongDays    apijson.Field
	ShortDays   apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *DataPlaneTtl) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r dataPlaneTtlJSON) RawJSON() string {
	return r.raw
}

type DataPlaneWorkspace struct {
	ID   string                 `json:"id"`
	Name string                 `json:"name"`
	JSON dataPlaneWorkspaceJSON `json:"-"`
}

// dataPlaneWorkspaceJSON contains the JSON metadata for the struct
// [DataPlaneWorkspace]
type dataPlaneWorkspaceJSON struct {
	ID          apijson.Field
	Name        apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *DataPlaneWorkspace) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r dataPlaneWorkspaceJSON) RawJSON() string {
	return r.raw
}

type GcpDataPlaneCreateRequestParam struct {
	// ProjectID is the customer project that hosts the data plane.
	GcpProjectID param.Field[string] `json:"gcp_project_id" api:"required"`
	// Name is 1 to 24 lowercase letters, digits or hyphens, starting and ending with a
	// letter or digit, not starting with internal, and unique in the organization. On
	// GCP: at most 21 characters, starting with a letter.
	Name param.Field[string] `json:"name" api:"required"`
	// ProvisionerServiceAccount is the customer service account that the control plane
	// impersonates to create the data plane resources. It must be in the project, and
	// its description must be the organization's external ID.
	ProvisionerServiceAccount param.Field[string] `json:"provisioner_service_account" api:"required"`
	// Region must be a region that this control plane allows. On AWS it needs at least
	// 2 availability zones.
	Region param.Field[string] `json:"region" api:"required"`
	// VPCCIDR is the IPv4 range of the network that LangSmith creates: a /16 to /18
	// inside 10.0.0.0/8, 172.16.0.0/12 or 192.168.0.0/16. Required, except on AWS with
	// byovpc, where it must be omitted. On GCP a /18 must not overlap 192.168.0.0/18.
	VpcCidr param.Field[string] `json:"vpc_cidr" api:"required"`
	// Use customer-managed service accounts created by the LangSmith GCP BYOC
	// Terraform module with byo_iam = true.
	ByoiamEnabled param.Field[bool] `json:"byoiam_enabled"`
	// CertificateSecretID is a Secret Manager secret in gcp_project_id, whose ID
	// starts with ls- and is at most 100 characters, with the customer's certificate
	// for custom_hostname and \*.custom_hostname: the certificate chain and the
	// unencrypted private key as one PEM. The data plane reads its latest version
	// every hour, so the customer renews it by adding a version. The data plane does
	// not wait for it. Required with custom_hostname. It cannot change after creation.
	CertificateSecretID param.Field[string] `json:"certificate_secret_id"`
	// CustomHostname is the data plane hostname, such as langsmith.example.com.
	// Requires certificate_secret_id. The data plane lists the DNS records to add: the
	// hostname, and \*.hostname for scale-to-zero deployments, to the ingress address.
	// LangSmith makes no public DNS records and no certificate for it. It cannot
	// change after creation. Omit it for <data plane ID>.<LangSmith BYOC zone>.
	CustomHostname param.Field[string] `json:"custom_hostname"`
	// ImageRegistry is an Artifact Registry Docker repository in gcp_project_id that
	// LangSmith copies its images into, for the data plane to pull them from. The
	// customer creates it. With byoiam_enabled, the customer also creates the
	// langsmith-image-mirror service account and gives it
	// roles/artifactregistry.writer on the repository; otherwise LangSmith grants
	// that. LangSmith never deletes images from it. Until a rollout first copies the
	// images, the data plane pulls them from LangSmith's registry. Omit it to always
	// pull from LangSmith's registry.
	ImageRegistry param.Field[GcpDataPlaneCreateRequestImageRegistryParam] `json:"image_registry"`
	// MTUBytes is the VPC network's MTU, 1300 to 8896, for example 1440 to match a
	// peered network or interconnect. Defaults to GCP's 1460.
	MtuBytes param.Field[int64] `json:"mtu_bytes"`
	// PublicLoadBalancer makes the load balancer internet-facing. Defaults to false.
	// When true on AWS with byovpc, public_subnet_ids is required.
	PublicLoadBalancer param.Field[bool] `json:"public_load_balancer"`
	// Deploy LangSmith sandboxes in the data plane. Defaults to false.
	SandboxesEnabled param.Field[bool] `json:"sandboxes_enabled"`
}

func (r GcpDataPlaneCreateRequestParam) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

func (r GcpDataPlaneCreateRequestParam) implementsDataPlaneNewParamsBodyUnion() {}

// ImageRegistry is an Artifact Registry Docker repository in gcp_project_id that
// LangSmith copies its images into, for the data plane to pull them from. The
// customer creates it. With byoiam_enabled, the customer also creates the
// langsmith-image-mirror service account and gives it
// roles/artifactregistry.writer on the repository; otherwise LangSmith grants
// that. LangSmith never deletes images from it. Until a rollout first copies the
// images, the data plane pulls them from LangSmith's registry. Omit it to always
// pull from LangSmith's registry.
type GcpDataPlaneCreateRequestImageRegistryParam struct {
	// Location is the repository's location, such as us-central1.
	Location param.Field[string] `json:"location" api:"required"`
	// RepositoryID is the repository's ID: 1 to 63 lowercase letters, digits or
	// hyphens, starting with a letter and ending with a letter or digit.
	RepositoryID param.Field[string] `json:"repository_id" api:"required"`
}

func (r GcpDataPlaneCreateRequestImageRegistryParam) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

type DataPlaneListResponse struct {
	DataPlanes []DataPlane               `json:"data_planes"`
	JSON       dataPlaneListResponseJSON `json:"-"`
}

// dataPlaneListResponseJSON contains the JSON metadata for the struct
// [DataPlaneListResponse]
type dataPlaneListResponseJSON struct {
	DataPlanes  apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *DataPlaneListResponse) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r dataPlaneListResponseJSON) RawJSON() string {
	return r.raw
}

type DataPlaneNewParams struct {
	Body DataPlaneNewParamsBodyUnion `json:"body" api:"required"`
}

func (r DataPlaneNewParams) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r.Body)
}

type DataPlaneNewParamsBody struct {
	// Name is 1 to 24 lowercase letters, digits or hyphens, starting and ending with a
	// letter or digit, not starting with internal, and unique in the organization. On
	// GCP: at most 21 characters, starting with a letter.
	Name param.Field[string] `json:"name" api:"required"`
	// Region must be a region that this control plane allows. On AWS it needs at least
	// 2 availability zones.
	Region         param.Field[string]      `json:"region" api:"required"`
	AdditionalTags param.Field[interface{}] `json:"additional_tags"`
	// EntraTenantID is the Microsoft Entra tenant of the resource group.
	AzureEntraTenantID param.Field[string]      `json:"azure_entra_tenant_id"`
	Byoiam             param.Field[interface{}] `json:"byoiam"`
	// Use customer-managed service accounts created by the LangSmith GCP BYOC
	// Terraform module with byo_iam = true.
	ByoiamEnabled param.Field[bool]        `json:"byoiam_enabled"`
	Byovpc        param.Field[interface{}] `json:"byovpc"`
	// CertificateSecretID is a Secret Manager secret in gcp_project_id, whose ID
	// starts with ls- and is at most 100 characters, with the customer's certificate
	// for custom_hostname and \*.custom_hostname: the certificate chain and the
	// unencrypted private key as one PEM. The data plane reads its latest version
	// every hour, so the customer renews it by adding a version. The data plane does
	// not wait for it. Required with custom_hostname. It cannot change after creation.
	CertificateSecretID param.Field[string]      `json:"certificate_secret_id"`
	CustomDomain        param.Field[interface{}] `json:"custom_domain"`
	// CustomHostname is the data plane hostname, such as langsmith.example.com. Write
	// the certificate chain and the unencrypted PKCS#8 key as one PEM secret,
	// langsmith-tls, in the data plane Key Vault. Point the hostname and \*.hostname
	// at the ingress address. LangSmith makes no DNS records and no certificates for
	// it. It cannot change after creation. Omit it for
	// <data plane ID>.<LangSmith BYOC zone>.
	CustomHostname      param.Field[string]      `json:"custom_hostname"`
	CustomerManagedKeys param.Field[interface{}] `json:"customer_managed_keys"`
	// Use a public EKS API endpoint restricted to LangSmith control-plane egress IPs
	// instead of creating a managed PrivateLink endpoint service. Defaults to false.
	EksAPIPrivatelinkDisabled param.Field[bool] `json:"eks_api_privatelink_disabled"`
	// ProjectID is the customer project that hosts the data plane.
	GcpProjectID  param.Field[string]      `json:"gcp_project_id"`
	ImageRegistry param.Field[interface{}] `json:"image_registry"`
	Ingress       param.Field[interface{}] `json:"ingress"`
	// SandboxesEnabled turns on sandboxes when the data plane is created. Defaults to
	// false.
	IsSandboxesEnabled param.Field[bool] `json:"is_sandboxes_enabled"`
	// LoadBalancerType is NLB (default) or ALB. Choose ALB to attach your own AWS WAF
	// web ACL.
	LoadBalancerType param.Field[DataPlaneNewParamsBodyLoadBalancerType] `json:"load_balancer_type"`
	// MTUBytes is the VPC network's MTU, 1300 to 8896, for example 1440 to match a
	// peered network or interconnect. Defaults to GCP's 1460.
	MtuBytes param.Field[int64] `json:"mtu_bytes"`
	// PrivateLink adds an Azure Private Link Service, so private endpoints in other
	// VNets reach the data plane without peering. Requires a private load balancer.
	// Defaults to false.
	PrivateLink param.Field[bool] `json:"private_link"`
	// ProvisionerServiceAccount is the customer service account that the control plane
	// impersonates to create the data plane resources. It must be in the project, and
	// its description must be the organization's external ID.
	ProvisionerServiceAccount param.Field[string] `json:"provisioner_service_account"`
	// PublicLoadBalancer makes the load balancer internet-facing. Defaults to false.
	// When true on AWS with byovpc, public_subnet_ids is required.
	PublicLoadBalancer param.Field[bool] `json:"public_load_balancer"`
	// ResourceGroupID is /subscriptions/<subscription ID>/resourceGroups/<name>: the
	// group that the LangSmith BYOC Terraform module created for this data plane. It
	// must contain only the data plane Key Vault. LangSmith deletes the group when the
	// data plane is deleted.
	ResourceGroupID param.Field[string] `json:"resource_group_id"`
	// RoleARN is the customer IAM role that LangSmith assumes to create the data
	// plane: arn:aws:iam::<account ID>:role/<name>.
	RoleArn param.Field[string] `json:"role_arn"`
	// SandboxesEnabled deploys LangSmith sandboxes in the data plane. Defaults to
	// false: an idle sandbox host is one node that runs all the time.
	SandboxesEnabled param.Field[bool] `json:"sandboxes_enabled"`
	// Tier selects the initial size and availability of the data plane. DEV is smaller
	// and not highly available. Defaults to PROD. The tier applies only at creation
	// and is not returned when the data plane is read.
	Tier param.Field[DataPlaneNewParamsBodyTier] `json:"tier"`
	// TraceStorage selects the run and trace store. Defaults to SMITHDB.
	TraceStorage param.Field[DataPlaneNewParamsBodyTraceStorage] `json:"trace_storage"`
	// VPCCIDR is the IPv4 range of the network that LangSmith creates: a /16 to /18
	// inside 10.0.0.0/8, 172.16.0.0/12 or 192.168.0.0/16. Required, except on AWS with
	// byovpc, where it must be omitted. On GCP a /18 must not overlap 192.168.0.0/18.
	VpcCidr param.Field[string] `json:"vpc_cidr"`
}

func (r DataPlaneNewParamsBody) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

func (r DataPlaneNewParamsBody) implementsDataPlaneNewParamsBodyUnion() {}

// Satisfied by [AwsDataPlaneCreateRequestParam],
// [AzureDataPlaneCreateRequestParam], [GcpDataPlaneCreateRequestParam],
// [DataPlaneNewParamsBody].
type DataPlaneNewParamsBodyUnion interface {
	implementsDataPlaneNewParamsBodyUnion()
}

// LoadBalancerType is NLB (default) or ALB. Choose ALB to attach your own AWS WAF
// web ACL.
type DataPlaneNewParamsBodyLoadBalancerType string

const (
	DataPlaneNewParamsBodyLoadBalancerTypeNlb DataPlaneNewParamsBodyLoadBalancerType = "NLB"
	DataPlaneNewParamsBodyLoadBalancerTypeAlb DataPlaneNewParamsBodyLoadBalancerType = "ALB"
)

func (r DataPlaneNewParamsBodyLoadBalancerType) IsKnown() bool {
	switch r {
	case DataPlaneNewParamsBodyLoadBalancerTypeNlb, DataPlaneNewParamsBodyLoadBalancerTypeAlb:
		return true
	}
	return false
}

// Tier selects the initial size and availability of the data plane. DEV is smaller
// and not highly available. Defaults to PROD. The tier applies only at creation
// and is not returned when the data plane is read.
type DataPlaneNewParamsBodyTier string

const (
	DataPlaneNewParamsBodyTierProd DataPlaneNewParamsBodyTier = "PROD"
	DataPlaneNewParamsBodyTierDev  DataPlaneNewParamsBodyTier = "DEV"
)

func (r DataPlaneNewParamsBodyTier) IsKnown() bool {
	switch r {
	case DataPlaneNewParamsBodyTierProd, DataPlaneNewParamsBodyTierDev:
		return true
	}
	return false
}

// TraceStorage selects the run and trace store. Defaults to SMITHDB.
type DataPlaneNewParamsBodyTraceStorage string

const (
	DataPlaneNewParamsBodyTraceStorageClickhouse DataPlaneNewParamsBodyTraceStorage = "CLICKHOUSE"
	DataPlaneNewParamsBodyTraceStorageSmithdb    DataPlaneNewParamsBodyTraceStorage = "SMITHDB"
)

func (r DataPlaneNewParamsBodyTraceStorage) IsKnown() bool {
	switch r {
	case DataPlaneNewParamsBodyTraceStorageClickhouse, DataPlaneNewParamsBodyTraceStorageSmithdb:
		return true
	}
	return false
}

type DataPlaneUpdateParams struct {
	// Firewall changes the outbound firewall. AWS only; fails when the firewall is
	// disabled. Omitted fields keep their value.
	Firewall param.Field[DataPlaneUpdateParamsFirewall] `json:"firewall"`
	// FleetOIDC changes the Fleet OIDC authentication settings. Not supported for GCP
	// data planes. Omitted fields keep their value.
	FleetOidc param.Field[DataPlaneUpdateParamsFleetOidc] `json:"fleet_oidc"`
	// Ingress is supported for AWS and GCP data planes. Ingress replaces the current
	// allowed source CIDR list.
	Ingress param.Field[DataPlaneUpdateParamsIngress] `json:"ingress"`
	// MaintenanceWindow is a weekly UTC window such as sun:02:00-sun:04:00, starting
	// on the hour. It lasts 2 hours on AWS and GCP, or 4 hours on Azure.
	MaintenanceWindow param.Field[string] `json:"maintenance_window"`
	// SandboxHosts changes the sandbox host pool size. AWS only; fails when sandboxes
	// are off. Omitted fields keep their value.
	SandboxHosts param.Field[DataPlaneUpdateParamsSandboxHosts] `json:"sandbox_hosts"`
	// TTL changes blob retention. Not supported for GCP data planes. Omitted fields
	// keep their value.
	Ttl param.Field[DataPlaneUpdateParamsTtl] `json:"ttl"`
}

func (r DataPlaneUpdateParams) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

// Firewall changes the outbound firewall. AWS only; fails when the firewall is
// disabled. Omitted fields keep their value.
type DataPlaneUpdateParamsFirewall struct {
	// AllowHTTP allows outbound plain HTTP in addition to HTTPS. Keeps its value when
	// omitted.
	AllowHTTP param.Field[bool] `json:"allow_http"`
	// AllowedCidrs replaces the map of IPv4 CIDRs that workloads may reach to their
	// allowed TCP ports: up to 500 CIDRs, each with 1 to 20 unique ports. Keeps its
	// value when omitted.
	AllowedCidrs param.Field[map[string][]int64] `json:"allowed_cidrs"`
	// AllowedDomains replaces the domains that workloads may reach: up to 500 unique
	// lowercase domains, including .aws.langchain-byoc.com. A leading dot also matches
	// subdomains. Keeps its value when omitted.
	AllowedDomains param.Field[[]string] `json:"allowed_domains"`
}

func (r DataPlaneUpdateParamsFirewall) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

// FleetOIDC changes the Fleet OIDC authentication settings. Not supported for GCP
// data planes. Omitted fields keep their value.
type DataPlaneUpdateParamsFleetOidc struct {
	// Audience is the audience that tokens must carry. Keeps its value when omitted.
	Audience param.Field[string] `json:"audience"`
	// EmailClaim is the token claim that holds the user email. Keeps its value when
	// omitted.
	EmailClaim param.Field[string] `json:"email_claim"`
	// GroupsClaim is the token claim that holds the user groups. Keeps its value when
	// omitted.
	GroupsClaim param.Field[string] `json:"groups_claim"`
	// Enabled turns Fleet OIDC on or off. Enabling requires issuer_url and audience,
	// already set or sent here. Keeps its value when omitted.
	IsEnabled param.Field[bool] `json:"is_enabled"`
	// IssuerURL is the provider's HTTPS issuer URL, without credentials, query or
	// fragment. Keeps its value when omitted.
	IssuerURL param.Field[string] `json:"issuer_url"`
	// Provider is a label for the identity provider. Keeps its value when omitted.
	Provider param.Field[string] `json:"provider"`
	// SubjectClaim is the token claim that identifies the user. Keeps its value when
	// omitted.
	SubjectClaim param.Field[string] `json:"subject_claim"`
	// TenantClaim is the claim that selects a workspace through tenant_mappings.
	// Required when enabled with mappings. Keeps its value when omitted.
	TenantClaim param.Field[string] `json:"tenant_claim"`
	// TenantMappings maps tenant claim values to workspace UUIDs, at most 500.
	// Replaces the whole map; an empty object clears it. Keeps its value when omitted.
	TenantMappings param.Field[map[string]string] `json:"tenant_mappings"`
}

func (r DataPlaneUpdateParamsFleetOidc) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

// Ingress is supported for AWS and GCP data planes. Ingress replaces the current
// allowed source CIDR list.
type DataPlaneUpdateParamsIngress struct {
	// IPv4 CIDR blocks allowed to reach the data plane load balancer on port 443.
	// Empty allows all sources. On AWS, a private load balancer also always allows the
	// data plane VPC CIDR. On GCP, the load balancer also always allows the cluster's
	// node and pod CIDRs.
	AllowedSourceCidrs param.Field[[]string] `json:"allowed_source_cidrs"`
}

func (r DataPlaneUpdateParamsIngress) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

// SandboxHosts changes the sandbox host pool size. AWS only; fails when sandboxes
// are off. Omitted fields keep their value.
type DataPlaneUpdateParamsSandboxHosts struct {
	// HeadroomHosts is how many empty hosts are kept ready above current need, from 0
	// to max_hosts. Keeps its value when omitted.
	HeadroomHosts param.Field[int64] `json:"headroom_hosts"`
	// MaxHosts is the most sandbox hosts the pool scales up to, at least min_hosts and
	// at most max_hosts_limit. Keeps its value when omitted.
	MaxHosts param.Field[int64] `json:"max_hosts"`
	// MinHosts is the fewest sandbox hosts kept running, at least 1 and at most
	// max_hosts. Keeps its value when omitted.
	MinHosts param.Field[int64] `json:"min_hosts"`
}

func (r DataPlaneUpdateParamsSandboxHosts) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

// TTL changes blob retention. Not supported for GCP data planes. Omitted fields
// keep their value.
type DataPlaneUpdateParamsTtl struct {
	// Enabled turns blob retention on or off. Keeps its value when omitted.
	Enabled param.Field[bool] `json:"enabled"`
	// LongDays is the long blob retention period in days. Must be greater than zero.
	// Keeps its value when omitted.
	LongDays param.Field[int64] `json:"long_days"`
	// ShortDays is the short retention in days, greater than zero and at most
	// long_days (the stored value when long_days is omitted). Keeps its value when
	// omitted.
	ShortDays param.Field[int64] `json:"short_days"`
}

func (r DataPlaneUpdateParamsTtl) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

type DataPlaneListParams struct {
	// Response view. Specify once; omit for the full resource.
	View param.Field[DataPlaneListParamsView] `query:"view"`
}

// URLQuery serializes [DataPlaneListParams]'s query parameters as `url.Values`.
func (r DataPlaneListParams) URLQuery() (v url.Values) {
	return apiquery.MarshalWithSettings(r, apiquery.QuerySettings{
		ArrayFormat:  apiquery.ArrayQueryFormatRepeat,
		NestedFormat: apiquery.NestedQueryFormatBrackets,
	})
}

// Response view. Specify once; omit for the full resource.
type DataPlaneListParamsView string

const (
	DataPlaneListParamsViewFull    DataPlaneListParamsView = "FULL"
	DataPlaneListParamsViewSummary DataPlaneListParamsView = "SUMMARY"
)

func (r DataPlaneListParamsView) IsKnown() bool {
	switch r {
	case DataPlaneListParamsViewFull, DataPlaneListParamsViewSummary:
		return true
	}
	return false
}
