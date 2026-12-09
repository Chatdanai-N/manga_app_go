package models

import "time"

type MangaOrders struct {
	OrderId        int64      `Gorm:"primary_key;column:order_id" json:"order_id"`
	IdempotencyKey string     `Gorm:"column:idempotency_key" json:"idempotency_key"`
	Username       string     `Gorm:"column:username" json:"username"`
	BookId         int        `Gorm:"column:book_id" json:"book_id"`
	Quantity       int        `Gorm:"column:quantity" json:"quantity"`
	OrderDate      time.Time  `Gorm:"column:order_date" json:"order_date"`
	OrderStatus    string     `Gorm:"column:order_status" json:"order_status"`
	PaymentType    string     `Gorm:"column:payment_type" json:"payment_type"`
	PaymentStatus  string     `Gorm:"column:payment_status" json:"payment_status"`
	UpdatedDate    *time.Time `Gorm:"column:updated_date" json:"updated_date"`
}

func (MangaOrders) TableName() string {
	return "manga_orders"
}
