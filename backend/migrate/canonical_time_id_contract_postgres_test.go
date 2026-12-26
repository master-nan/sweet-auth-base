package main

import (
	"backend/model"
	"testing"
	"time"
)

func TestReminderReceiptIDUpgradePostgreSQL(t *testing.T) {
	db := openMigrationLedgerPostgreSQL(t)
	if err := runMigrationSteps(db, migrationSteps()[:34]); err != nil {
		t.Fatalf("migrate to version 34: %v", err)
	}
	// Step 34 uses today's model. Restore its original bigserial default
	// and a two-link chain without rewriting the recorded migration.
	if err := db.Exec(`
CREATE SEQUENCE sys_reminder_receipt_id_seq OWNED BY sys_reminder_receipt.id;
ALTER TABLE sys_reminder_receipt ALTER COLUMN id SET DEFAULT nextval('sys_reminder_receipt_id_seq');
INSERT INTO sys_reminder_receipt
  (user_id, table_id, record_id, action, previous_id, incident, decision, handled_at, until_time)
VALUES (7, 1, 42, 'send', 0, 'first', 'confirmed', 10, 0),
       (7, 1, 42, 'send', 1, 'first', 'active', 20, 0);
CREATE TABLE unrelated_probe (id bigserial PRIMARY KEY);
`).Error; err != nil {
		t.Fatalf("prepare old receipt chain: %v", err)
	}
	if err := migrateSchema(db); err != nil {
		t.Fatalf("upgrade receipts: %v", err)
	}
	var repaired bool
	if err := db.Raw(`
SELECT column_default IS NULL AND is_identity = 'NO'
   AND to_regclass('sys_reminder_receipt_id_seq') IS NULL
FROM information_schema.columns
WHERE table_schema = current_schema() AND table_name = 'sys_reminder_receipt' AND column_name = 'id'
`).Row().Scan(&repaired); err != nil || !repaired {
		t.Fatalf("receipt sequence not removed: %v", err)
	}
	if err := db.Exec("INSERT INTO unrelated_probe DEFAULT VALUES").Error; err != nil {
		t.Fatalf("unrelated sequence affected: %v", err)
	}
	var chain []model.SysReminderReceipt
	if err := db.Order("id").Find(&chain).Error; err != nil || len(chain) != 2 ||
		chain[0].ID != 1 || chain[0].PreviousID != 0 || chain[1].ID != 2 || chain[1].PreviousID != 1 {
		t.Fatalf("changed receipt chain: %+v, %v", chain, err)
	}
	next := chain[1]
	next.ID, next.PreviousID, next.Decision = 0, chain[1].ID, "confirmed"
	if err := db.Create(&next).Error; err != nil || next.ID <= 2 {
		t.Fatalf("append receipt using snowflake ID: %+v, %v", next, err)
	}
}

func TestCanonicalTimeAndIDContractPostgreSQL(t *testing.T) {
	db := openMigrationLedgerPostgreSQL(t)
	if err := db.Exec(`
CREATE TABLE canonical_contract_probe (
  id bigserial PRIMARY KEY,
  happened_at timestamp without time zone NOT NULL DEFAULT CURRENT_TIMESTAMP,
  label text NOT NULL
);
INSERT INTO canonical_contract_probe (id, happened_at, label)
VALUES (42, '2026-08-28 10:30:00', 'existing');
`).Error; err != nil {
		t.Fatalf("create legacy contract fixture: %v", err)
	}

	if err := migrateCanonicalTimeAndIDContract(db); err != nil {
		t.Fatalf("migrate canonical contract: %v", err)
	}
	if err := migrateCanonicalTimeAndIDContract(db); err != nil {
		t.Fatalf("repeat canonical contract migration: %v", err)
	}

	var dataType string
	var columnDefault *string
	if err := db.Raw(`
SELECT data_type, column_default
FROM information_schema.columns
WHERE table_schema = current_schema()
  AND table_name = 'canonical_contract_probe'
  AND column_name = 'happened_at'
`).Row().Scan(&dataType, &columnDefault); err != nil {
		t.Fatalf("inspect timestamp column: %v", err)
	}
	if dataType != "timestamp with time zone" || columnDefault == nil {
		t.Fatalf("timestamp contract type=%q default=%v", dataType, columnDefault)
	}

	var happenedAt time.Time
	if err := db.Raw(`SELECT happened_at FROM canonical_contract_probe WHERE id = 42`).Scan(&happenedAt).Error; err != nil {
		t.Fatalf("read converted timestamp: %v", err)
	}
	if want := time.Date(2026, 8, 28, 2, 30, 0, 0, time.UTC); !happenedAt.Equal(want) {
		t.Fatalf("converted instant = %s, want %s", happenedAt, want)
	}

	var idDefault *string
	var sequenceName *string
	if err := db.Raw(`
SELECT column_default,
       pg_get_serial_sequence(format('%I.%I', table_schema, table_name), column_name)
FROM information_schema.columns
WHERE table_schema = current_schema()
  AND table_name = 'canonical_contract_probe'
  AND column_name = 'id'
`).Row().Scan(&idDefault, &sequenceName); err != nil {
		t.Fatalf("inspect ID column: %v", err)
	}
	if idDefault != nil || sequenceName != nil {
		t.Fatalf("generated ID remains: default=%v sequence=%v", idDefault, sequenceName)
	}
	if err := db.Exec(`INSERT INTO canonical_contract_probe (label) VALUES ('missing-id')`).Error; err == nil {
		t.Fatal("database accepted a row without an application-generated ID")
	}
	if err := db.Exec(`INSERT INTO canonical_contract_probe (id, label) VALUES (492717468770816, 'snowflake')`).Error; err != nil {
		t.Fatalf("database rejected explicit snowflake ID: %v", err)
	}
}
