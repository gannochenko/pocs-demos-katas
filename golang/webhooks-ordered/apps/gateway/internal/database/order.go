package database

import "time"

type Order struct {
	ID            string `gorm:"primaryKey"`
	Status        string
	TotalCents    int64
	PaidCents     int64
	RefundedCents int64
	LastEventAt   *time.Time
	UpdatedAt     time.Time
}
