package grpcserver

import (
	"context"
	"log"
	"time"

	"github.com/you/grpc-rest-perf-lab/internal/obs"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func LoggingUnary() grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		start := time.Now()
		resp, err := handler(ctx, req)
		st := status.Convert(err)
		code := st.Code()
		if err != nil {
			log.Printf("[grpc] %s code=%s dur=%s err=%v", info.FullMethod, code.String(), time.Since(start), err)
		} else {
			log.Printf("[grpc] %s code=%s dur=%s", info.FullMethod, code.String(), time.Since(start))
		}
		obs.GRPCUnaryLatency.WithLabelValues(info.FullMethod, code.String()).Observe(time.Since(start).Seconds())
		return resp, err
	}
}

func EnforceDeadline(max time.Duration) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		// If client didn't set deadline, apply a max
		if _, ok := ctx.Deadline(); !ok && max > 0 {
			var cancel context.CancelFunc
			ctx, cancel = context.WithTimeout(ctx, max)
			defer cancel()
		}
		resp, err := handler(ctx, req)
		if err != nil && status.Code(err) == codes.DeadlineExceeded {
			return nil, status.Error(codes.DeadlineExceeded, "deadline exceeded")
		}
		return resp, err
	}
}
