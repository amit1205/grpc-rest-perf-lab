package orders

import "testing"

func TestStorePutGet(t *testing.T) {
	s := NewStore()
	o := NewOrder("1", "u1", []LineItem{{SKU: "s", Qty: 1}})
	s.Put(o)

	got, err := s.Get("1")
	if err != nil { t.Fatalf("Get: %v", err) }
	if got.ID != "1" || got.UserID != "u1" { t.Fatalf("unexpected: %+v", got) }
}
