package model

// SysDocumentHistory is append-only. Payload is private: detail access must
// be rechecked against the current field and relation settings on every read.
type SysDocumentHistory struct {
	ID        int        `gorm:"primaryKey;autoIncrement:false;type:bigint;index:idx_doc_history,priority:3;comment:履历ID" json:"-"`
	TableID   int        `gorm:"not null;index:idx_doc_history,priority:1;comment:主表ID" json:"-"`
	RecordID  int        `gorm:"not null;index:idx_doc_history,priority:2;comment:单据ID" json:"-"`
	ActorID   int        `gorm:"not null;comment:操作人ID" json:"-"`
	ActorName string     `gorm:"size:128;comment:操作人" json:"-"`
	CreatedAt CustomTime `gorm:"autoCreateTime;comment:操作时间" json:"-"`
	Created   bool       `gorm:"not null;comment:新建单据" json:"-"`
	Payload   string     `gorm:"column:history_payload;type:text;not null;comment:单据字段变更" json:"-"`
}
