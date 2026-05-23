package lifecycle

import (
	"github.com/kitechsoftware/ldappy/internal/cli/verify"
	"github.com/kitechsoftware/ldappy/internal/common/shell"
)

var (
	lifecycleRunContext    = shell.RunContext
	lifecycleEchoToContext = shell.EchoToContext
	lifecycleCommandExists = shell.CommandExists
	lifecycleLdapIsActive  = verify.LdapIsActive
)

func resetLifecycleDeps() {
	lifecycleRunContext = shell.RunContext
	lifecycleEchoToContext = shell.EchoToContext
	lifecycleCommandExists = shell.CommandExists
	lifecycleLdapIsActive = verify.LdapIsActive
}
