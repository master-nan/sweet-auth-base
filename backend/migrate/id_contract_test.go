package main

import (
	testutil "backend/internal/test"
	"testing"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/schema"
)

// Inspect GORM's resolved fields, not SQLite's DDL: with type:bigint,
// PostgreSQL can create a bigserial even when SQLite emits no AUTOINCREMENT.
func TestMigrationsDoNotCreateAutoIncrementIDs(t *testing.T) {
	db := testutil.OpenSQLite(t)
	ids := make(map[string]bool)
	db.Dialector = idCheckingDialector{db.Dialector, ids}
	if err := migrateSchema(db); err != nil {
		t.Fatal(err)
	}
	if _, ok := ids["sys_reminder_receipt"]; !ok {
		t.Fatal("migration did not inspect sys_reminder_receipt.id")
	}
	for table, autoIncrement := range ids {
		if autoIncrement {
			t.Errorf("%s.id: unexpected auto-increment primary key; set autoIncrement:false", table)
		}
	}
}

type idCheckingDialector struct {
	gorm.Dialector
	ids map[string]bool
}

func (d idCheckingDialector) Migrator(db *gorm.DB) gorm.Migrator {
	return idCheckingMigrator{d.Dialector.Migrator(db), d.ids}
}

type idCheckingMigrator struct {
	gorm.Migrator
	ids map[string]bool
}

func (m idCheckingMigrator) FullDataTypeOf(field *schema.Field) clause.Expr {
	if field.DBName == "id" && field.PrimaryKey {
		m.ids[field.Schema.Table] = m.ids[field.Schema.Table] || field.AutoIncrement
	}
	return m.Migrator.FullDataTypeOf(field)
}
