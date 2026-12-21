package model

import "time"

// SysWriteReceipt is private to low-code writes. Neither request bodies nor
// imported rows are retained. A visible receipt always means a committed write.
type SysWriteReceipt struct {
	Identity    string `gorm:"primaryKey;size:64" json:"-"`
	PayloadHash string `gorm:"size:64;not null" json:"-"`
	TableID     int    `gorm:"not null"`
	ActorID     int    `gorm:"not null"`
	Kind        string `gorm:"size:16;not null"`
	RecordID    int
	CreatedAt   time.Time
}
