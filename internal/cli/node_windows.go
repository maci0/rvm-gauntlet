package cli

import "context"

func (*App) managedNode(context.Context, string, []string) error { return errManagedNomad }
