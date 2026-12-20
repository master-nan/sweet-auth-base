package model

// SysDesignVersion is append-only. Never return the stored snapshot directly:
// it contains local identifiers and field settings, not a portable package.
type SysDesignVersion struct {
	Basic
	TableID  int    `gorm:"not null;uniqueIndex:uni_design_version,priority:1;comment:业务表" json:"-"`
	Number   int    `gorm:"not null;uniqueIndex:uni_design_version,priority:2;comment:表内版本号" json:"number"`
	Reason   string `gorm:"size:24;not null;comment:版本来源" json:"reason"`
	Note     string `gorm:"size:120;comment:版本说明" json:"note"`
	Source   int    `gorm:"comment:恢复自版本" json:"source"`
	Digest   string `gorm:"size:64;not null;comment:快照校验值" json:"-"`
	Snapshot string `gorm:"type:text;not null;comment:单据配置快照" json:"-"`
}
