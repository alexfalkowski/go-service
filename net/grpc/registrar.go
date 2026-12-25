package grpc

import "github.com/alexfalkowski/go-service/v4/transport/auth"

// NewRegistrar constructs a gRPC registrar that can attach method policy while registering services.
func NewRegistrar(registrar ServiceRegistrar, policy *MethodPolicy) *Registrar {
	return &Registrar{registrar: registrar, policy: policy}
}

// Registrar wraps a gRPC service registrar with repository method policy.
type Registrar struct {
	registrar ServiceRegistrar
	policy    *MethodPolicy
}

// RegisterService registers desc with the wrapped registrar.
func (r *Registrar) RegisterService(desc *ServiceDesc, impl any) {
	r.registrar.RegisterService(desc, impl)
}

// RegisterOperationService marks every method in desc as an operation and registers the service.
//
// An explicit token requirement overrides the operation exemption.
// Operation methods skip server request logs, spans, and metrics. They bypass
// transport token verification and access control. Unary operations also bypass metadata extraction and limiting,
// while operation streams retain metadata extraction and stream limiting. Use
// this for operational services such as the standard gRPC health service, not
// for ordinary application RPCs.
func (r *Registrar) RegisterOperationService(desc *ServiceDesc, impl any) {
	r.policy.OperationService(desc)
	r.RegisterService(desc, impl)
}

// RegisterUnauthenticatedService registers desc with [auth.None] as the service default.
//
// Individual method settings take precedence. Other methods bypass token verification and access control while retaining
// normal metadata extraction, logging, and limiting.
func (r *Registrar) RegisterUnauthenticatedService(desc *ServiceDesc, impl any) {
	r.policy.SetServiceAuth(desc, auth.None)
	r.RegisterService(desc, impl)
}
