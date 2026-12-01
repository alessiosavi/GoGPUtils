package lambda

import (
	"context"
	"errors"
	"testing"

	"github.com/alessiosavi/GoGPUtils/aws"
	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	lambdasdk "github.com/aws/aws-sdk-go-v2/service/lambda"
	"github.com/aws/aws-sdk-go-v2/service/lambda/types"
)

const functionARN = "arn:aws:lambda:us-west-2:123456789012:function:render"

func renderFunction() (types.FunctionConfiguration, FunctionInfo) {
	return types.FunctionConfiguration{
		FunctionName: awssdk.String("render"),
		FunctionArn:  awssdk.String(functionARN),
		Description:  awssdk.String("Renders a page"),
		Runtime:      types.RuntimeProvidedal2023,
		Handler:      awssdk.String("bootstrap"),
		MemorySize:   awssdk.Int32(512),
		Timeout:      awssdk.Int32(15),
		LastModified: awssdk.String("2026-01-02T03:04:05Z"),
		CodeSize:     2048,
		State:        types.StatePending,
		StateReason:  awssdk.String("Creating"),
		Architectures: []types.Architecture{
			types.ArchitectureArm64,
		},
	}, FunctionInfo{
		Name:          "render",
		ARN:           functionARN,
		Description:   "Renders a page",
		Runtime:       "provided.al2023",
		Handler:       "bootstrap",
		MemorySize:    512,
		Timeout:       15,
		LastModified:  "2026-01-02T03:04:05Z",
		CodeSize:      2048,
		State:         "Pending",
		StateReason:   "Creating",
		Architectures: []string{"arm64"},
	}
}

func TestListFunctions(t *testing.T) {
	t.Run("maps fields and follows markers in order", func(t *testing.T) {
		config, wantRender := renderFunction()
		api := &fakeAPI{listPages: []listPage{
			{output: &lambdasdk.ListFunctionsOutput{
				Functions:  []types.FunctionConfiguration{config},
				NextMarker: awssdk.String("page-2"),
			}},
			{output: &lambdasdk.ListFunctionsOutput{NextMarker: awssdk.String("page-3")}},
			{output: &lambdasdk.ListFunctionsOutput{
				Functions: []types.FunctionConfiguration{{FunctionName: awssdk.String("publish")}},
			}},
		}}
		got, err := api.client(t.Context(), t).ListFunctions(t.Context())
		assertErrorIs(t, err, nil)
		if len(got) != 2 {
			t.Fatalf("function count = %d, want 2", len(got))
		}
		assertEqual(t, "populated function", got[0], wantRender)
		sparse := got[1]
		assertEqual(t, "sparse architecture count", len(sparse.Architectures), 0)
		sparse.Architectures = nil
		assertEqual(t, "sparse function", sparse, FunctionInfo{Name: "publish"})
		assertEqual(t, "ListFunctions inputs", api.listInputs, []lambdasdk.ListFunctionsInput{
			{}, {Marker: awssdk.String("page-2")}, {Marker: awssdk.String("page-3")},
		})
	})

	t.Run("empty response", func(t *testing.T) {
		api := &fakeAPI{listPages: []listPage{
			{output: &lambdasdk.ListFunctionsOutput{}},
		}}
		got, err := api.client(t.Context(), t).ListFunctions(t.Context())
		assertErrorIs(t, err, nil)
		assertEqual(t, "function count", len(got), 0)
		assertEqual(t, "ListFunctions inputs", api.listInputs, []lambdasdk.ListFunctionsInput{{}})
	})

	t.Run("API error on page two", func(t *testing.T) {
		cause := errors.New("page unavailable")
		config, _ := renderFunction()
		api := &fakeAPI{listPages: []listPage{
			{output: &lambdasdk.ListFunctionsOutput{
				Functions:  []types.FunctionConfiguration{config},
				NextMarker: awssdk.String("page-2"),
			}},
			{err: cause},
		}}
		got, err := api.client(t.Context(), t).ListFunctions(t.Context())
		assertOperationError(t, err, "ListFunctions", cause)
		assertEqual(t, "ListFunctions result", got, []FunctionInfo(nil))
		assertEqual(t, "ListFunctions inputs", api.listInputs, []lambdasdk.ListFunctionsInput{
			{}, {Marker: awssdk.String("page-2")},
		})
	})

	t.Run("canceled before calling API", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		api := &fakeAPI{}
		got, err := api.client(ctx, t).ListFunctions(ctx)
		assertErrorIs(t, err, context.Canceled)
		assertEqual(t, "function count", len(got), 0)
		assertEqual(t, "ListFunctions calls", len(api.listInputs), 0)
	})

	t.Run("canceled after page one", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		api := &fakeAPI{listPages: []listPage{
			{
				output: &lambdasdk.ListFunctionsOutput{
					Functions:  []types.FunctionConfiguration{{FunctionName: awssdk.String("render")}},
					NextMarker: awssdk.String("page-2"),
				},
				cancel: cancel,
			},
		}}
		_, err := api.client(ctx, t).ListFunctions(ctx)
		assertErrorIs(t, err, context.Canceled)
		assertEqual(t, "ListFunctions inputs", api.listInputs, []lambdasdk.ListFunctionsInput{{}})
	})
}

