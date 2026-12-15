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
)

func TestDataPlaneNewWithOptionalParams(t *testing.T) {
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
	_, err := client.DataPlanes.New(context.TODO(), langsmith.DataPlaneNewParams{
		Body: langsmith.AwsDataPlaneCreateRequestParam{
			Name:    langsmith.F("name"),
			Region:  langsmith.F("region"),
			RoleArn: langsmith.F("role_arn"),
			AdditionalTags: langsmith.F([]langsmith.AwsDataPlaneCreateRequestAdditionalTagParam{{
				Key:   langsmith.F("x"),
				Value: langsmith.F("value"),
			}}),
			Byoiam: langsmith.F(langsmith.AwsDataPlaneCreateRequestByoiamParam{
				IsEnabled: langsmith.F(true),
				ResourceNames: langsmith.F(langsmith.AwsDataPlaneCreateRequestByoiamResourceNamesParam{
					KarpenterInstanceProfileName: langsmith.F("karpenter_instance_profile_name"),
					RoleNames: langsmith.F(map[string]string{
						"foo": "string",
					}),
				}),
			}),
			Byovpc: langsmith.F(langsmith.AwsDataPlaneCreateRequestByovpcParam{
				PrivateAppSubnetIDs: langsmith.F([]string{"string"}),
				PrivateDBSubnetIDs:  langsmith.F([]string{"string"}),
				PublicSubnetIDs:     langsmith.F([]string{"string"}),
				VpcID:               langsmith.F("vpc_id"),
			}),
			CustomDomain: langsmith.F(langsmith.AwsDataPlaneCreateRequestCustomDomainParam{
				CertificateArn: langsmith.F("certificate_arn"),
				Hostname:       langsmith.F("hostname"),
			}),
			CustomerManagedKeys: langsmith.F(langsmith.AwsDataPlaneCreateRequestCustomerManagedKeysParam{
				KeyArn: langsmith.F("key_arn"),
				ServiceKeyArns: langsmith.F(map[string]string{
					"foo": "string",
				}),
			}),
			EksAPIPrivatelinkDisabled: langsmith.F(true),
			Ingress: langsmith.F(langsmith.AwsDataPlaneCreateRequestIngressParam{
				AllowedSourceCidrs: langsmith.F([]string{"string"}),
			}),
			IsSandboxesEnabled: langsmith.F(true),
			LoadBalancerType:   langsmith.F(langsmith.AwsDataPlaneCreateRequestLoadBalancerTypeNlb),
			PublicLoadBalancer: langsmith.F(true),
			Tier:               langsmith.F(langsmith.AwsDataPlaneCreateRequestTierProd),
			TraceStorage:       langsmith.F(langsmith.AwsDataPlaneCreateRequestTraceStorageClickhouse),
			VpcCidr:            langsmith.F("vpc_cidr"),
		},
	})
	if err != nil {
		var apierr *langsmith.Error
		if errors.As(err, &apierr) {
			t.Log(string(apierr.DumpRequest(true)))
		}
		t.Fatalf("err should be nil: %s", err.Error())
	}
}

func TestDataPlaneGet(t *testing.T) {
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
	_, err := client.DataPlanes.Get(context.TODO(), "182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e")
	if err != nil {
		var apierr *langsmith.Error
		if errors.As(err, &apierr) {
			t.Log(string(apierr.DumpRequest(true)))
		}
		t.Fatalf("err should be nil: %s", err.Error())
	}
}

func TestDataPlaneUpdateWithOptionalParams(t *testing.T) {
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
	_, err := client.DataPlanes.Update(
		context.TODO(),
		"182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e",
		langsmith.DataPlaneUpdateParams{
			Firewall: langsmith.F(langsmith.DataPlaneUpdateParamsFirewall{
				AllowHTTP: langsmith.F(true),
				AllowedCidrs: langsmith.F(map[string][]int64{
					"foo": {int64(0)},
				}),
				AllowedDomains: langsmith.F([]string{"string"}),
			}),
			FleetOidc: langsmith.F(langsmith.DataPlaneUpdateParamsFleetOidc{
				Audience:     langsmith.F("audience"),
				EmailClaim:   langsmith.F("email_claim"),
				GroupsClaim:  langsmith.F("groups_claim"),
				IsEnabled:    langsmith.F(true),
				IssuerURL:    langsmith.F("issuer_url"),
				Provider:     langsmith.F("provider"),
				SubjectClaim: langsmith.F("subject_claim"),
				TenantClaim:  langsmith.F("tenant_claim"),
				TenantMappings: langsmith.F(map[string]string{
					"foo": "string",
				}),
			}),
			Ingress: langsmith.F(langsmith.DataPlaneUpdateParamsIngress{
				AllowedSourceCidrs: langsmith.F([]string{"string"}),
			}),
			MaintenanceWindow: langsmith.F("maintenance_window"),
			SandboxHosts: langsmith.F(langsmith.DataPlaneUpdateParamsSandboxHosts{
				HeadroomHosts: langsmith.F(int64(0)),
				MaxHosts:      langsmith.F(int64(1)),
				MinHosts:      langsmith.F(int64(1)),
			}),
			Ttl: langsmith.F(langsmith.DataPlaneUpdateParamsTtl{
				Enabled:   langsmith.F(true),
				LongDays:  langsmith.F(int64(0)),
				ShortDays: langsmith.F(int64(0)),
			}),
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

func TestDataPlaneListWithOptionalParams(t *testing.T) {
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
	_, err := client.DataPlanes.List(context.TODO(), langsmith.DataPlaneListParams{
		View: langsmith.F(langsmith.DataPlaneListParamsViewFull),
	})
	if err != nil {
		var apierr *langsmith.Error
		if errors.As(err, &apierr) {
			t.Log(string(apierr.DumpRequest(true)))
		}
		t.Fatalf("err should be nil: %s", err.Error())
	}
}

func TestDataPlaneDelete(t *testing.T) {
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
	_, err := client.DataPlanes.Delete(context.TODO(), "182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e")
	if err != nil {
		var apierr *langsmith.Error
		if errors.As(err, &apierr) {
			t.Log(string(apierr.DumpRequest(true)))
		}
		t.Fatalf("err should be nil: %s", err.Error())
	}
}
