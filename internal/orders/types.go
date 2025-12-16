package orders

import "time"

type LineItem struct {
	SKU string `json:"sku"`
	Qty int32  `json:"qty"`
}

type Order struct {
	ID          string     `json:"id"`
	UserID      string     `json:"user_id"`
	CreatedUnix int64      `json:"created_unix"`
	Items       []LineItem `json:"items"`
}

func NewOrder(id, userID string, items []LineItem) Order {
	return Order{
		ID:          id,
		UserID:      userID,
		CreatedUnix: time.Now().Unix(),
		Items:       items,
	}
}
