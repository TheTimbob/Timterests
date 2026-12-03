package containerapp_test

import (
	"testing"

	"github.com/aws/aws-cdk-go/awscdk/v2"
	"github.com/aws/aws-cdk-go/awscdk/v2/assertions"
	"github.com/aws/jsii-runtime-go"

	"timterests/infra/containerapp"
)

// testEnv is the account and region the test stacks synthesize for.
var testEnv = &awscdk.Environment{Account: jsii.String("123456789012"), Region: jsii.String("us-east-2")}

// computeTemplate synthesizes a compute stack, with its repository in a separate registry stack, using test settings.
func computeTemplate(t *testing.T, createOIDC bool) assertions.Template {
	t.Helper()

	app := awscdk.NewApp(nil)
	registry := awscdk.NewStack(app, jsii.String("Registry"), &awscdk.StackProps{Env: testEnv})
	stack := awscdk.NewStack(app, jsii.String("Test"), &awscdk.StackProps{Env: testEnv})

	containerapp.NewCompute(stack, "App", &containerapp.ComputeProps{
		Repository:               containerapp.NewRepository(registry, "Repository"),
		BucketName:               "content-bucket",
		ParameterPath:            "/testapp",
		ImageTag:                 "abc123",
		Environment:              map[string]*string{"SITE_URL": jsii.String("https://example.com")},
		ReservedConcurrency:      10,
		MemoryMB:                 512,
		GitHubRepo:               "owner/repo",
		CreateGitHubOIDCProvider: createOIDC,
		BudgetUSD:                5,
		BudgetEmail:              "alerts@example.com",
	})

	return assertions.Template_FromStack(stack, nil)
}

func TestRepositoryKeepsRecentImages(t *testing.T) {
	stack := awscdk.NewStack(awscdk.NewApp(nil), jsii.String("Registry"), &awscdk.StackProps{Env: testEnv})
	containerapp.NewRepository(stack, "Repository")

	tmpl := assertions.Template_FromStack(stack, nil)
	tmpl.HasResourceProperties(jsii.String("AWS::ECR::Repository"), map[string]any{
		"LifecyclePolicy": assertions.Match_ObjectLike(&map[string]any{}),
	})
	tmpl.HasResource(jsii.String("AWS::ECR::Repository"), map[string]any{"DeletionPolicy": "Retain"})
}

func TestComputeFunction(t *testing.T) {
	tmpl := computeTemplate(t, false)

	tmpl.HasResourceProperties(jsii.String("AWS::Lambda::Function"), map[string]any{
		"Architectures":                []string{"arm64"},
		"MemorySize":                   512,
		"ReservedConcurrentExecutions": 10,
		"Environment": map[string]any{"Variables": map[string]any{
			"AWS_BUCKET_NAME":    "content-bucket",
			"SSM_PARAMETER_PATH": "/testapp",
			"SITE_URL":           "https://example.com",
		}},
	})
	tmpl.HasResourceProperties(jsii.String("AWS::Lambda::Url"), map[string]any{"AuthType": "NONE"})
}

func TestComputeReadsParameterPath(t *testing.T) {
	tmpl := computeTemplate(t, false)

	tmpl.ResourceCountIs(jsii.String("AWS::SSM::Parameter"), jsii.Number(0))
	tmpl.HasResourceProperties(jsii.String("AWS::IAM::Policy"), map[string]any{
		"PolicyDocument": map[string]any{"Statement": assertions.Match_ArrayWith(&[]any{
			assertions.Match_ObjectLike(&map[string]any{
				"Action": "ssm:GetParametersByPath",
				"Resource": map[string]any{"Fn::Join": []any{"", []any{
					"arn:", map[string]any{"Ref": "AWS::Partition"}, ":ssm:us-east-2:123456789012:parameter/testapp",
				}}},
			}),
		})},
	})
}

func TestComputeDeployRoleIsLimitedToMain(t *testing.T) {
	tmpl := computeTemplate(t, false)

	tmpl.ResourceCountIs(jsii.String("Custom::AWSCDKOpenIdConnectProvider"), jsii.Number(0))
	tmpl.HasResourceProperties(jsii.String("AWS::IAM::Role"), map[string]any{
		"AssumeRolePolicyDocument": map[string]any{"Statement": []any{
			assertions.Match_ObjectLike(&map[string]any{
				"Action": "sts:AssumeRoleWithWebIdentity",
				"Condition": map[string]any{"StringEquals": map[string]any{
					"token.actions.githubusercontent.com:aud": "sts.amazonaws.com",
					"token.actions.githubusercontent.com:sub": "repo:owner/repo:ref:refs/heads/main",
				}},
			}),
		}},
	})

	computeTemplate(t, true).ResourceCountIs(jsii.String("Custom::AWSCDKOpenIdConnectProvider"), jsii.Number(1))
}

func TestComputeBudget(t *testing.T) {
	computeTemplate(t, false).HasResourceProperties(jsii.String("AWS::Budgets::Budget"), map[string]any{
		"Budget": map[string]any{"BudgetLimit": map[string]any{"Amount": 5, "Unit": "USD"}},
		"NotificationsWithSubscribers": []any{assertions.Match_ObjectLike(&map[string]any{
			"Subscribers": []any{map[string]any{"Address": "alerts@example.com", "SubscriptionType": "EMAIL"}},
		})},
	})
}
