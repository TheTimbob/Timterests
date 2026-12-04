package secrets_test

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/aws/aws-sdk-go-v2/service/ssm/types"

	"timterests/internal/secrets"
)

type fakeSSM struct {
	pages []*ssm.GetParametersByPathOutput
	err   error
	input *ssm.GetParametersByPathInput
	calls int
}

// GetParametersByPath returns the next canned page, or the canned error.
func (f *fakeSSM) GetParametersByPath(
	_ context.Context, params *ssm.GetParametersByPathInput, _ ...func(*ssm.Options),
) (*ssm.GetParametersByPathOutput, error) {
	f.input = params

	if f.err != nil {
		return nil, f.err
	}

	page := f.pages[f.calls]
	f.calls++

	return page, nil
}

// param builds an SSM parameter with the given name and value.
func param(name, value string) types.Parameter {
	return types.Parameter{Name: aws.String(name), Value: aws.String(value)}
}

func TestLoadSetsEnvFromParameters(t *testing.T) {
	t.Setenv("SESSION_KEY", "")
	t.Setenv("ORIGIN_SECRET", "")

	client := &fakeSSM{pages: []*ssm.GetParametersByPathOutput{
		{Parameters: []types.Parameter{param("/timterests/SESSION_KEY", "key")}, NextToken: aws.String("next")},
		{Parameters: []types.Parameter{param("/timterests/ORIGIN_SECRET", "secret")}},
	}}

	err := secrets.Load(t.Context(), client, "/timterests")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if got := os.Getenv("SESSION_KEY"); got != "key" {
		t.Errorf("SESSION_KEY = %q, want %q", got, "key")
	}

	if got := os.Getenv("ORIGIN_SECRET"); got != "secret" {
		t.Errorf("ORIGIN_SECRET = %q, want %q", got, "secret")
	}

	if !aws.ToBool(client.input.WithDecryption) || aws.ToBool(client.input.Recursive) {
		t.Error("expected only direct parameters, decrypted")
	}
}

func TestLoadReturnsSSMError(t *testing.T) {
	client := &fakeSSM{err: errors.New("access denied")}

	err := secrets.Load(t.Context(), client, "/timterests")
	if err == nil {
		t.Fatal("expected an error when SSM fails")
	}
}

func TestLoadRejectsEmptyPath(t *testing.T) {
	client := &fakeSSM{pages: []*ssm.GetParametersByPathOutput{{}}}

	err := secrets.Load(t.Context(), client, "/typo")
	if err == nil {
		t.Fatal("expected an error when no parameters are found")
	}
}

func TestLoadFromEnvSkipsWhenPathUnset(t *testing.T) {
	t.Setenv(secrets.PathEnv, "")

	err := secrets.LoadFromEnv(t.Context())
	if err != nil {
		t.Errorf("expected no error with %s unset, got %v", secrets.PathEnv, err)
	}
}
