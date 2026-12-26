/**
 * @Author: Nan
 * @Date: 2024/6/13 下午11:34
 */

package impl

import (
	"backend/dto/request"
	"backend/enum"
	"backend/internal/database"
	myerrors "backend/internal/errors"
	"backend/internal/security"
	"backend/model"
	"backend/repository"
	"backend/repository/util"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type GeneralizationRepositoryImpl struct {
	db *gorm.DB
}

var errGeneralizationBatchPermissionMismatch = errors.New("generalization batch permission mismatch")

func NewGeneralizationRepositoryImpl(PrimaryDB *database.PrimaryDB) *GeneralizationRepositoryImpl {
	return &GeneralizationRepositoryImpl{
		db: PrimaryDB.DB,
	}
}

func (g *GeneralizationRepositoryImpl) DBWithContext(ctx context.Context) *gorm.DB {
	return g.db.WithContext(ctx)
}

func (g *GeneralizationRepositoryImpl) Query(ctx context.Context, basic *request.Basic, table model.SysTable) (repository.GeneralizationListResult, error) {
	result, err := util.DynamicQuery(g.db.WithContext(ctx), basic, table)
	if err != nil {
		return repository.GeneralizationListResult{}, err
	}
	return result, nil
}

func (g *GeneralizationRepositoryImpl) QueryWithPermission(
	ctx context.Context,
	basic *request.Basic,
	table model.SysTable,
	permission repository.GeneralizationPermission,
) (repository.GeneralizationListResult, error) {
	return g.QueryWithPermissionDB(g.db.WithContext(ctx), basic, table, permission)
}

func (g *GeneralizationRepositoryImpl) QueryWithPermissionDB(
	db *gorm.DB,
	basic *request.Basic,
	table model.SysTable,
	permission repository.GeneralizationPermission,
) (repository.GeneralizationListResult, error) {
	result, err := util.DynamicQueryWithPermission(db, basic, table, permission)
	if err != nil {
		return repository.GeneralizationListResult{}, err
	}
	return result, nil
}

func (g *GeneralizationRepositoryImpl) GetById(ctx context.Context, table model.SysTable, id int) (map[string]interface{}, error) {
	return g.getByIdWithQuery(activeRowQuery(g.db.WithContext(ctx).Table(table.TableCode), table), table, id)
}

func (g *GeneralizationRepositoryImpl) GetByIdWithPermission(
	ctx context.Context,
	table model.SysTable,
	id int,
	permission repository.GeneralizationPermission,
) (map[string]interface{}, error) {
	query, err := util.ApplyGeneralizationPermission(
		activeRowQuery(g.db.WithContext(ctx).Table(table.TableCode), table),
		permission,
		table,
	)
	if err != nil {
		return nil, err
	}
	return g.getByIdWithQuery(query, table, id)
}

func (g *GeneralizationRepositoryImpl) getByIdWithQuery(
	query *gorm.DB,
	table model.SysTable,
	id int,
) (map[string]interface{}, error) {
	if id <= 0 {
		return nil, myerrors.ErrDataNotFound
	}
	selectParts := detailSelectParts(table)
	if len(selectParts) == 0 {
		return nil, myerrors.ErrDataNotFound
	}
	var result map[string]interface{}
	err := query.
		Select(strings.Join(selectParts, ",")).
		Where("id = ?", id).
		Take(&result).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, myerrors.ErrDataNotFound
	}
	if err != nil {
		return nil, err
	}
	return normalizeGeneralizationRecord(result), nil
}

func (g *GeneralizationRepositoryImpl) Create(ctx context.Context, table model.SysTable, data map[string]interface{}) error {
	return g.db.WithContext(ctx).Table(table.TableCode).Create(data).Error
}

func (g *GeneralizationRepositoryImpl) RowExists(ctx context.Context, table model.SysTable, id int) (bool, error) {
	var exists int
	query := activeRowQuery(g.db.WithContext(ctx).Table(table.TableCode), table).Select("1").Where("id = ?", id).Limit(1)
	err := query.Scan(&exists).Error
	if err != nil {
		return false, err
	}
	return exists == 1, nil
}

