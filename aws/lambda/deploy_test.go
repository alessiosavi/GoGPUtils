package lambda

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/alessiosavi/GoGPUtils/aws"
	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	lambdasdk "github.com/aws/aws-sdk-go-v2/service/lambda"
	"github.com/aws/aws-sdk-go-v2/service/lambda/types"
)

func TestDeployFunctionCode(t *testing.T) {
	const (
		zipData = "PK\x03\x04\x00\xff"
		bucket  = "deployments"
		key     = "lambda/render.zip"
	)
	zipPath := filepath.Join(t.TempDir(), "render.zip")
	if err := os.WriteFile(zipPath, []byte(zipData), 0o600); err != nil {
		t.Fatal(err)
	}

	for _, source := range []struct {
		name        string
		deploy      func(*Client, context.Context, string) error
		wantRequest lambdasdk.UpdateFunctionCodeInput
	}{
		{
			name: "S3",
			deploy: func(client *Client, ctx context.Context, name string) error {
				return client.DeployFromS3(ctx, name, bucket, key)
			},
			wantRequest: lambdasdk.UpdateFunctionCodeInput{
				FunctionName: awssdk.String("render"),
				S3Bucket:     awssdk.String(bucket),
				S3Key:        awssdk.String(key),
				Publish:      true,
			},
		},
		{
			name: "ZIP file",
			deploy: func(client *Client, ctx context.Context, name string) error {
				return client.DeployFromZip(ctx, name, zipPath)
			},
			wantRequest: lambdasdk.UpdateFunctionCodeInput{
				FunctionName: awssdk.String("render"),
				ZipFile:      []byte(zipData),
				Publish:      true,
			},
		},
		{
			name: "ZIP bytes",
			deploy: func(client *Client, ctx context.Context, name string) error {
				return client.DeployFromBytes(ctx, name, []byte(zipData))
			},
			wantRequest: lambdasdk.UpdateFunctionCodeInput{
				FunctionName: awssdk.String("render"),
				ZipFile:      []byte(zipData),
				Publish:      true,
			},
		},
	} {
		t.Run(source.name, func(t *testing.T) {
			t.Run("success", func(t *testing.T) {
				api := &fakeAPI{}
				err := source.deploy(api.client(t.Context(), t), t.Context(), "render")
				assertErrorIs(t, err, nil)
				assertEqual(t, "UpdateFunctionCode inputs", api.updateInputs, []lambdasdk.UpdateFunctionCodeInput{source.wantRequest})
			})

			t.Run("empty function name", func(t *testing.T) {
				api := &fakeAPI{}
				err := source.deploy(api.client(t.Context(), t), t.Context(), "")
				assertErrorIs(t, err, aws.ErrEmptyFunction)
				assertEqual(t, "UpdateFunctionCode calls", len(api.updateInputs), 0)
			})

			t.Run("not found", func(t *testing.T) {
				api := &fakeAPI{err: &types.ResourceNotFoundException{}}
				err := source.deploy(api.client(t.Context(), t), t.Context(), "render")
				assertErrorIs(t, err, ErrFunctionNotFound)
				assertEqual(t, "UpdateFunctionCode calls", len(api.updateInputs), 1)
			})

			t.Run("other API error", func(t *testing.T) {
				cause := errors.New("access denied")
				api := &fakeAPI{err: cause}
				err := source.deploy(api.client(t.Context(), t), t.Context(), "render")
				assertOperationError(t, err, "UpdateFunctionCode", cause)
				assertEqual(t, "UpdateFunctionCode calls", len(api.updateInputs), 1)
			})
		})
	}
}

func TestDeployFromS3Validation(t *testing.T) {
	for _, tt := range []struct {
		name   string
		bucket string
		key    string
		want   error
	}{
		{name: "empty bucket", key: "lambda/render.zip", want: aws.ErrEmptyBucket},
		{name: "empty key", bucket: "deployments", want: aws.ErrEmptyKey},
	} {
		t.Run(tt.name, func(t *testing.T) {
			api := &fakeAPI{}
			err := api.client(t.Context(), t).DeployFromS3(t.Context(), "render", tt.bucket, tt.key)
			assertErrorIs(t, err, tt.want)
			assertEqual(t, "UpdateFunctionCode calls", len(api.updateInputs), 0)
		})
	}
}

func TestDeployFromZipMissingFile(t *testing.T) {
	api := &fakeAPI{}
	path := filepath.Join(t.TempDir(), "missing.zip")
	err := api.client(t.Context(), t).DeployFromZip(t.Context(), "render", path)
	assertOperationError(t, err, "DeployFromZip", fs.ErrNotExist)
	assertEqual(t, "UpdateFunctionCode calls", len(api.updateInputs), 0)
}