func TestListFunctionNames(t *testing.T) {
	t.Run("returns names in page order", func(t *testing.T) {
		api := &fakeAPI{listPages: []listPage{
			{output: &lambdasdk.ListFunctionsOutput{
				Functions:  []types.FunctionConfiguration{{FunctionName: awssdk.String("render")}},
				NextMarker: awssdk.String("page-2"),
			}},
			{output: &lambdasdk.ListFunctionsOutput{
				Functions: []types.FunctionConfiguration{{FunctionName: awssdk.String("publish")}},
			}},
		}}
		got, err := api.client(t.Context(), t).ListFunctionNames(t.Context())
		assertErrorIs(t, err, nil)
		assertEqual(t, "ListFunctionNames result", got, []string{"render", "publish"})
		assertEqual(t, "ListFunctions inputs", api.listInputs, []lambdasdk.ListFunctionsInput{
			{}, {Marker: awssdk.String("page-2")},
		})
	})

	t.Run("propagates API error", func(t *testing.T) {
		cause := errors.New("access denied")
		api := &fakeAPI{listPages: []listPage{{err: cause}}}
		got, err := api.client(t.Context(), t).ListFunctionNames(t.Context())
		assertOperationError(t, err, "ListFunctions", cause)
		assertEqual(t, "ListFunctionNames result", got, []string(nil))
		assertEqual(t, "ListFunctions inputs", api.listInputs, []lambdasdk.ListFunctionsInput{{}})
	})
}

func TestGetFunction(t *testing.T) {
	t.Run("maps configuration", func(t *testing.T) {
		config, want := renderFunction()
		api := &fakeAPI{getOutput: &lambdasdk.GetFunctionOutput{Configuration: &config}}
		got, err := api.client(t.Context(), t).GetFunction(t.Context(), "render")
		assertErrorIs(t, err, nil)
		assertEqual(t, "GetFunction result", got, &want)
		assertEqual(t, "GetFunction inputs", api.getInputs, []lambdasdk.GetFunctionInput{{
			FunctionName: awssdk.String("render"),
		}})
	})

	t.Run("empty function name", func(t *testing.T) {
		api := &fakeAPI{}
		got, err := api.client(t.Context(), t).GetFunction(t.Context(), "")
		assertErrorIs(t, err, aws.ErrEmptyFunction)
		assertEqual(t, "GetFunction result", got, (*FunctionInfo)(nil))
		assertEqual(t, "GetFunction calls", len(api.getInputs), 0)
	})
}

func TestDeleteFunction(t *testing.T) {
	t.Run("deletes named function", func(t *testing.T) {
		api := &fakeAPI{}
		err := api.client(t.Context(), t).DeleteFunction(t.Context(), "render")
		assertErrorIs(t, err, nil)
		assertEqual(t, "DeleteFunction inputs", api.deleteInputs, []lambdasdk.DeleteFunctionInput{{
			FunctionName: awssdk.String("render"),
		}})
	})

	t.Run("empty function name", func(t *testing.T) {
		api := &fakeAPI{}
		err := api.client(t.Context(), t).DeleteFunction(t.Context(), "")
		assertErrorIs(t, err, aws.ErrEmptyFunction)
		assertEqual(t, "DeleteFunction calls", len(api.deleteInputs), 0)
	})
}

func TestGetTags(t *testing.T) {
	t.Run("returns tags for ARN", func(t *testing.T) {
		api := &fakeAPI{tagOutput: &lambdasdk.ListTagsOutput{Tags: map[string]string{
			"environment": "preview",
			"owner":       "rendering",
		}}}
		got, err := api.client(t.Context(), t).GetTags(t.Context(), functionARN)
		assertErrorIs(t, err, nil)
		assertEqual(t, "GetTags result", got, map[string]string{
			"environment": "preview",
			"owner":       "rendering",
		})
		assertEqual(t, "ListTags inputs", api.tagInputs, []lambdasdk.ListTagsInput{{
			Resource: awssdk.String(functionARN),
		}})
	})

	t.Run("empty function ARN", func(t *testing.T) {
		api := &fakeAPI{}
		got, err := api.client(t.Context(), t).GetTags(t.Context(), "")
		assertErrorIs(t, err, aws.ErrEmptyFunction)
		assertEqual(t, "GetTags result", got, map[string]string(nil))
		assertEqual(t, "ListTags calls", len(api.tagInputs), 0)
	})
}

func TestFunctionAPIErrors(t *testing.T) {
	for _, tt := range []struct {
		name      string
		operation string
		call      func(*testing.T, *fakeAPI, *Client) error
	}{
		{"GetFunction", "GetFunction", func(t *testing.T, api *fakeAPI, client *Client) error {
			got, err := client.GetFunction(t.Context(), "render")
			assertEqual(t, "GetFunction result", got, (*FunctionInfo)(nil))
			assertEqual(t, "GetFunction calls", len(api.getInputs), 1)
			return err
		}},
		{"DeleteFunction", "DeleteFunction", func(t *testing.T, api *fakeAPI, client *Client) error {
			err := client.DeleteFunction(t.Context(), "render")
			assertEqual(t, "DeleteFunction calls", len(api.deleteInputs), 1)
			return err
		}},
		{"GetTags", "ListTags", func(t *testing.T, api *fakeAPI, client *Client) error {
			got, err := client.GetTags(t.Context(), functionARN)
			assertEqual(t, "GetTags result", got, map[string]string(nil))
			assertEqual(t, "ListTags calls", len(api.tagInputs), 1)
			return err
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Run("not found", func(t *testing.T) {
				api := &fakeAPI{err: &types.ResourceNotFoundException{}}
				err := tt.call(t, api, api.client(t.Context(), t))
				assertErrorIs(t, err, ErrFunctionNotFound)
			})

			t.Run("other API error", func(t *testing.T) {
				cause := errors.New("access denied")
				api := &fakeAPI{err: cause}
				err := tt.call(t, api, api.client(t.Context(), t))
				assertOperationError(t, err, tt.operation, cause)
			})
		})
	}
}
