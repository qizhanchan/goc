// Orders service demo, Go version. main.goc is the same program in the new
// syntax; both must print the same output.
//
// The point of comparison is everything Go needs because it has only zero
// values: pointer fields for "absent" or null, hand-written JSON for a sum
// type, and a map of pointers to update an element in place.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

type Address struct {
	City string `json:"city"`
}

type Customer struct {
	Name    string   `json:"name"`
	Address *Address `json:"address,omitempty"` // pointer only to mean "absent"
}

type Item struct {
	SKU   string  `json:"sku"`
	Qty   int     `json:"qty"`
	Price float64 `json:"price"`
}

type Shipment struct {
	Carrier  string `json:"carrier"`
	Tracking string `json:"tracking"`
}

type Cancel struct {
	Reason string `json:"reason"`
}

// Status is one of Pending, Paid, Shipped (with a Shipment) or Cancelled
// (with a Cancel). Go has no sum type: the variant is a string and the
// payloads are pointers that must agree with it.
type Status struct {
	Kind      string
	Shipment  *Shipment
	Cancelled *Cancel
}

// JSON: plain variants are strings, variants with data are {"Name": data}.
func (s Status) MarshalJSON() ([]byte, error) {
	switch s.Kind {
	case "Shipped":
		return json.Marshal(map[string]*Shipment{"Shipped": s.Shipment})
	case "Cancelled":
		return json.Marshal(map[string]*Cancel{"Cancelled": s.Cancelled})
	}
	return json.Marshal(s.Kind)
}

