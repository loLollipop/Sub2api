package service

import "context"

type accountSchedulingOverrideKey struct{}

// WithAccountSchedulingPreserved marks an ordinary admin edit whose status and
// scheduling snapshot must give way to concurrent scheduling decisions.
func WithAccountSchedulingPreserved(ctx context.Context) context.Context {
	return context.WithValue(ctx, accountSchedulingOverrideKey{}, false)
}

// WithAccountSchedulingOverride marks an explicit scheduling decision at an
// authorized admin service entry. Visibility scopes do not imply this intent.
func WithAccountSchedulingOverride(ctx context.Context) context.Context {
	return context.WithValue(ctx, accountSchedulingOverrideKey{}, true)
}

// AccountSchedulingOverrideFromContext lets persistence distinguish explicit
// admin changes from background recovery and ordinary account edits.
func AccountSchedulingOverrideFromContext(ctx context.Context) bool {
	override, _ := ctx.Value(accountSchedulingOverrideKey{}).(bool)
	return override
}

// AccountSchedulingPreservedFromContext marks an admin edit that did not
// explicitly change status or scheduling, so its snapshot cannot undo a pause.
func AccountSchedulingPreservedFromContext(ctx context.Context) bool {
	override, present := ctx.Value(accountSchedulingOverrideKey{}).(bool)
	return present && !override
}
