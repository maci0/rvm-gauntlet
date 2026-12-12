package cli

import "context"

func (*App) drainNomad(context.Context, string) error { return errManagedNomad }
