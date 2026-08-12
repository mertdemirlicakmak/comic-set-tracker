package server

import (
	"context"
	"errors"
	"log/slog"

	"connectrpc.com/connect"
)

// errorLogInterceptor is the single handling point for internal errors: it
// logs the cause against the request id and the procedure, then replaces the
// message so a wrapped SQL string never reaches the client.
//
// Without it a CodeInternal goes to the CLIENT and to no log at all —
// loggingMiddleware records only method/path/status/duration/request_id, and
// connect puts err.Error() in the response body. That fails spec §9's "a
// failing test traces to a server-side line" for exactly the errors that need
// it most. Handlers return errors; they never log.
//
// Client-visible codes pass through untouched: they carry their ErrorDetail
// and are already traceable through the request log line.
func errorLogInterceptor(logger *slog.Logger) connect.UnaryInterceptorFunc {
	return func(next connect.UnaryFunc) connect.UnaryFunc {
		return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
			resp, err := next(ctx, req)
			if err == nil || connect.CodeOf(err) != connect.CodeInternal {
				return resp, err
			}

			logger.LogAttrs(ctx, slog.LevelError, "rpc internal error",
				slog.String("procedure", req.Spec().Procedure),
				slog.String("request_id", requestIDFromContext(ctx)),
				slog.String("error", err.Error()),
			)
			return resp, connect.NewError(connect.CodeInternal, errors.New("internal error"))
		}
	}
}