func (s *Status) UnmarshalJSON(b []byte) error {
	var name string
	if err := json.Unmarshal(b, &name); err == nil {
		switch name {
		case "Pending", "Paid":
			*s = Status{Kind: name}
			return nil
		}
		return fmt.Errorf("unknown status %q", name)
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(b, &obj); err != nil {
		return err
	}
	if raw, ok := obj["Shipped"]; ok {
		var sh Shipment
		if err := json.Unmarshal(raw, &sh); err != nil {
			return err
		}
		*s = Status{Kind: "Shipped", Shipment: &sh}
		return nil
	}
	if raw, ok := obj["Cancelled"]; ok {
		var c Cancel
		if err := json.Unmarshal(raw, &c); err != nil {
			return err
		}
		*s = Status{Kind: "Cancelled", Cancelled: &c}
		return nil
	}
	return errors.New("unknown status object")
}

type Order struct {
	ID       int       `json:"id"`
	Customer *Customer `json:"customer,omitempty"`
	Items    []Item    `json:"items"`
	Discount *float64  `json:"discount,omitempty"` // 0 and "no discount" differ
	Note     *string   `json:"note,omitempty"`
	Status   Status    `json:"status"`
}

// A null field clears the value.
type OrderPatch struct {
	Discount *float64 `json:"discount"`
	Note     *string  `json:"note"`
}

// Apply sets the fields named in mask. Which fields a PATCH changes comes
// with the request (an update mask, as in Google APIs), not from the body.
func (o *Order) Apply(p OrderPatch, mask string) {
	for _, f := range strings.Split(mask, ",") {
		switch f {
		case "discount":
			o.Discount = p.Discount
		case "note":
			o.Note = p.Note
		}
	}
}

type NotFound struct {
	ID int
}

func (e NotFound) Error() string { return fmt.Sprintf("order %d not found", e.ID) }

type Store struct {
	orders []Order
	byID   map[int]int
}

func (s *Store) Find(id int) *Order {
	i, ok := s.byID[id]
	if !ok {
		return nil
	}
	return &s.orders[i]
}

func (s *Store) Ship(id int, carrier, tracking string) error {
	o := s.Find(id)
	if o == nil {
		return fmt.Errorf("ship: %w", NotFound{ID: id})
	}
	o.Status = Status{Kind: "Shipped", Shipment: &Shipment{Carrier: carrier, Tracking: tracking}}
	return nil
}

type Stat struct {
	Count int
	Total float64
}

func city(o *Order) string {
	if o.Customer == nil || o.Customer.Address == nil {
		return "unknown"
	}
	return o.Customer.Address.City
}

func total(o *Order) float64 {
	sum := 0.0
	for _, it := range o.Items {
		sum += float64(it.Qty) * it.Price
	}
	if o.Discount != nil {
		sum *= 1 - *o.Discount
	}
	return sum
}

func describe(s Status) string {
	switch s.Kind {
	case "Pending":
		return "pending"
	case "Paid":
		return "paid"
	case "Shipped":
		return "shipped by " + s.Shipment.Carrier + " (" + s.Shipment.Tracking + ")"
	case "Cancelled":
		return "cancelled: " + s.Cancelled.Reason
	}
	return "?" // the compiler can't know the cases above are all of them
}

func show(o *Order) {
	discount := "none"
	if o.Discount != nil {
		discount = fmt.Sprint(*o.Discount)
	}
	note := "-"
	if o.Note != nil {
		note = *o.Note
	}
	fmt.Printf("#%d city=%s total=%.2f discount=%s note=%s status=%s\n",
		o.ID, city(o), total(o), discount, note, describe(o.Status))
}

// Notifier is implemented by *Email and *SMS. A parameter of interface type
// borrows the object.
type Notifier interface {
	Notify(id int, msg string) error
	Name() string
}

type Email struct {
	Sent int
}

func (e *Email) Notify(id int, msg string) error {
	e.Sent++
	fmt.Printf("email #%d: %s\n", id, msg)
	return nil
}

func (e *Email) Name() string { return "email" }

type SMS struct {
	Limit int
}

func (s *SMS) Notify(id int, msg string) error {
	if len(msg) > s.Limit {
		return fmt.Errorf("sms: message too long (%d > %d)", len(msg), s.Limit)
	}
	fmt.Printf("sms #%d: %s\n", id, msg)
	return nil
}

func (s *SMS) Name() string { return "sms" }

func notify(n Notifier, o *Order) {
	msg := "order " + describe(o.Status)
	if err := n.Notify(o.ID, msg); err != nil {
		fmt.Println(n.Name(), "failed:", err)
	}
	switch v := n.(type) {
	case *Email:
		fmt.Println("emails sent:", v.Sent)
	case *SMS:
		fmt.Println("sms limit:", v.Limit)
	}
}

const input = `[
 {"id": 1, "customer": {"name": "Ann", "address": {"city": "Paris"}},
  "items": [{"sku": "A1", "qty": 2, "price": 9.5}], "discount": 0, "status": "Paid"},
 {"id": 2, "customer": {"name": "Bob"},
  "items": [{"sku": "B7", "qty": 1, "price": 120}, {"sku": "C3", "qty": 3, "price": 2.25}],
  "note": "leave at door", "status": "Pending"},
 {"id": 3, "items": [], "note": null,
  "status": {"Cancelled": {"reason": "out of stock"}}}
]`

func main() {
	var orders []Order
	if err := json.Unmarshal([]byte(input), &orders); err != nil {
		fmt.Println("decode:", err)
		return
	}
	store := Store{orders: orders, byID: map[int]int{}}
	for i := range store.orders {
		store.byID[store.orders[i].ID] = i
		show(&store.orders[i])
	}

	fmt.Println("-- patch")
	masks := []string{"", "discount,note", "note"}
	patches := []string{`{}`, `{"discount": 0.1, "note": null}`, `{"note": "gift"}`}
	for i, raw := range patches {
		var p OrderPatch
		if err := json.Unmarshal([]byte(raw), &p); err != nil {
			fmt.Println("patch:", err)
			return
		}
		store.orders[i].Apply(p, masks[i])
		show(&store.orders[i])
	}

	fmt.Println("-- stats")
	stats := map[string]Stat{}
	for i := range store.orders {
		o := &store.orders[i]
		s := stats[city(o)] // Go can't write stats[c].Count++: copy out, change, store back
		s.Count++
		s.Total += total(o)
		stats[city(o)] = s
	}
	for _, c := range []string{"Paris", "unknown"} {
		fmt.Printf("%s: %d orders, %.2f\n", c, stats[c].Count, stats[c].Total)
	}

	fmt.Println("-- ship")
	for _, id := range []int{2, 9} {
		if err := store.Ship(id, "UPS", "1Z999"); err != nil {
			var nf NotFound
			if errors.As(err, &nf) {
				fmt.Println("error:", err, "| missing id", nf.ID)
				continue
			}
			fmt.Println("error:", err)
			continue
		}
		show(store.Find(id))
	}

	fmt.Println("-- notify")
	email := Email{}
	sms := SMS{Limit: 20}
	for i := range store.orders {
		notify(&email, &store.orders[i])
		notify(&sms, &store.orders[i])
	}

	fmt.Println("-- encode")
	for i := range store.orders {
		b, err := json.Marshal(&store.orders[i])
		if err != nil {
			fmt.Println("encode:", err)
			return
		}
		fmt.Println(strings.TrimSpace(string(b)))
	}
}
