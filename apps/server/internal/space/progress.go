package space

import "context"

type progressKey struct{}

// WithProgress returns a context whose long copies (a trash move across volumes) report the bytes they have copied
// to f after each chunk. Background jobs use it to show their progress.
func WithProgress(ctx context.Context, f func(n int64)) context.Context {
	return context.WithValue(ctx, progressKey{}, f)
}

// ProgressFrom returns the callback set by WithProgress, or nil.
func ProgressFrom(ctx context.Context) func(n int64) {
	f, _ := ctx.Value(progressKey{}).(func(n int64))
	return f
}
