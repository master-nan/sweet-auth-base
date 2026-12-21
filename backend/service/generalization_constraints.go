package service

import (
	"context"
	"errors"
	"slices"
	"strings"

	"backend/enum"
	myerrors "backend/internal/errors"
	"backend/internal/metadata"
	"backend/internal/utils"
	"backend/model"
	"backend/repository"

	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
)

// Keep a single snapshot of active relation and lookup definitions per write,
// including incoming links that are not on the current menu or form.
type recordReference struct {
	parent, child model.SysTable
	key, foreign  string
}

func (gs *GeneralizationService) loadReferences(ctx context.Context) error {
	if gs.references != nil || gs.metadataRuntime == nil {
		return nil
	}
	tables, err := gs.metadataRuntime.ListTables(ctx)
	if err != nil {
		return err
	}
	byID := make(map[int]model.SysTable)
	byCode := make(map[string]model.SysTable)
	for _, t := range tables {
		m := t.QueryModel()
		byID[m.Id], byCode[m.TableCode] = m, m
	}
	refs := make([]recordReference, 0)
	seen := map[[4]string]bool{}
	add := func(parent, child model.SysTable, key, foreign string) {
		k := [4]string{parent.TableCode, child.TableCode, key, foreign}
		if seen[k] || parent.Id == 0 || child.TableCode == "" || !utils.HasTableField(parent, key) || child.Id != 0 && !utils.HasTableField(child, foreign) {
			return
		}
		seen[k] = true
		refs = append(refs, recordReference{parent, child, key, foreign})
	}
	for _, t := range tables {
		table := byCode[t.Code]
		for _, f := range t.Fields {
			if r := f.Relation; r != nil {
				add(byCode[r.TargetTableCode], table, r.ValueField, f.Code)
			}
		}
		for _, r := range table.TableRelations {
			other := byID[r.RelatedTableId]
			if other.Id == 0 {
				continue
			}
			switch r.RelationType {
			case enum.ManyToOne:
				add(other, table, r.ForeignKey, r.ReferenceKey)
			case enum.OneToMany, enum.OneToOne:
				add(table, other, r.ReferenceKey, r.ForeignKey)
			case enum.ManyToMany:
				code, e := normalizeDBIdentifier("中间表", r.ManyTableCode)
				if e != nil {
					return e
				}
				join := byCode[code]
				join.TableCode = code
				add(table, join, r.ReferenceKey, r.ReferenceKey)
				add(other, join, r.ForeignKey, r.ForeignKey)
			}
		}
	}
	gs.references = refs
	return nil
}

// The parent lock conflicts with the delete lock, including soft deletes
// for which a physical foreign key alone cannot enforce liveness.
func (gs *GeneralizationService) checkParents(ctx context.Context, table model.SysTable, data, linked map[string]any) error {
	for _, ref := range gs.references {
		if ref.child.TableCode != table.TableCode {
			continue
		}
		value := data[ref.foreign]
		if linked[ref.foreign] != nil || value == nil || value == "" {
			continue
		}
		repo, ok := gs.generalizationRepo.(repository.DocumentRepository)
		if !ok {
			return myerrors.ErrDataPermissionRuntimeFailed
		}
		found, err := repo.LockReference(ctx, ref.parent, ref.key, value)
		if err != nil {
			return err
		}
		if !found {
			return myerrors.NewValidationError("关联记录不存在或已删除，请重新选择")
		}
	}
	return nil
}

func (gs GeneralizationService) guardDelete(ctx context.Context, tx *gorm.DB, table model.SysTable, ids []int, access repository.GeneralizationPermission) error {
	if err := gs.loadReferences(ctx); err != nil {
		return err
	}
	repo, ok := gs.generalizationRepo.(repository.DocumentRepository)
	if !ok {
		return myerrors.ErrDataPermissionRuntimeFailed
	}
	flow := activeFlow(table)
	var status string
	if flow != nil && slices.ContainsFunc(flow.Protections, func(p model.DocumentProtection) bool { return p.DenyDelete }) {
		code, err := validateDocumentFlow(flow, metadata.ProjectTable(table), nil)
		if err != nil {
			return err
		}
		status = code
	}
	if len(gs.references) == 0 && status == "" {
		return nil
	}
	records := repo.WithDocumentDB(tx)
	slices.Sort(ids)
	for _, id := range ids {
		row, err := records.LockDocumentRow(ctx, table, id, nil, access)
		if err != nil {
			return err
		}
		if status != "" && protectionAt(flow, row[status]).DenyDelete {
			return myerrors.NewValidationError("所选单据中有当前状态禁止删除的记录，本次未删除任何单据")
		}
		for _, ref := range gs.references {
			if ref.parent.Id != table.Id || row[ref.key] == nil || row[ref.key] == "" {
				continue
			}
			count, err := records.DocumentRowCount(ctx, ref.child, ref.foreign, row[ref.key])
			if err != nil {
				return err
			}
			if count != 0 {
				return myerrors.NewValidationError("记录仍有关联数据，无法删除。请先处理关联记录或明细。")
			}
		}
	}
	return nil
}

// The database is authoritative even for concurrent inserts. Only map
// known column names to labels; never expose key values or driver messages.
type uniqueViolation struct {
	error
	fields string
}

func (e *uniqueViolation) Unwrap() error { return e.error }
func constraintError(table model.SysTable, err error) error {
	if err == nil {
		return nil
	}
	var pg *pgconn.PgError
	var keys string
	switch {
	case errors.As(err, &pg):
		if pg.Code == "23503" {
			return myerrors.NewValidationError("关联记录不存在或仍被引用，请先核对关联数据")
		}
		if pg.Code != "23505" {
			return err
		}
		_, detail, _ := strings.Cut(pg.Detail, "(")
		keys, _, _ = strings.Cut(detail, ")")
	case strings.Contains(err.Error(), "UNIQUE constraint failed: "):
		_, keys, _ = strings.Cut(err.Error(), "UNIQUE constraint failed: ")
		keys, _, _ = strings.Cut(keys, " (")
	case !errors.Is(err, gorm.ErrDuplicatedKey):
		return err
	}
	labels := []string{}
	for _, column := range strings.Split(keys, ",") {
		key := strings.Trim(strings.TrimPrefix(strings.TrimSpace(column), table.TableCode+"."), "\"")
		for _, f := range table.TableFields {
			if key == f.FieldCode {
				label := f.FieldName
				if label == "" {
					label = key
				}
				labels = append(labels, label)
				break
			}
		}
	}
	fields := strings.Join(labels, "、")
	message := "记录违反唯一约束，请检查单号或重复明细"
	if len(labels) == len(strings.Split(keys, ",")) && len(labels) > 0 {
		message = fields + "已存在，不可重复"
		if len(labels) > 1 {
			message = fields + "的组合已存在，不可重复"
		}
	}
	return &uniqueViolation{myerrors.NewValidationError(message), fields}
}
