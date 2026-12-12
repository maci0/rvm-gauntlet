package cli

import "context"

func (*App) managedJob(context.Context, string, []string) error { return errManagedNomad }
