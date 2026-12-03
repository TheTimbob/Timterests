// Command infra synthesizes the timterests hosting stacks.
package main

import (
	"log"
	"os"

	"github.com/aws/aws-cdk-go/awscdk/v2"
	"github.com/aws/jsii-runtime-go"

	"timterests/infra/containerapp"
)

// main synthesizes the registry and compute stacks from the deploying shell's settings.
func main() {
	defer jsii.Close()

	app := awscdk.NewApp(nil)

	containerapp.NewContainerApp(app, "timterests", &containerapp.AppProps{
		Account: required("CDK_DEFAULT_ACCOUNT"),
		Region:  "us-east-2",
		Compute: containerapp.ComputeProps{
			BucketName:          required("AWS_BUCKET_NAME"),
			ParameterPath:       "/timterests",
			ImageTag:            required("IMAGE_TAG"),
			Environment:         appEnvironment(),
			ReservedConcurrency: 10,
			MemoryMB:            512,
			GitHubRepo:          "TheTimbob/Timterests",
			BudgetUSD:           5,
			BudgetEmail:         required("BUDGET_EMAIL"),
		},
	})

	app.Synth(nil)
}

// appEnvironment passes the app's non-secret settings through from the deploying shell.
func appEnvironment() map[string]*string {
	env := map[string]*string{}

	for _, name := range []string{"SITE_URL", "SESSION_NAME", "COGNITO_DOMAIN", "COGNITO_USER_POOL_ID", "COGNITO_CLIENT_ID"} {
		env[name] = jsii.String(required(name))
	}

	for _, name := range []string{"GOATCOUNTER_URL", "FONTAWESOME_KIT_ID", "REPO_URL"} {
		if v := os.Getenv(name); v != "" {
			env[name] = jsii.String(v)
		}
	}

	return env
}

// required returns the named environment variable, exiting if it is unset.
func required(name string) string {
	v := os.Getenv(name)
	if v == "" {
		log.Fatalf("%s must be set to synthesize the stacks", name)
	}

	return v
}
