package method

import (
	"github.com/alexfalkowski/go-service/v3/token"
	"google.golang.org/grpc"
)

// NewPolicy constructs a method policy.
func NewPolicy() *Policy {
	return &Policy{
		operations:  map[string]struct{}{},
		methodAuth:  map[string]token.Kind{},
		serviceAuth: map[string]token.Kind{},
	}
}

// Policy stores gRPC full-method behavior used by server middleware.
//
// Populate Policy during service registration before the server starts. See
// the package documentation for the middleware behavior of each classification.
type Policy struct {
	operations  map[string]struct{}
	methodAuth  map[string]token.Kind
	serviceAuth map[string]token.Kind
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

// SetAuth selects authentication for a full method name, overriding [Policy.SetServiceAuth].
// The last call wins. Use [token.Inherit] to restore the transport policy.
func (p *Policy) SetAuth(name string, kind token.Kind) {
	p.methodAuth[name] = kind
}

// SetServiceAuth sets the default for every unary and streaming method in desc.
// The last service setting wins without changing individual method overrides.
func (p *Policy) SetServiceAuth(desc *grpc.ServiceDesc, kind token.Kind) {
	for _, method := range desc.Methods {
		p.serviceAuth[fullMethodName(desc.ServiceName, method.MethodName)] = kind
	}
	for _, stream := range desc.Streams {
		p.serviceAuth[fullMethodName(desc.ServiceName, stream.StreamName)] = kind
	}
}

// AuthKind returns the method override, the service setting, or [token.Inherit].
func (p *Policy) AuthKind(name string) token.Kind {
	if kind, ok := p.methodAuth[name]; ok {
		return kind
	}
	return p.serviceAuth[name]
}

// IsOperation reports whether name has operation exemptions. An explicit token
// requirement takes precedence regardless of registration order.
func (p *Policy) IsOperation(name string) bool {
	_, ok := p.operations[name]
	return ok && !p.AuthKind(name).IsTokenRequired()
}

// IsUnauthenticated reports whether name selects [token.None].
func (p *Policy) IsUnauthenticated(name string) bool {
	return p.AuthKind(name) == token.None
}

func fullMethodName(service, method string) string {
	return "/" + service + "/" + method
}
