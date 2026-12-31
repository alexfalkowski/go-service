package access

import (
	_ "embed"

	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/errors"
	"github.com/alexfalkowski/go-service/v4/meta"
	"github.com/alexfalkowski/go-service/v4/os"
	"github.com/casbin/casbin/v2"
	"github.com/casbin/casbin/v2/model"
	persist "github.com/casbin/casbin/v2/persist/string-adapter"
)

// ErrAccessDenied is returned by transport integrations when a policy denies access.
var ErrAccessDenied = errors.New("access: transport policy denied")

//go:embed rbac.conf
var rbacModel string

// Controller checks named permissions for verified callers.
type Controller interface {
	// HasAccess reports whether the verified subject in ctx holds permission.
	HasAccess(ctx context.Context, permission string) (bool, error)
}

// NewController loads the configured policy into the embedded RBAC model.
// It rejects scoped role memberships because the model grants roles globally.
// A nil configuration returns a nil controller and no error.
func NewController(cfg *Config, fs *os.FS) (Controller, error) {
	if !cfg.IsEnabled() {
		return nil, nil
	}

	policy, err := cfg.GetPolicy(fs)
	if err != nil {
		return nil, err
	}

	model, err := model.NewModelFromString(rbacModel)
	if err != nil {
		return nil, err
	}

	enforcer, err := casbin.NewEnforcer(model, persist.NewAdapter(policy))
	if err != nil {
		return nil, err
	}

	// Casbin keeps extra fields in the policy but drops them when linking roles.
	memberships, err := enforcer.GetGroupingPolicy()
	if err != nil {
		return nil, err
	}
	for _, membership := range memberships {
		if len(membership) > 2 {
			return nil, errors.New("access: role memberships must contain only a subject and a role")
		}
	}

	return &CasbinController{enforcer: enforcer}, nil
}

// CasbinController is a Controller backed by a Casbin enforcer.
//
// It owns the enforcer used to evaluate access checks while exposing only the
// Controller interface used by go-service.
type CasbinController struct {
	enforcer *casbin.Enforcer
}

// HasAccess checks direct and inherited grants for the verified subject.
func (c *CasbinController) HasAccess(ctx context.Context, permission string) (bool, error) {
	return c.enforcer.Enforce(meta.UserID(ctx).Value(), permission)
}
