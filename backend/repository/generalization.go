/**
 * @Author: Nan
 * @Date: 2024/6/13 下午11:33
 */

package repository

import (
	"backend/dto/request"
	"backend/internal/datapermission"
	"backend/model"
	"context"

	"gorm.io/gorm"
)

type GeneralizationListResult struct {
	Data  []map[string]interface{} `json:"data"`
	Total int                      `json:"total"`
}

// GeneralizationPermission 将服务端构建的 Adapter 执行结果传入 Repository。
// 客户端请求 DTO 无法填充此字段。
type GeneralizationPermission struct {
	AdapterExecution *datapermission.AdapterExecution
}

type GeneralizationRepository interface {
	Query(context.Context, *request.Basic, model.SysTable) (GeneralizationListResult, error)
	GetById(context.Context, model.SysTable, int) (map[string]interface{}, error)
	Create(context.Context, model.SysTable, map[string]interface{}) error
	RowExists(context.Context, model.SysTable, int) (bool, error)
	Update(context.Context, model.SysTable, int, map[string]interface{}) error
	SoftDelete(context.Context, model.SysTable, int, map[string]interface{}) error
	HardDelete(context.Context, model.SysTable, int) error
}

type DocumentSummary struct {
	Count    int64  `json:"count"`
	Quantity string `json:"quantity,omitempty"`
	Amount   string `json:"amount,omitempty"`
}

type DocumentRepository interface {
	GeneralizationRepository
	GeneralizationPermissionRepository
	DocumentMemberships(context.Context, int) (DocumentMemberships, error)
	WithDocumentDB(*gorm.DB) DocumentRepository
	DocumentRowCount(context.Context, model.SysTable, string, interface{}) (int64, error)
	HasDocumentRow(context.Context, model.SysTable, string, any, GeneralizationPermission) (bool, error)
	LockReference(context.Context, model.SysTable, string, any) (bool, error)
	DocumentLineDigest(context.Context, model.SysTable, string, any, bool) (string, error)
	DocumentSummary(context.Context, model.SysTable, model.SysTableRelation, any, GeneralizationPermission) (DocumentSummary, error)
	DocumentPage(context.Context, model.SysTable, string, any, GeneralizationPermission, int, int) ([]map[string]any, error)
	DocumentPositions(context.Context, model.SysTable, string, any, GeneralizationPermission, []int) (map[int]int, error)
	DocumentRows(context.Context, model.SysTable, string, interface{}, GeneralizationPermission) ([]map[string]interface{}, error)
	ExportDocumentRows(context.Context, model.SysTable, string, []any, GeneralizationPermission, int) ([]map[string]any, error)
	LockDocumentRow(context.Context, model.SysTable, int, map[string]interface{}, GeneralizationPermission) (map[string]interface{}, error)
}

type DocumentMemberships map[string]map[int]bool

type GeneralizationPermissionRepository interface {
	DBWithContext(context.Context) *gorm.DB
	QueryWithPermission(context.Context, *request.Basic, model.SysTable, GeneralizationPermission) (GeneralizationListResult, error)
	QueryWithPermissionDB(*gorm.DB, *request.Basic, model.SysTable, GeneralizationPermission) (GeneralizationListResult, error)
	GetByIdWithPermission(context.Context, model.SysTable, int, GeneralizationPermission) (map[string]interface{}, error)
	UpdateWithPermission(context.Context, model.SysTable, int, map[string]interface{}, GeneralizationPermission) (bool, error)
	SoftDeleteWithPermission(context.Context, model.SysTable, int, map[string]interface{}, GeneralizationPermission) (bool, error)
	HardDeleteWithPermission(context.Context, model.SysTable, int, GeneralizationPermission) (bool, error)
	BatchSoftDeleteWithPermission(*gorm.DB, model.SysTable, []int, map[string]interface{}, GeneralizationPermission) (bool, error)
	BatchHardDeleteWithPermission(*gorm.DB, model.SysTable, []int, GeneralizationPermission) (bool, error)
}
