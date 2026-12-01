package lambda

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/alessiosavi/GoGPUtils/aws"
	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	lambdasdk "github.com/aws/aws-sdk-go-v2/service/lambda"
)

type fakeAPI struct {
	API
	err error

	contexts     []context.Context
	invokeInputs []lambdasdk.InvokeInput
	invokeOutput *lambdasdk.InvokeOutput
	listInputs   []lambdasdk.ListFunctionsInput
	listPages    []listPage
	getInputs    []lambdasdk.GetFunctionInput
	getOutput    *lambdasdk.GetFunctionOutput
	deleteInputs []lambdasdk.DeleteFunctionInput
	tagInputs    []lambdasdk.ListTagsInput
	tagOutput    *lambdasdk.ListTagsOutput
	updateInputs []lambdasdk.UpdateFunctionCodeInput
}

type listPage struct {
	output *lambdasdk.ListFunctionsOutput
	err    error
	cancel context.CancelFunc
}

func (f *fakeAPI) client(wantCtx context.Context, t *testing.T) *Client {
	t.Cleanup(func() {
		for i, got := range f.contexts {
			if got != wantCtx {
				t.Errorf("SDK call %d context = %v, want caller context %v", i+1, got, wantCtx)
			}
		}
	})
	return NewClientWithAPI(f)
}

func (f *fakeAPI) Invoke(ctx context.Context, in *lambdasdk.InvokeInput, _ ...func(*lambdasdk.Options)) (*lambdasdk.InvokeOutput, error) {
	f.contexts = append(f.contexts, ctx)
	f.invokeInputs = append(f.invokeInputs, *in)
	return f.invokeOutput, f.err
}

func (f *fakeAPI) ListFunctions(ctx context.Context, in *lambdasdk.ListFunctionsInput, _ ...func(*lambdasdk.Options)) (*lambdasdk.ListFunctionsOutput, error) {
	f.contexts = append(f.contexts, ctx)
	page := len(f.listInputs)
	// ListFunctions reuses the input, so capture its marker at call time.
	input := *in
	if in.Marker != nil {
		input.Marker = awssdk.String(*in.Marker)
	}
	f.listInputs = append(f.listInputs, input)
	if page >= len(f.listPages) {
		return nil, errors.New("unexpected ListFunctions call")
	}
	reply := f.listPages[page]
	if reply.cancel != nil {
		reply.cancel()
	}
	return reply.output, reply.err
}

func (f *fakeAPI) GetFunction(ctx context.Context, in *lambdasdk.GetFunctionInput, _ ...func(*lambdasdk.Options)) (*lambdasdk.GetFunctionOutput, error) {
	f.contexts = append(f.contexts, ctx)
	f.getInputs = append(f.getInputs, *in)
	return f.getOutput, f.err
}

func (f *fakeAPI) DeleteFunction(ctx context.Context, in *lambdasdk.DeleteFunctionInput, _ ...func(*lambdasdk.Options)) (*lambdasdk.DeleteFunctionOutput, error) {
	f.contexts = append(f.contexts, ctx)
	f.deleteInputs = append(f.deleteInputs, *in)
	return &lambdasdk.DeleteFunctionOutput{}, f.err
}

func (f *fakeAPI) ListTags(ctx context.Context, in *lambdasdk.ListTagsInput, _ ...func(*lambdasdk.Options)) (*lambdasdk.ListTagsOutput, error) {
	f.contexts = append(f.contexts, ctx)
	f.tagInputs = append(f.tagInputs, *in)
	return f.tagOutput, f.err
}

func (f *fakeAPI) UpdateFunctionCode(ctx context.Context, in *lambdasdk.UpdateFunctionCodeInput, _ ...func(*lambdasdk.Options)) (*lambdasdk.UpdateFunctionCodeOutput, error) {
	f.contexts = append(f.contexts, ctx)
	f.updateInputs = append(f.updateInputs, *in)
	return &lambdasdk.UpdateFunctionCodeOutput{}, f.err
}

func assertEqual(t *testing.T, label string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s = %#v, want %#v", label, got, want)
	}
}

func assertErrorIs(t *testing.T, got, want error) {
	t.Helper()
	if !errors.Is(got, want) {
		t.Errorf("error = %v, want an error matching %v", got, want)
	}
}

func assertOperationError(t *testing.T, err error, operation string, cause error) {
	t.Helper()
	got, ok := errors.AsType[*aws.OperationError](err)
	if !ok {
		t.Fatalf("error = %v, want *aws.OperationError", err)
	}
	if got.Service != "lambda" || got.Operation != operation {
		t.Errorf("error operation = %s.%s, want lambda.%s", got.Service, got.Operation, operation)
	}
	assertErrorIs(t, err, cause)
}

func TestNewClient(t *testing.T) {
	t.Run("nil config", func(t *testing.T) {
		client, err := NewClient(nil)
		assertErrorIs(t, err, aws.ErrNilConfig)
		if client != nil {
			t.Errorf("client = %v, want nil", client)
		}
	})

	t.Run("SDK config", func(t *testing.T) {
		const region = "us-west-2"
		client, err := NewClient(&aws.Config{Config: awssdk.Config{Region: region}})
		if err != nil || client == nil {
			t.Fatalf("NewClient() = %v, %v", client, err)
		}
		api, ok := client.API().(*lambdasdk.Client)
		if !ok || api == nil {
			t.Fatalf("API() = %T, want a non-nil *lambda.Client", client.API())
		}
		assertEqual(t, "SDK region", api.Options().Region, region)
	})
}

func TestNewClientWithAPI(t *testing.T) {
	api := &fakeAPI{}
	if got := NewClientWithAPI(api).API(); got != api {
		t.Errorf("API() = %p, want %p", got, api)
	}
}
