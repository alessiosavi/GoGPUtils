package lambda

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/alessiosavi/GoGPUtils/aws"
	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	lambdasdk "github.com/aws/aws-sdk-go-v2/service/lambda"
	"github.com/aws/aws-sdk-go-v2/service/lambda/types"
)

func TestInvoke(t *testing.T) {
	const function = "render"
	const payload = `{"page":2}`

	for _, tt := range []struct {
		name        string
		options     []InvokeOption
		wantType    types.InvocationType
		wantLogType types.LogType
		wantAlias   *string
		statusCode  int32
	}{
		{name: "defaults", wantType: types.InvocationTypeRequestResponse, statusCode: http.StatusOK},
		{
			name:       "invocation type",
			options:    []InvokeOption{WithInvocationType(types.InvocationTypeDryRun)},
			wantType:   types.InvocationTypeDryRun,
			statusCode: http.StatusNoContent,
		},
		{
			name:        "log type",
			options:     []InvokeOption{WithLogType(types.LogTypeTail)},
			wantType:    types.InvocationTypeRequestResponse,
			wantLogType: types.LogTypeTail,
			statusCode:  http.StatusOK,
		},
		{
			name:       "qualifier",
			options:    []InvokeOption{WithQualifier("preview")},
			wantType:   types.InvocationTypeRequestResponse,
			wantAlias:  awssdk.String("preview"),
			statusCode: http.StatusOK,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			api := &fakeAPI{invokeOutput: &lambdasdk.InvokeOutput{
				StatusCode: tt.statusCode,
				Payload:    []byte(`{"rendered":true}`),
			}}
			got, err := api.client(t.Context(), t).Invoke(t.Context(), function, []byte(payload), tt.options...)
			if err != nil {
				t.Fatal(err)
			}
			assertEqual(t, "Invoke inputs", api.invokeInputs, []lambdasdk.InvokeInput{{
				FunctionName:   awssdk.String(function),
				InvocationType: tt.wantType,
				LogType:        tt.wantLogType,
				Qualifier:      tt.wantAlias,
				Payload:        []byte(payload),
			}})
			assertEqual(t, "Invoke result", got, &InvokeResult{
				StatusCode: tt.statusCode,
				Payload:    []byte(`{"rendered":true}`),
			})
		})
	}

	t.Run("maps optional response fields", func(t *testing.T) {
		api := &fakeAPI{invokeOutput: &lambdasdk.InvokeOutput{
			StatusCode:      http.StatusOK,
			Payload:         []byte(`{"errorMessage":"invalid page"}`),
			FunctionError:   awssdk.String("Unhandled"),
			LogResult:       awssdk.String("bG9ncw=="),
			ExecutedVersion: awssdk.String("17"),
		}}
		got, err := api.client(t.Context(), t).Invoke(t.Context(), function, nil)
		if err != nil {
			t.Fatal(err)
		}
		assertEqual(t, "Invoke result", got, &InvokeResult{
			StatusCode:      http.StatusOK,
			Payload:         []byte(`{"errorMessage":"invalid page"}`),
			FunctionError:   "Unhandled",
			LogResult:       "bG9ncw==",
			ExecutedVersion: "17",
		})
		assertEqual(t, "Invoke inputs", api.invokeInputs, []lambdasdk.InvokeInput{{
			FunctionName:   awssdk.String(function),
			InvocationType: types.InvocationTypeRequestResponse,
		}})
	})
}

func TestInvokeErrors(t *testing.T) {
	t.Run("empty function name", func(t *testing.T) {
		api := &fakeAPI{}
		got, err := api.client(t.Context(), t).Invoke(t.Context(), "", nil)
		assertErrorIs(t, err, aws.ErrEmptyFunction)
		assertEqual(t, "Invoke result", got, (*InvokeResult)(nil))
		assertEqual(t, "Invoke calls", len(api.invokeInputs), 0)
	})

	for _, tt := range []struct {
		name  string
		cause error
		want  error
	}{
		{"wrapped exception", fmt.Errorf("request: %w", &types.ResourceNotFoundException{}), ErrFunctionNotFound},
		{"exception message", errors.New("request: ResourceNotFoundException: render"), ErrFunctionNotFound},
		{"function message", errors.New("request: Function not found: render"), ErrFunctionNotFound},
		{"other error", errors.New("request failed"), nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			api := &fakeAPI{err: tt.cause}
			got, err := api.client(t.Context(), t).Invoke(t.Context(), "render", nil)
			if tt.want != nil {
				assertErrorIs(t, err, tt.want)
			} else {
				assertOperationError(t, err, "Invoke", tt.cause)
			}
			assertEqual(t, "Invoke result", got, (*InvokeResult)(nil))
			assertEqual(t, "Invoke calls", len(api.invokeInputs), 1)
		})
	}
}

