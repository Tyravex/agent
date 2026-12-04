package software

import "context"

type progressKey struct{}

func WithProgress(ctx context.Context, report func(string, int)) context.Context {
	return context.WithValue(ctx, progressKey{}, report)
}
func Report(ctx context.Context, phase string, percent int) {
	if report, ok := ctx.Value(progressKey{}).(func(string, int)); ok {
		report(phase, percent)
	}
}