func (g *GeneralizationRepositoryImpl) Update(ctx context.Context, table model.SysTable, id int, data map[string]interface{}) error {
	return activeRowQuery(g.db.WithContext(ctx).Table(table.TableCode), table).Where("id = ?", id).Updates(data).Error
}

func (g *GeneralizationRepositoryImpl) UpdateWithPermission(
	ctx context.Context,
	table model.SysTable,
	id int,
	data map[string]interface{},
	permission repository.GeneralizationPermission,
) (bool, error) {
	query, err := util.ApplyGeneralizationPermission(
		activeRowQuery(g.db.WithContext(ctx).Table(table.TableCode), table),
		permission,
		table,
	)
	if err != nil {
		return false, err
	}
	result := query.Where("id = ?", id).Updates(data)
	return result.RowsAffected > 0, result.Error
}

func (g *GeneralizationRepositoryImpl) SoftDelete(ctx context.Context, table model.SysTable, id int, deleteData map[string]interface{}) error {
	return activeRowQuery(g.db.WithContext(ctx).Table(table.TableCode), table).Where("id = ?", id).Updates(deleteData).Error
}

func (g *GeneralizationRepositoryImpl) SoftDeleteWithPermission(
	ctx context.Context,
	table model.SysTable,
	id int,
	deleteData map[string]interface{},
	permission repository.GeneralizationPermission,
) (bool, error) {
	query, err := util.ApplyGeneralizationPermission(
		activeRowQuery(g.db.WithContext(ctx).Table(table.TableCode), table),
		permission,
		table,
	)
	if err != nil {
		return false, err
	}
	result := query.Where("id = ?", id).Updates(deleteData)
	return result.RowsAffected > 0, result.Error
}

func (g *GeneralizationRepositoryImpl) HardDelete(ctx context.Context, table model.SysTable, id int) error {
	return g.db.WithContext(ctx).Table(table.TableCode).Where("id = ?", id).Delete(nil).Error
}

func (g *GeneralizationRepositoryImpl) HardDeleteWithPermission(
	ctx context.Context,
	table model.SysTable,
	id int,
	permission repository.GeneralizationPermission,
) (bool, error) {
	query, err := util.ApplyGeneralizationPermission(g.db.WithContext(ctx).Table(table.TableCode), permission, table)
	if err != nil {
		return false, err
	}
	result := query.Where("id = ?", id).Delete(nil)
	return result.RowsAffected > 0, result.Error
}

func (g *GeneralizationRepositoryImpl) BatchSoftDeleteWithPermission(
	tx *gorm.DB,
	table model.SysTable,
	ids []int,
	deleteData map[string]interface{},
	permission repository.GeneralizationPermission,
) (bool, error) {
	if len(ids) == 0 {
		return false, nil
	}
	query, err := util.ApplyGeneralizationPermission(activeRowQuery(tx.Table(table.TableCode), table), permission, table)
	if err != nil {
		return false, err
	}
	result := query.Where("id IN ?", ids).Updates(deleteData)
	if result.Error != nil {
		return false, result.Error
	}
	if result.RowsAffected != int64(len(ids)) {
		return false, nil
	}
	return true, nil
}

func (g *GeneralizationRepositoryImpl) BatchHardDeleteWithPermission(
	tx *gorm.DB,
	table model.SysTable,
	ids []int,
	permission repository.GeneralizationPermission,
) (bool, error) {
	if len(ids) == 0 {
		return false, nil
	}
	query, err := util.ApplyGeneralizationPermission(tx.Table(table.TableCode), permission, table)
	if err != nil {
		return false, err
	}
	result := query.Where("id IN ?", ids).Delete(nil)
	if result.Error != nil {
		return false, result.Error
	}
	if result.RowsAffected != int64(len(ids)) {
		return false, nil
	}
	return true, nil
}

func (g *GeneralizationRepositoryImpl) WithDocumentDB(tx *gorm.DB) repository.DocumentRepository {
	return &GeneralizationRepositoryImpl{db: tx}
}

