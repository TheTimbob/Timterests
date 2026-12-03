package containerapp

import (
	"github.com/aws/aws-cdk-go/awscdk/v2"
	"github.com/aws/aws-cdk-go/awscdk/v2/awsecr"
	"github.com/aws/jsii-runtime-go"
)

// AppProps configures one app's stacks.
type AppProps struct {
	// Account is the AWS account the stacks deploy to.
	Account string
	// Region hosts the repository, function and parameters.
	Region  string
	Compute ComputeProps
}

// NewContainerApp creates the app's registry and compute stacks and outputs what the deploy workflow needs.
// The registry is its own stack so the first image can be pushed before the function that runs it exists.
func NewContainerApp(app awscdk.App, name string, props *AppProps) *Compute {
	env := &awscdk.Environment{Account: jsii.String(props.Account), Region: jsii.String(props.Region)}

	registry := awscdk.NewStack(app, jsii.String(name+"-registry"), &awscdk.StackProps{Env: env})
	repo := NewRepository(registry, "Repository")
	output(registry, "RepositoryName", repo.RepositoryName())

	stack := awscdk.NewStack(app, jsii.String(name+"-compute"), &awscdk.StackProps{
		Env:                   env,
		CrossRegionReferences: jsii.Bool(true),
	})

	computeProps := props.Compute
	computeProps.Repository = repo
	compute := NewCompute(stack, "App", &computeProps)

	output(stack, "FunctionName", compute.Function.FunctionName())
	output(stack, "FunctionURL", compute.FunctionURL.Url())
	output(stack, "DeployRoleArn", compute.DeployRole.RoleArn())

	return compute
}

// NewRepository creates the image repository, keeping the last 10 images and the repository itself on delete.
func NewRepository(scope awscdk.Stack, id string) awsecr.Repository {
	return awsecr.NewRepository(scope, jsii.String(id), &awsecr.RepositoryProps{
		ImageScanOnPush: jsii.Bool(true),
		LifecycleRules: &[]*awsecr.LifecycleRule{
			{Description: jsii.String("Keep the last 10 images"), MaxImageCount: jsii.Number(10)},
		},
		RemovalPolicy: awscdk.RemovalPolicy_RETAIN,
	})
}

// output adds a stack output.
func output(stack awscdk.Stack, id string, value *string) {
	awscdk.NewCfnOutput(stack, jsii.String(id), &awscdk.CfnOutputProps{Value: value})
}
