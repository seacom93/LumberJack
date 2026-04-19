package parser

import (
	"fmt"
	"strings"
)

// DisplayRecord is the UI-facing record combining parsed data with metadata lookups.
type DisplayRecord struct {
	Index     int
	LSN       string
	TxID      string
	Operation string
	EventType string // "INSERT", "UPDATE", "DELETE", ""
	Context   string
	TableName string
	PrimaryKey string
	PageID    string
	SlotID    uint16
	AllocUnit int64

	IsUserTable bool
	IsDML       bool

	Record    *ParsedRecord
	KeyCols   []IndexColumnDef
	TableCols []ColumnDef
}

var systemTablePrefixes = []string{
	"sys", "queue_messages_", "plan_persist_", "sqlagent_", "backup_metadata_",
	"filestream_", "filetable_", "fulltext_", "ipv6_", "ledger_",
	"persistent_version_", "pause_resume_", "wpr_bucket_", "db_ledger_",
	"syscommittab",
}

func isUserTable(name string) bool {
	if name == "" {
		return false
	}
	lower := strings.ToLower(name)
	for _, prefix := range systemTablePrefixes {
		if strings.HasPrefix(lower, prefix) {
			return false
		}
	}
	return true
}

func eventTypeForOp(op LogOperation, ctx LogContext) string {
	switch op {
	case LOP_INSERT_ROWS:
		if ctx == LCX_HEAP || ctx == LCX_CLUSTERED {
			return "INSERT"
		}
	case LOP_DELETE_ROWS:
		if ctx == LCX_HEAP || ctx == LCX_CLUSTERED || ctx == LCX_MARK_AS_GHOST {
			return "DELETE"
		}
	case LOP_MODIFY_ROW, LOP_MODIFY_COLUMNS:
		if ctx == LCX_HEAP || ctx == LCX_CLUSTERED {
			return "UPDATE"
		}
	}
	return ""
}

// BuildDisplayRecords converts parsed records to display records with metadata.
func BuildDisplayRecords(records []ParsedRecord, meta *MetadataStore) []DisplayRecord {
	display := make([]DisplayRecord, len(records))

	for i := range records {
		rec := &records[i]
		d := DisplayRecord{
			Index:     i + 1,
			LSN:       rec.LSN.String(),
			TxID:      rec.TransactionID.String(),
			Operation: rec.Operation.String(),
			Context:   rec.Context.String(),
			PageID:    rec.PageID.String(),
			SlotID:    rec.SlotID,
			AllocUnit: rec.AllocUnitID,
			Record:    rec,
		}

		d.EventType = eventTypeForOp(rec.Operation, rec.Context)
		d.IsDML = d.EventType != ""

		if meta != nil {
			d.TableName = meta.TableNameByAllocUnit(rec.AllocUnitID)
			d.IsUserTable = isUserTable(d.TableName)

			if d.TableName != "" {
				d.TableCols = meta.ColumnsForTableName(d.TableName)
				d.KeyCols = meta.ClusteredKeyColumns(d.TableName)
			}

			// Decode primary key
			d.PrimaryKey = decodePK(rec, d.KeyCols, d.TableCols, meta)
		}

		display[i] = d
	}

	return display
}

func decodePK(rec *ParsedRecord, keyCols []IndexColumnDef, tableCols []ColumnDef, meta *MetadataStore) string {
	// For MODIFY records with clustered key in elem[2]
	if rec.ModifyKeyRaw != nil && len(keyCols) > 0 {
		return DecodeClusteredKey(rec.ModifyKeyRaw, keyCols, tableCols)
	}

	// For INSERT/DELETE with full row data
	if rec.RowData != nil && len(keyCols) > 0 {
		return decodePKFromRow(rec.RowData, keyCols, tableCols)
	}

	// For CDC heap modify
	if rec.ModifyOldRow != nil && len(keyCols) > 0 {
		return decodePKFromRow(rec.ModifyOldRow, keyCols, tableCols)
	}

	return ""
}

func decodePKFromRow(row *RowData, keyCols []IndexColumnDef, tableCols []ColumnDef) string {
	decoded := DecodeRowColumns(row, tableCols)
	if len(decoded) == 0 {
		return ""
	}

	var parts []string
	for _, kc := range keyCols {
		for _, dc := range decoded {
			if dc.ColumnID == kc.ColumnID {
				parts = append(parts, fmt.Sprintf("%s=%s", dc.ColumnName, dc.Value))
				break
			}
		}
	}
	return strings.Join(parts, ", ")
}
