package parser

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

type goldenRecord struct {
	LSN       string `json:"lsn"`
	TxID      string `json:"txid"`
	Event     string `json:"event"`
	Operation string `json:"op"`
	Context   string `json:"ctx"`
	Table     string `json:"table"`
	PK        string `json:"pk"`
}

func TestInventoryDBGolden(t *testing.T) {
	trnPath := filepath.Join("..", "testdata", "inventorydb.trn")
	metaPath := filepath.Join("..", "testdata", "inventorydb_metadata.json")
	goldenPath := filepath.Join("..", "testdata", "inventorydb_golden.json")

	meta, err := LoadMetadata(metaPath)
	if err != nil {
		t.Fatalf("LoadMetadata: %v", err)
	}

	vlfs, err := ReadTRN(trnPath)
	if err != nil {
		t.Fatalf("ReadTRN: %v", err)
	}

	records, err := ParseBlocks(vlfs)
	if err != nil {
		t.Fatalf("ParseBlocks: %v", err)
	}

	display := BuildDisplayRecords(records, meta)

	got := make([]goldenRecord, len(display))
	for i, d := range display {
		got[i] = goldenRecord{
			LSN:       d.LSN,
			TxID:      d.TxID,
			Event:     d.EventType,
			Operation: d.Operation,
			Context:   d.Context,
			Table:     d.TableName,
			PK:        d.PrimaryKey,
		}
	}

	// If golden file doesn't exist, seed it
	if _, err := os.Stat(goldenPath); os.IsNotExist(err) {
		data, err := json.MarshalIndent(got, "", "  ")
		if err != nil {
			t.Fatalf("marshal golden: %v", err)
		}
		if err := os.WriteFile(goldenPath, data, 0644); err != nil {
			t.Fatalf("write golden: %v", err)
		}
		t.Logf("Seeded golden file with %d records: %s", len(got), goldenPath)
		return
	}

	// Load and compare
	data, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatalf("read golden: %v", err)
	}

	var want []goldenRecord
	if err := json.Unmarshal(data, &want); err != nil {
		t.Fatalf("parse golden: %v", err)
	}

	if len(got) != len(want) {
		t.Fatalf("record count mismatch: got %d, want %d", len(got), len(want))
	}

	for i := range want {
		if got[i] != want[i] {
			t.Errorf("record %d mismatch:\n  got:  %+v\n  want: %+v", i+1, got[i], want[i])
		}
	}
}
