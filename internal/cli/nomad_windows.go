package cli

import (
	"context"

	"github.com/maci0/sortie/internal/session"
)

const supervisor = "sortie-nomad-supervisor"

func superviseNomad(context.Context, []string) int { return 1 }
func (*App) ensureNomad(context.Context, string) error {
	return errManagedNomad
}
func (*App) nomadControl(context.Context, bool) (nomadResult, error) {
	return nomadResult{}, errManagedNomad
}

func (*App) secureNomadWorkerReady(context.Context, *session.Session, nomadSecurity) (bool, error) {
	return false, errManagedNomad
}
