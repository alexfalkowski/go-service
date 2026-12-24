package grpc

import (
	"github.com/alexfalkowski/go-service/v3/net/grpc"
	"github.com/alexfalkowski/go-service/v3/net/grpc/codes"
	"github.com/alexfalkowski/go-service/v3/net/grpc/meta"
	"github.com/alexfalkowski/go-service/v3/net/grpc/status"
	"github.com/alexfalkowski/go-service/v3/runtime"
	"github.com/alexfalkowski/go-service/v3/transport/grpc/recovery"
	"github.com/alexfalkowski/go-service/v3/transport/grpc/telemetry/logger"
	"github.com/alexfalkowski/go-service/v3/transport/grpc/token"
)

func unaryServerOption(params ServerParams, interceptors ...grpc.UnaryServerInterceptor) grpc.ServerOption {
	uis := []grpc.UnaryServerInterceptor{
		recovery.NewServer(recoveryHandler).UnaryInterceptor(),
		meta.NewServer(params.MethodPolicy, params.UserAgent, params.Version, params.ID, params.Limit).UnaryInterceptor(),
		grpc.TimeoutUnaryServerInterceptor(params.Config.GetTimeout()),
	}

	if params.Logger != nil {
		uis = append(uis, logger.NewServer(params.MethodPolicy, params.Logger).UnaryInterceptor())
	}

	uis = append(uis, recovery.NewServer(recoveryHandler).UnaryInterceptor())

	if params.Verifier != nil {
		uis = append(uis, token.NewServer(params.MethodPolicy, params.Verifier, nil).UnaryInterceptor())
	}

	if params.Limiter != nil {
		uis = append(uis, params.Limiter.UnaryInterceptor())
	}

	if params.Access != nil {
		uis = append(uis, token.NewServer(params.MethodPolicy, nil, params.Access).UnaryAccessInterceptor())
	}

	uis = append(uis, interceptors...)

	return grpc.ChainUnaryInterceptor(uis...)
}

func streamServerOption(params ServerParams, interceptors ...grpc.StreamServerInterceptor) grpc.ServerOption {
	sis := []grpc.StreamServerInterceptor{
		recovery.NewServer(recoveryHandler).StreamInterceptor(),
		meta.NewServer(params.MethodPolicy, params.UserAgent, params.Version, params.ID, params.Limit).StreamInterceptor(),
	}

	if params.Logger != nil {
		sis = append(sis, logger.NewServer(params.MethodPolicy, params.Logger).StreamInterceptor())
	}

	sis = append(sis, recovery.NewServer(recoveryHandler).StreamInterceptor())

	if params.Verifier != nil {
		sis = append(sis, token.NewServer(params.MethodPolicy, params.Verifier, nil).StreamInterceptor())
	}

	if params.Limiter != nil {
		sis = append(sis, params.Limiter.StreamInterceptor())
	}

	if params.Access != nil {
		sis = append(sis, token.NewServer(params.MethodPolicy, nil, params.Access).StreamAccessInterceptor())
	}

	sis = append(sis, interceptors...)

	return grpc.ChainStreamInterceptor(sis...)
}

func recoveryHandler(value any) error {
	return status.SafeError(codes.Internal, runtime.ConvertRecover(value))
}
