package orders

import (
	"errors"
	"fmt"

	"google.golang.org/protobuf/types/known/structpb"
)

func OrderToStruct(o Order) (*structpb.Struct, error) {
	m := map[string]any{
		"id":           o.ID,
		"user_id":      o.UserID,
		"created_unix": float64(o.CreatedUnix), // protobuf number is float64
	}
	items := make([]any, 0, len(o.Items))
	for _, it := range o.Items {
		items = append(items, map[string]any{
			"sku": it.SKU,
			"qty": float64(it.Qty),
		})
	}
	m["items"] = items
	return structpb.NewStruct(m)
}

func StructToOrder(st *structpb.Struct) (Order, error) {
	if st == nil {
		return Order{}, errors.New("nil struct")
	}
	f := st.GetFields()

	getStr := func(k string) (string, error) {
		v, ok := f[k]
		if !ok || v == nil {
			return "", fmt.Errorf("missing field %q", k)
		}
		return v.GetStringValue(), nil
	}
	getNum := func(k string) (float64, error) {
		v, ok := f[k]
		if !ok || v == nil {
			return 0, fmt.Errorf("missing field %q", k)
		}
		return v.GetNumberValue(), nil
	}

	id, err := getStr("id")
	if err != nil {
		return Order{}, err
	}
	userID, err := getStr("user_id")
	if err != nil {
		return Order{}, err
	}
	created, _ := getNum("created_unix") // optional on create
	itemsV, ok := f["items"]
	items := []LineItem{}
	if ok && itemsV != nil && itemsV.GetListValue() != nil {
		for _, v := range itemsV.GetListValue().GetValues() {
			sv := v.GetStructValue()
			if sv == nil {
				continue
			}
			sf := sv.GetFields()
			sku := ""
			qty := int32(0)
			if sf["sku"] != nil {
				sku = sf["sku"].GetStringValue()
			}
			if sf["qty"] != nil {
				qty = int32(sf["qty"].GetNumberValue())
			}
			items = append(items, LineItem{SKU: sku, Qty: qty})
		}
	}

	return Order{
		ID:          id,
		UserID:      userID,
		CreatedUnix: int64(created),
		Items:       items,
	}, nil
}
