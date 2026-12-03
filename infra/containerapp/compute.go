// Package containerapp builds a container web app on Lambda behind CloudFront.
package containerapp

import (
	"strings"

	"github.com/aws/aws-cdk-go/awscdk/v2"
	"github.com/aws/aws-cdk-go/awscdk/v2/awsbudgets"
	"github.com/aws/aws-cdk-go/awscdk/v2/awsecr"
	"github.com/aws/aws-cdk-go/awscdk/v2/awsiam"
	"github.com/aws/aws-cdk-go/awscdk/v2/awslambda"
	"github.com/aws/aws-cdk-go/awscdk/v2/awss3"
	"github.com/aws/constructs-go/constructs/v10"
	"github.com/aws/jsii-runtime-go"
)

// ComputeProps configures the function, its deploy role and budget.
type ComputeProps struct {
	// Repository holds the images the function runs.
	Repository awsecr.IRepository
	// BucketName is the existing content bucket the app reads and writes.
	BucketName string
	// ParameterPath is the SSM path the app loads its secrets from, e.g. /timterests.
	ParameterPath string
	// ImageTag is the ECR tag the function runs.
	ImageTag string
	// Environment holds the app's non-secret settings.
	Environment map[string]*string
	// ReservedConcurrency caps concurrent executions, bounding cost.
	ReservedConcurrency float64
	// MemoryMB sets the function's memory.
	MemoryMB float64
	// GitHubRepo is the owner/name allowed to deploy from main.
	GitHubRepo string
	// CreateGitHubOIDCProvider creates the account's GitHub OIDC provider; leave false if it exists.
	CreateGitHubOIDCProvider bool
	// BudgetUSD is the monthly cost that triggers an email alert.
	BudgetUSD float64
	// BudgetEmail receives the budget alert.
	BudgetEmail string
}

// Compute is the app's function, its URL and the role that deploys it.
type Compute struct {
	Function    awslambda.DockerImageFunction
	FunctionURL awslambda.FunctionUrl
	DeployRole  awsiam.Role
}

const githubOIDCHost = "token.actions.githubusercontent.com"

// NewCompute creates the function, function URL, deploy role and budget.
func NewCompute(scope constructs.Construct, id string, props *ComputeProps) *Compute {
	c := constructs.NewConstruct(scope, jsii.String(id))

	env := map[string]*string{
		"AWS_BUCKET_NAME":    jsii.String(props.BucketName),
		"SSM_PARAMETER_PATH": jsii.String(props.ParameterPath),
	}
	for k, v := range props.Environment {
		env[k] = v
	}

	fn := awslambda.NewDockerImageFunction(c, jsii.String("Function"), &awslambda.DockerImageFunctionProps{
		Code: awslambda.DockerImageCode_FromEcr(props.Repository, &awslambda.EcrImageCodeProps{
			TagOrDigest: jsii.String(props.ImageTag),
		}),
		Architecture:                 awslambda.Architecture_ARM_64(),
		MemorySize:                   jsii.Number(props.MemoryMB),
		Timeout:                      awscdk.Duration_Seconds(jsii.Number(30)),
		ReservedConcurrentExecutions: jsii.Number(props.ReservedConcurrency),
		Environment:                  &env,
	})

	bucket := awss3.Bucket_FromBucketName(c, jsii.String("Bucket"), jsii.String(props.BucketName))
	bucket.GrantReadWrite(fn, nil)
	bucket.GrantDelete(fn, nil)

	grantParameterPath(c, fn, props.ParameterPath)

	url := fn.AddFunctionUrl(&awslambda.FunctionUrlOptions{AuthType: awslambda.FunctionUrlAuthType_NONE})

	role := newDeployRole(c, props)
	props.Repository.GrantPullPush(role)
	role.AddToPolicy(awsiam.NewPolicyStatement(&awsiam.PolicyStatementProps{
		Actions:   jsii.Strings("lambda:UpdateFunctionCode", "lambda:GetFunction", "lambda:GetFunctionConfiguration"),
		Resources: jsii.Strings(*fn.FunctionArn()),
	}))

	newBudget(c, props)

	return &Compute{Function: fn, FunctionURL: url, DeployRole: role}
}

// grantParameterPath lets the function read every parameter directly under path.
func grantParameterPath(scope constructs.Construct, fn awslambda.IFunction, path string) {
	stack := awscdk.Stack_Of(scope)
	fn.AddToRolePolicy(awsiam.NewPolicyStatement(&awsiam.PolicyStatementProps{
		Actions: jsii.Strings("ssm:GetParametersByPath"),
		Resources: jsii.Strings(*stack.FormatArn(&awscdk.ArnComponents{
			Service:      jsii.String("ssm"),
			Resource:     jsii.String("parameter"),
			ResourceName: jsii.String(strings.TrimPrefix(path, "/")),
		})),
	}))
}

// newDeployRole lets GitHub Actions on main assume a role, creating the account's OIDC provider if asked.
func newDeployRole(scope constructs.Construct, props *ComputeProps) awsiam.Role {
	var provider awsiam.IOpenIdConnectProvider
	if props.CreateGitHubOIDCProvider {
		provider = awsiam.NewOpenIdConnectProvider(scope, jsii.String("GitHubOIDC"), &awsiam.OpenIdConnectProviderProps{
			Url:       jsii.String("https://" + githubOIDCHost),
			ClientIds: jsii.Strings("sts.amazonaws.com"),
		})
	} else {
		stack := awscdk.Stack_Of(scope)
		provider = awsiam.OpenIdConnectProvider_FromOpenIdConnectProviderArn(scope, jsii.String("GitHubOIDC"),
			jsii.String("arn:aws:iam::"+*stack.Account()+":oidc-provider/"+githubOIDCHost))
	}

	return awsiam.NewRole(scope, jsii.String("DeployRole"), &awsiam.RoleProps{
		AssumedBy: awsiam.NewWebIdentityPrincipal(provider.OpenIdConnectProviderArn(), &map[string]any{
			"StringEquals": map[string]any{
				githubOIDCHost + ":aud": "sts.amazonaws.com",
				githubOIDCHost + ":sub": "repo:" + props.GitHubRepo + ":ref:refs/heads/main",
			},
		}),
		Description: jsii.String("GitHub Actions deploys from main"),
	})
}

// newBudget emails BudgetEmail when the month's actual cost passes BudgetUSD.
func newBudget(scope constructs.Construct, props *ComputeProps) {
	awsbudgets.NewCfnBudget(scope, jsii.String("Budget"), &awsbudgets.CfnBudgetProps{
		Budget: &awsbudgets.CfnBudget_BudgetDataProperty{
			BudgetType: jsii.String("COST"),
			TimeUnit:   jsii.String("MONTHLY"),
			BudgetLimit: &awsbudgets.CfnBudget_SpendProperty{
				Amount: jsii.Number(props.BudgetUSD),
				Unit:   jsii.String("USD"),
			},
		},
		NotificationsWithSubscribers: &[]*awsbudgets.CfnBudget_NotificationWithSubscribersProperty{{
			Notification: &awsbudgets.CfnBudget_NotificationProperty{
				ComparisonOperator: jsii.String("GREATER_THAN"),
				NotificationType:   jsii.String("ACTUAL"),
				Threshold:          jsii.Number(100),
			},
			Subscribers: &[]*awsbudgets.CfnBudget_SubscriberProperty{{
				Address:          jsii.String(props.BudgetEmail),
				SubscriptionType: jsii.String("EMAIL"),
			}},
		}},
	})
}
