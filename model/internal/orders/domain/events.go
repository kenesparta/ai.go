package domain

import (
	"time"

	"example.com/model/internal/sharedkernel"
)

// OrderEvent is the sealed set of domain facts recorded by Order transitions.
// Events carry no json tags; adapters project them into outbox DTOs.
type OrderEvent interface {
	orderEvent()
}

// OrderPlaced records the placement of a new Order.
type OrderPlaced struct {
	OrderID    OrderID
	CustomerID sharedkernel.UserID
	OccurredAt time.Time
}

func (OrderPlaced) orderEvent() {}

// OrderConfirmed records staff confirmation of a placed Order.
type OrderConfirmed struct {
	OrderID    OrderID
	OccurredAt time.Time
}

func (OrderConfirmed) orderEvent() {}

// OrderShipped records shipment of a confirmed Order.
type OrderShipped struct {
	OrderID    OrderID
	OccurredAt time.Time
}

func (OrderShipped) orderEvent() {}

// OrderCancelled records cancellation of an Order.
type OrderCancelled struct {
	OrderID    OrderID
	OccurredAt time.Time
}

func (OrderCancelled) orderEvent() {}
