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

func unaryServerOption(params ServerParams, auth *token.Server) grpc.ServerOption {
	uis := []grpc.UnaryServerInterceptor{
		recovery.NewServer(recoveryHandler).UnaryInterceptor(),
		meta.NewServer(params.MethodPolicy, params.UserAgent, params.Version, params.ID, params.Limit).UnaryInterceptor(),
		grpc.TimeoutUnaryServerInterceptor(params.Config.GetTimeout()),
	}

	if params.Logger != nil {
		uis = append(uis, logger.NewServer(params.MethodPolicy, params.Logger).UnaryInterceptor())
	}

	uis = append(uis, recovery.NewServer(recoveryHandler).UnaryInterceptor(), auth.UnaryInterceptor())
	if params.Limiter != nil {
		uis = append(uis, params.Limiter.UnaryInterceptor())
	}
	uis = append(uis, auth.UnaryAccessInterceptor())
	uis = append(uis, params.Unary...)

	return grpc.ChainUnaryInterceptor(uis...)
}

func streamServerOption(params ServerParams, auth *token.Server) grpc.ServerOption {
	sis := []grpc.StreamServerInterceptor{
		recovery.NewServer(recoveryHandler).StreamInterceptor(),
		meta.NewServer(params.MethodPolicy, params.UserAgent, params.Version, params.ID, params.Limit).StreamInterceptor(),
	}

	if params.Logger != nil {
		sis = append(sis, logger.NewServer(params.MethodPolicy, params.Logger).StreamInterceptor())
	}

	sis = append(sis, recovery.NewServer(recoveryHandler).StreamInterceptor(), auth.StreamInterceptor())
	if params.Limiter != nil {
		sis = append(sis, params.Limiter.StreamInterceptor())
	}
	sis = append(sis, auth.StreamAccessInterceptor())
	sis = append(sis, params.Stream...)

	return grpc.ChainStreamInterceptor(sis...)
}

func recoveryHandler(value any) error {
	return status.SafeError(codes.Internal, runtime.ConvertRecover(value))
}
