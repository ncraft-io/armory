package authing

import (
	"context"
	"errors"
	"net/http"

	"github.com/go-kit/kit/endpoint"
	jsoniter "github.com/json-iterator/go"
	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	"github.com/ncraft-io/ncraft/go/pkg/gokit/credential"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

// TransportErrors preserves HTTP error envelopes and supplies gRPC status codes.
// Database/driver errors are never sent verbatim to callers.
func TransportErrors(next endpoint.Endpoint) endpoint.Endpoint {
	return func(ctx context.Context, request interface{}) (interface{}, error) {
		ctx = credential.WithRequestID(ctx)
		response, err := next(ctx, request)
		if err == nil {
			return response, nil
		}
		id := credential.RequestID(ctx)
		if _, ok := metadata.FromIncomingContext(ctx); ok {
			_ = grpc.SetHeader(ctx, metadata.Pairs("x-request-id", id))
		}
		return nil, &transportError{cause: err, body: credential.PublicError(err), requestID: id}
	}
}

type transportError struct {
	requestID string
	cause     error
	body      *core.Error
}

func (e *transportError) Headers() http.Header         { return http.Header{"X-Request-Id": {e.requestID}} }
func (e *transportError) Error() string                { return e.body.Error() }
func (e *transportError) Unwrap() error                { return e.body }
func (e *transportError) Is(target error) bool         { return errors.Is(e.cause, target) }
func (e *transportError) StatusCode() int              { return e.body.StatusCode() }
func (e *transportError) MarshalJSON() ([]byte, error) { return jsoniter.Marshal(e.body) }
func (e *transportError) GRPCStatus() *status.Status {
	return status.New(credential.GRPCCode(e.StatusCode()), e.Error())
}