// A partial permission-filtered set cannot validate the total of a document.
func (g *GeneralizationRepositoryImpl) LockReference(ctx context.Context, table model.SysTable, key string, value any) (bool, error) {
	var found int
	query := activeRowQuery(g.db.WithContext(ctx).Table(table.TableCode), table).Where(map[string]any{key: value})
	err := query.Clauses(clause.Locking{Strength: "SHARE"}).Select("1").Limit(1).Find(&found).Error
	return found == 1, err
}

func (g *GeneralizationRepositoryImpl) DocumentRowCount(ctx context.Context, table model.SysTable, key string, value interface{}) (int64, error) {
	var n int64
	err := activeRowQuery(g.db.WithContext(ctx).Table(table.TableCode), table).Where(map[string]interface{}{key: value}).Count(&n).Error
	return n, err
}

func (g *GeneralizationRepositoryImpl) DocumentRows(ctx context.Context, table model.SysTable, key string, value interface{}, permission repository.GeneralizationPermission) ([]map[string]interface{}, error) {
	return g.DocumentPage(ctx, table, key, value, permission, 0, -1)
}

func (g *GeneralizationRepositoryImpl) ExportDocumentRows(ctx context.Context, table model.SysTable, key string, values []any, permission repository.GeneralizationPermission, limit int) ([]map[string]any, error) {
	return g.DocumentPage(ctx, table, key, values, permission, 0, limit)
}

func (g *GeneralizationRepositoryImpl) documentQuery(ctx context.Context, table model.SysTable, key string, value any, permission repository.GeneralizationPermission) (*gorm.DB, error) {
	base := activeRowQuery(g.db.WithContext(ctx).Table(table.TableCode), table).Where(map[string]any{key: value})
	return util.ApplyGeneralizationPermission(base, permission, table)
}

func (g *GeneralizationRepositoryImpl) HasDocumentRow(ctx context.Context, table model.SysTable, key string, value any, permission repository.GeneralizationPermission) (bool, error) {
	query, err := g.documentQuery(ctx, table, key, value, permission)
	if err != nil {
		return false, err
	}
	var ids []int
	err = query.Limit(1).Pluck("id", &ids).Error
	return len(ids) > 0, err
}

func (g *GeneralizationRepositoryImpl) DocumentPage(ctx context.Context, table model.SysTable, key string, value any, permission repository.GeneralizationPermission, offset, limit int) ([]map[string]any, error) {
	query, err := g.documentQuery(ctx, table, key, value, permission)
	if err != nil {
		return nil, err
	}
	rows := []map[string]interface{}{}
	err = query.Select(strings.Join(detailSelectParts(table), ",")).Order("id ASC").Offset(offset).Limit(limit).Find(&rows).Error
	for i := range rows {
		rows[i] = normalizeGeneralizationRecord(rows[i])
	}
	return rows, err
}

func (g *GeneralizationRepositoryImpl) DocumentSummary(ctx context.Context, table model.SysTable, rel model.SysTableRelation, value any, permission repository.GeneralizationPermission) (repository.DocumentSummary, error) {
	var summary repository.DocumentSummary
	query, err := g.documentQuery(ctx, table, rel.ForeignKey, value, permission)
	if err != nil {
		return summary, err
	}
	// Use exact NUMERIC before multiplication (including integer columns), and
	// return decimal text rather than routing the result through a JS number.
	number := func(code string) string { return "CAST(" + util.QuoteIdentifier(code) + " AS numeric)" }
	total := func(expr string) string { return "CAST(COALESCE(SUM(" + expr + "), 0) AS text)" }
	parts := []string{"COUNT(*) AS count"}
	if rel.QuantityField != "" {
		parts = append(parts, total(number(rel.QuantityField))+" AS quantity")
	}
	if rel.AmountField != "" {
		parts = append(parts, total(number(rel.AmountField))+" AS amount")
	} else if rel.QuantityField != "" && rel.PriceField != "" {
		parts = append(parts, total(number(rel.QuantityField)+" * "+number(rel.PriceField))+" AS amount")
	}
	err = query.Select(strings.Join(parts, ",")).Scan(&summary).Error
	return summary, err
}

