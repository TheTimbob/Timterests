// Package secrets loads runtime secrets from SSM Parameter Store into the environment.
package secrets

import (
	"context"
	"fmt"
	"os"
	"path"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
)

// PathEnv names the variable holding the SSM parameter path to load.
const PathEnv = "SSM_PARAMETER_PATH"

// ParametersByPathAPI is the slice of the SSM client that Load needs.
type ParametersByPathAPI interface {
	GetParametersByPath(
		ctx context.Context, params *ssm.GetParametersByPathInput, optFns ...func(*ssm.Options),
	) (*ssm.GetParametersByPathOutput, error)
}

// LoadFromEnv loads the parameters under SSM_PARAMETER_PATH, doing nothing when it is unset.
func LoadFromEnv(ctx context.Context) error {
	paramPath := os.Getenv(PathEnv)
	if paramPath == "" {
		return nil
	}

	cfg, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		return fmt.Errorf("failed to load AWS config: %w", err)
	}

	return Load(ctx, ssm.NewFromConfig(cfg), paramPath)
}

// Load sets an environment variable for each decrypted parameter under paramPath, named after its last segment.
func Load(ctx context.Context, client ParametersByPathAPI, paramPath string) error {
	paginator := ssm.NewGetParametersByPathPaginator(client, &ssm.GetParametersByPathInput{
		Path:           aws.String(paramPath),
		Recursive:      aws.Bool(false),
		WithDecryption: aws.Bool(true),
	})

	loaded := 0

	for paginator.HasMorePages() {
		page, err := paginator.NextPage(ctx)
		if err != nil {
			return fmt.Errorf("failed to read SSM parameters under %s: %w", paramPath, err)
		}

		for _, p := range page.Parameters {
			name := path.Base(aws.ToString(p.Name))

			err := os.Setenv(name, aws.ToString(p.Value))
			if err != nil {
				return fmt.Errorf("failed to set %s: %w", name, err)
			}

			loaded++
		}
	}

	if loaded == 0 {
		return fmt.Errorf("no SSM parameters found under %s", paramPath)
	}

	return nil
}
