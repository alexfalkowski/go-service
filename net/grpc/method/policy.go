package method

import (
	"github.com/alexfalkowski/go-service/v4/transport/auth"
	"google.golang.org/grpc"
)

// NewPolicy constructs a method policy.
func NewPolicy() *Policy {
	return &Policy{
		operations:  map[string]struct{}{},
		methodAuth:  map[string]auth.Policy{},
		serviceAuth: map[string]auth.Policy{},
	}
}

// Policy stores gRPC full-method behavior used by server middleware.
//
// Populate Policy during service registration before the server starts. See
// the package documentation for the middleware behavior of each classification.
type Policy struct {
	operations  map[string]struct{}
	methodAuth  map[string]auth.Policy
	serviceAuth map[string]auth.Policy
}

// Operation marks name as an operation unless an explicit token kind is required.
// See [Policy.IsOperation] for precedence and the package documentation for exemptions.
func (p *Policy) Operation(name string) {
	p.operations[name] = struct{}{}
}

// OperationService marks every unary and stream method in desc as an operation method.
//
// See [Policy.Operation] for the middleware consequences.
func (p *Policy) OperationService(desc *grpc.ServiceDesc) {
	for _, method := range desc.Methods {
		p.Operation(fullMethodName(desc.ServiceName, method.MethodName))
	}
	for _, stream := range desc.Streams {
		p.Operation(fullMethodName(desc.ServiceName, stream.StreamName))
	}
}

// SetAuth overrides the service credential and permission for a full method name.
// The last call wins. Only the first permission is used. Omit it for [auth.None].
// Without a nonblank permission, the gRPC transport denies access to a protected method.
func (p *Policy) SetAuth(name string, kind auth.Kind, permissions ...string) {
	p.methodAuth[name] = auth.NewPolicy(kind, permissions...)
}

// SetServiceAuth sets the default credential and permission for all unary and
// streaming methods in desc. Individual overrides take precedence in either order.
// The same permission rules as [Policy.SetAuth] apply.
func (p *Policy) SetServiceAuth(desc *grpc.ServiceDesc, kind auth.Kind, permissions ...string) {
	policy := auth.NewPolicy(kind, permissions...)
	for _, method := range desc.Methods {
		p.serviceAuth[fullMethodName(desc.ServiceName, method.MethodName)] = policy
	}
	for _, stream := range desc.Streams {
		p.serviceAuth[fullMethodName(desc.ServiceName, stream.StreamName)] = policy
	}
}

// AuthKind returns the method override, the service setting, or [auth.None].
func (p *Policy) AuthKind(name string) auth.Kind {
	return p.resolveAuth(name).Kind
}

// Permission returns the method or service permission, or an empty string for public methods.
func (p *Policy) Permission(name string) string {
	return p.resolveAuth(name).Permission
}

// IsOperation reports whether name has operation exemptions. An explicit token
// requirement takes precedence regardless of registration order.
func (p *Policy) IsOperation(name string) bool {
	_, ok := p.operations[name]
	return ok && p.IsUnauthenticated(name)
}

// IsUnauthenticated reports whether name selects [auth.None].
func (p *Policy) IsUnauthenticated(name string) bool {
	return p.AuthKind(name) == auth.None
}

func (p *Policy) resolveAuth(name string) auth.Policy {
	if policy, ok := p.methodAuth[name]; ok {
		return policy
	}
	return p.serviceAuth[name]
}

func fullMethodName(service, method string) string {
	return "/" + service + "/" + method
}
