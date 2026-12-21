package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strings"

	"backend/enum"
	myerrors "backend/internal/errors"
	"backend/model"
	"backend/repository"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const RevisionConflictCode = 170101

func fingerprint(v any) (string, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}

// Read the header as returned by the permission-scoped query. Only an opaque
// fingerprint of the lines, never their contents, leaves this boundary.
func (gs *GeneralizationService) DocumentRevision(ctx context.Context, table model.SysTable, header map[string]any, lock bool) (string, error) {
	parts := map[int]string{}
	for _, rel := range table.TableRelations {
		if rel.DocumentTab == "" || rel.RelationType != enum.OneToMany || rel.TableId != table.Id {
			continue
		}
		value := header[rel.ReferenceKey]
		if value == nil || value == "" {
			continue
		}
		section, err := gs.ResolveDocumentSection(ctx, table, rel.Id)
		if err != nil {
			return "", err
		}
		repo, ok := gs.generalizationRepo.(repository.DocumentRepository)
		if !ok {
			return "", myerrors.ErrDataPermissionRuntimeFailed
		}
		digest, err := repo.DocumentLineDigest(ctx, section.Table, rel.ForeignKey, value, lock)
		if err != nil {
			return "", err
		}
		parts[rel.Id] = digest
	}
	return fingerprint([]any{table.Id, header, parts})
}

// INSERT ... ON CONFLICT serializes concurrent retries. The receipt rolls
// back with the business transaction; a failed attempt never consumes a key.
func reserveWrite(tx *gorm.DB, receipt *model.SysWriteReceipt) (bool, error) {
	insert := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(receipt)
	if insert.Error != nil {
		return false, insert.Error
	}
	if insert.RowsAffected == 1 {
		return true, nil
	}
	var saved model.SysWriteReceipt
	if err := tx.Where("identity = ?", receipt.Identity).Take(&saved).Error; err != nil {
		return false, err
	}
	if receipt.PayloadHash != saved.PayloadHash {
		return false, myerrors.NewValidationError("提交标识已被其他内容使用，请重新提交")
	}
	receipt.RecordID = saved.RecordID
	return false, nil
}

func (gs *GeneralizationService) WriteOnce(ctx context.Context, table model.SysTable, id int, key, revision string, payload any, save func(*GeneralizationService) (int, error)) (int, error) {
	if len(strings.TrimSpace(key)) < 8 || len(key) > 96 {
		return 0, myerrors.NewValidationError("缺少有效的提交标识，请刷新页面后重试")
	}
	if id > 0 && len(revision) != 64 {
		return 0, myerrors.NewValidationError("缺少单据版本，请重新打开记录")
	}
	actor, err := generalizationActorID(ctx)
	if err != nil {
		return 0, err
	}
	repo, ok := gs.generalizationRepo.(repository.DocumentRepository)
	if !ok {
		return 0, myerrors.ErrDataPermissionRuntimeFailed
	}
	identity, err := fingerprint([]any{"form", table.Id, actor, key})
	if err != nil {
		return 0, err
	}
	hash, err := fingerprint([]any{id, revision, payload})
	if err != nil {
		return 0, err
	}
	receipt := model.SysWriteReceipt{Identity: identity, TableID: table.Id, ActorID: actor, Kind: "form", PayloadHash: hash, RecordID: id}
	err = RunInTransaction(ctx, repo.DBWithContext(ctx), func(tx *gorm.DB) error {
		fresh, err := reserveWrite(tx, &receipt)
		if err != nil || !fresh {
			return err
		}
		local := *gs
		if err := local.loadReferences(ctx); err != nil {
			return err
		}
		records := repo.WithDocumentDB(tx)
		local.generalizationRepo, local.permissionRepo = records, records
		local.expectedRevision = revision
		recordID, err := save(&local)
		if err != nil {
			return err
		}
		if id == 0 && recordID > 0 {
			receipt.RecordID = recordID
			return tx.Model(&receipt).Update("record_id", recordID).Error
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return receipt.RecordID, nil
}

// Compare the business values after mapping, independent of filenames,
// sheet/row order and temporary document identifiers. Preserve row multiplicity.
func excelFingerprint(targets []ExcelTarget, docs []*excelDocument) (string, error) {
	rowDigest := func(t model.SysTable, row map[string]any) (string, error) {
		normalized := make(map[string]any, len(row))
		for key, value := range row {
			normalized[key] = value
		}
		applyDefaultValues(t, normalized)
		normalizeDataByFieldTypes(t, normalized)
		return fingerprint(normalized)
	}
	hashes := make([]string, 0, len(docs))
	for _, doc := range docs {
		header, err := rowDigest(targets[0].section.Table, doc.data)
		if err != nil {
			return "", err
		}
		lines := map[int][]string{}
		for _, s := range doc.sections {
			id := s.Relation.Id
			for _, row := range s.Changes.Added {
				h, e := rowDigest(s.Table, row)
				if e != nil {
					return "", e
				}
				lines[id] = append(lines[id], h)
			}
			slices.Sort(lines[id])
		}
		h, err := fingerprint([]any{header, lines})
		if err != nil {
			return "", err
		}
		hashes = append(hashes, h)
	}
	slices.Sort(hashes)
	return fingerprint([]any{"excel", targets[0].section.Table.Id, hashes})
}
