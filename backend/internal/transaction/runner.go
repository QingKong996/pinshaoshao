package transaction

import "context"

type Runner interface {
	WithinTx(ctx context.Context, run func(context.Context) error) error
}