func TestInvokeResult(t *testing.T) {
	for _, tt := range []struct {
		name          string
		payload       string
		functionError string
		wantPage      int
		wantSyntaxErr bool
	}{
		{name: "valid JSON", payload: `{"page":2}`, wantPage: 2},
		{name: "invalid JSON", payload: `{"page":`, wantSyntaxErr: true},
		{name: "function error", payload: `{"page":1}`, functionError: "Unhandled", wantPage: 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			result := &InvokeResult{
				StatusCode:    http.StatusOK,
				Payload:       []byte(tt.payload),
				FunctionError: tt.functionError,
			}
			var dest struct {
				Page int `json:"page"`
			}
			err := result.Unmarshal(&dest)
			if tt.wantSyntaxErr {
				if _, ok := errors.AsType[*json.SyntaxError](err); !ok {
					t.Errorf("Unmarshal error = %v, want *json.SyntaxError", err)
				}
			} else {
				assertErrorIs(t, err, nil)
				assertEqual(t, "decoded page", dest.Page, tt.wantPage)
			}
			assertEqual(t, "HasError()", result.HasError(), tt.functionError != "")
		})
	}
}

func TestInvokeJSON(t *testing.T) {
	t.Run("marshals payload and forwards options", func(t *testing.T) {
		api := &fakeAPI{invokeOutput: &lambdasdk.InvokeOutput{
			StatusCode: http.StatusOK,
			Payload:    []byte(`{"rendered":true}`),
		}}
		input := map[string]int{"page": 2}
		got, err := api.client(t.Context(), t).InvokeJSON(t.Context(), "render", input,
			WithQualifier("preview"), WithLogType(types.LogTypeTail))
		if err != nil {
			t.Fatal(err)
		}
		assertEqual(t, "Invoke inputs", api.invokeInputs, []lambdasdk.InvokeInput{{
			FunctionName:   awssdk.String("render"),
			InvocationType: types.InvocationTypeRequestResponse,
			LogType:        types.LogTypeTail,
			Qualifier:      awssdk.String("preview"),
			Payload:        []byte(`{"page":2}`),
		}})
		assertEqual(t, "InvokeJSON result", got, &InvokeResult{
			StatusCode: http.StatusOK,
			Payload:    []byte(`{"rendered":true}`),
		})
	})

	t.Run("unmarshalable input", func(t *testing.T) {
		api := &fakeAPI{}
		got, err := api.client(t.Context(), t).InvokeJSON(t.Context(), "render", make(chan int))
		unsupported, ok := errors.AsType[*json.UnsupportedTypeError](err)
		if !ok {
			t.Fatalf("error = %v, want *json.UnsupportedTypeError", err)
		}
		assertOperationError(t, err, "InvokeJSON", unsupported)
		assertEqual(t, "InvokeJSON result", got, (*InvokeResult)(nil))
		assertEqual(t, "Invoke calls", len(api.invokeInputs), 0)
	})
}

func TestInvokeAsync(t *testing.T) {
	cause := errors.New("access denied")
	for _, tt := range []struct {
		name  string
		cause error
	}{
		{name: "accepted"},
		{name: "API error", cause: cause},
	} {
		t.Run(tt.name, func(t *testing.T) {
			api := &fakeAPI{invokeOutput: &lambdasdk.InvokeOutput{StatusCode: http.StatusAccepted}, err: tt.cause}
			err := api.client(t.Context(), t).InvokeAsync(t.Context(), "render", []byte(`{"page":2}`))
			if tt.cause == nil {
				assertErrorIs(t, err, nil)
			} else {
				assertOperationError(t, err, "Invoke", tt.cause)
			}
			assertEqual(t, "Invoke inputs", api.invokeInputs, []lambdasdk.InvokeInput{{
				FunctionName:   awssdk.String("render"),
				InvocationType: types.InvocationTypeEvent,
				Payload:        []byte(`{"page":2}`),
			}})
		})
	}
}
