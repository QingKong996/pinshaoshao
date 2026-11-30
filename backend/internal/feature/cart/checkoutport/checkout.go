package checkoutport

import (
	"context"
	"errors"

	"pinshaoshao/internal/database"
)

var ErrItemsChanged = errors.New("selected cart items changed")

type Selection struct {
	CartItemID int
	Quantity   int
}

type Item struct {
	SKUID    int
	Quantity int
}

// Checkout exposes the cart writes required by order placement.
type Checkout interface {
	ConsumeSelected(
		ctx context.Context,
		db database.DBTX,
		userID int,
		selections []Selection,
	) ([]Item, error)
}
