package parser

import (
	"encoding/json"
	"os"
)

// ExportRecord is a simplified record for JSON export.
type ExportRecord struct {
	Index      int    `json:"index"`
	LSN        string `json:"lsn"`
	TxID       string `json:"transaction_id"`
	EventType  string `json:"event_type,omitempty"`
	Operation  string `json:"operation"`
	Context    string `json:"context"`
	TableName  string `json:"table_name,omitempty"`
	PrimaryKey string `json:"primary_key,omitempty"`
	PageID     string `json:"page_id"`
	SlotID     uint16 `json:"slot_id"`
}

// ExportJSON writes display records as JSON to the given path.
func ExportJSON(path string, records []*DisplayRecord) error {
	exported := make([]ExportRecord, len(records))
	for i, r := range records {
		exported[i] = ExportRecord{
			Index:      r.Index,
			LSN:        r.LSN,
			TxID:       r.TxID,
			EventType:  r.EventType,
			Operation:  r.Operation,
			Context:    r.Context,
			TableName:  r.TableName,
			PrimaryKey: r.PrimaryKey,
			PageID:     r.PageID,
			SlotID:     r.SlotID,
		}
	}

	data, err := json.MarshalIndent(exported, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(path, data, 0644)
}
