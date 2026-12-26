package model

// Each action has a private append-only chain per recipient. Two requests
// observing the same previous receipt cannot both append a new decision.
type SysReminderReceipt struct {
	ID         int64  `gorm:"primaryKey;autoIncrement:false;type:bigint"`
	UserID     int    `gorm:"not null;uniqueIndex:idx_reminder_chain"`
	TableID    int    `gorm:"not null;uniqueIndex:idx_reminder_chain"`
	RecordID   int    `gorm:"not null;uniqueIndex:idx_reminder_chain"`
	Action     string `gorm:"size:64;not null;uniqueIndex:idx_reminder_chain"`
	PreviousID int64  `gorm:"not null;uniqueIndex:idx_reminder_chain"`
	Incident   string `gorm:"not null"`
	Decision   string `gorm:"size:12;not null"`
	HandledAt  int64  `gorm:"not null"`
	UntilTime  int64  `gorm:"not null"`
}