func (g *GeneralizationRepositoryImpl) DocumentPositions(ctx context.Context, table model.SysTable, key string, value any, permission repository.GeneralizationPermission, ids []int) (map[int]int, error) {
	query, err := g.documentQuery(ctx, table, key, value, permission)
	if err != nil {
		return nil, err
	}
	// Number the authorized document first, then select only IDs on this history page.
	ranked := query.Select("id, ROW_NUMBER() OVER (ORDER BY id) AS position")
	var rows []struct{ ID, Position int }
	if err := g.db.WithContext(ctx).Table("(?) AS ranked", ranked).Where("id IN ?", ids).Scan(&rows).Error; err != nil {
		return nil, err
	}
	positions := make(map[int]int, len(rows))
	for _, row := range rows {
		positions[row.ID] = row.Position
	}
	return positions, nil
}

func (g *GeneralizationRepositoryImpl) LockDocumentRow(ctx context.Context, table model.SysTable, id int, match map[string]interface{}, permission repository.GeneralizationPermission) (map[string]interface{}, error) {
	query, err := util.ApplyGeneralizationPermission(activeRowQuery(g.db.WithContext(ctx).Table(table.TableCode), table), permission, table)
	if err != nil {
		return nil, err
	}
	return g.getByIdWithQuery(query.Where(match).Clauses(clause.Locking{Strength: "UPDATE"}), table, id)
}

func (g *GeneralizationRepositoryImpl) DocumentLineDigest(ctx context.Context, table model.SysTable, key string, value any, lock bool) (string, error) {
	query := activeRowQuery(g.db.WithContext(ctx).Table(table.TableCode), table).Where(map[string]any{key: value}).Order("id ASC")
	if lock {
		query = query.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	rows, err := query.Select(strings.Join(detailSelectParts(table), ",")).Rows()
	if err != nil {
		return "", err
	}
	defer rows.Close()
	// Preserve the existing JSON slice encoding (including nil and the trailing
	// newline) so in-flight editors can still submit their original revisions.
	h := sha256.New()
	first := true
	row := make(map[string]any, len(table.TableFields))
	for rows.Next() {
		clear(row)
		if err := query.ScanRows(rows, &row); err != nil {
			return "", err
		}
		data, err := json.Marshal(row)
		if err != nil {
			return "", err
		}
		if first {
			h.Write([]byte("["))
			first = false
		} else {
			h.Write([]byte(","))
		}
		h.Write(data)
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	if first {
		h.Write([]byte("null\n"))
	} else {
		h.Write([]byte("]\n"))
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func activeRowQuery(db *gorm.DB, table model.SysTable) *gorm.DB {
	if hasGeneralizationTableField(table, "gmt_delete") {
		return db.Where("gmt_delete IS NULL")
	}
	return db
}

func hasGeneralizationTableField(table model.SysTable, fieldCode string) bool {
	for _, field := range table.TableFields {
		if field.FieldCode == fieldCode {
			return true
		}
	}
	return false
}

func detailSelectParts(table model.SysTable) []string {
	result := make([]string, 0, len(table.TableFields))
	for _, field := range table.TableFields {
		fieldCode := strings.TrimSpace(field.FieldCode)
		if fieldCode == "" || security.IsSensitiveFieldName(fieldCode) {
			continue
		}
		if field.FieldCategory == enum.CalculatedField || field.FieldCategory == enum.VirtualField {
			continue
		}
		expression := util.QuoteIdentifier(fieldCode)
		if field.FieldType == enum.DecimalFieldType {
			expression = "CAST(" + expression + " AS text) AS " + util.QuoteIdentifier(fieldCode)
		}
		result = append(result, expression)
	}
	return result
}

func normalizeGeneralizationRecord(record map[string]interface{}) map[string]interface{} {
	for key, value := range record {
		if security.IsSensitiveFieldName(key) {
			delete(record, key)
			continue
		}
		switch v := value.(type) {
		case time.Time:
			if v.IsZero() {
				record[key] = ""
			} else {
				record[key] = v.In(model.AppLocation()).Format(time.DateTime)
			}
		case []byte:
			record[key] = string(v)
		}
	}
	return record
}
