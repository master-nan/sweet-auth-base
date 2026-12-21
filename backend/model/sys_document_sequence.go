package model

// SysDocumentSequence belongs to this database, never to a design snapshot.
type SysDocumentSequence struct {
	TableID   int    `gorm:"primaryKey;autoIncrement:false"`
	FieldID   int    `gorm:"primaryKey;autoIncrement:false"`
	Period    string `gorm:"primaryKey;size:8"`
	LastValue int64  `gorm:"not null"`
}
