package ui

import (
	"fmt"
	"strings"

	"tlogviewer/parser"

	"github.com/AllenDang/giu"
)

// copyableRow creates a table row with a right-click context menu to copy all values.
func copyableRow(widgets ...giu.Widget) *giu.TableRowWidget {
	return giu.TableRow(widgets...)
}

// copyableCell wraps a label with a context menu to copy its text.
func copyableCell(text string) giu.Widget {
	return giu.Custom(func() {
		giu.Label(text).Build()
		giu.ContextMenu().Layout(
			giu.MenuItem("Copy").OnClick(func() { clipCopy(text) }),
		).Build()
	})
}

// Tab 1: Row Data
func (a *App) tabRowData() []giu.Widget {
	rec := a.selectedRecord
	if rec == nil || rec.Record == nil {
		return []giu.Widget{giu.Label("No record selected")}
	}

	pr := rec.Record
	var widgets []giu.Widget

	switch {
	case pr.ModifyOldRow != nil && pr.ModifyNewRow != nil:
		widgets = append(widgets,
			giu.Label(fmt.Sprintf("UPDATE %s (LSN %s) [CDC Heap - Full Row Image]", rec.TableName, rec.LSN)),
			giu.Separator(),
		)
		oldCols := parser.DecodeRowColumns(pr.ModifyOldRow, rec.TableCols)
		newCols := parser.DecodeRowColumns(pr.ModifyNewRow, rec.TableCols)

		rows := make([]*giu.TableRowWidget, 0, len(oldCols))
		for i := range oldCols {
			newVal := ""
			if i < len(newCols) {
				newVal = newCols[i].Value
			}
			changed := i < len(newCols) && oldCols[i].Value != newCols[i].Value
			marker := ""
			if changed {
				marker = "<-"
			}
			name := oldCols[i].ColumnName
			oldV := oldCols[i].Value
			rows = append(rows, giu.TableRow(
				copyableCell(name),
				copyableCell(oldCols[i].DataType),
				copyableCell(oldV),
				copyableCell(newVal),
				giu.Label(marker),
				giu.ContextMenu().ID(giu.ID(fmt.Sprintf("cdcrow%d", i))).Layout(
					giu.MenuItem("Copy Column Name").OnClick(func() { clipCopy(name) }),
					giu.MenuItem("Copy Old Value").OnClick(func() { clipCopy(oldV) }),
					giu.MenuItem("Copy New Value").OnClick(func() { clipCopy(newVal) }),
				),
			))
		}

		widgets = append(widgets,
			giu.Table().Flags(giu.TableFlagsSizingFixedFit|giu.TableFlagsBordersInnerV).FastMode(true).Columns(
				giu.TableColumn("Column").InnerWidthOrWeight(150),
				giu.TableColumn("Type").InnerWidthOrWeight(120),
				giu.TableColumn("Old Value").InnerWidthOrWeight(200),
				giu.TableColumn("New Value").InnerWidthOrWeight(200),
				giu.TableColumn("").InnerWidthOrWeight(30),
			).Rows(rows...),
		)

	case pr.RowData != nil:
		evtStr := rec.EventType
		if evtStr == "" {
			evtStr = rec.Operation
		}
		widgets = append(widgets,
			giu.Label(fmt.Sprintf("%s into %s (LSN %s)", evtStr, rec.TableName, rec.LSN)),
			giu.Separator(),
		)

		cols := parser.DecodeRowColumns(pr.RowData, rec.TableCols)
		rows := make([]*giu.TableRowWidget, 0, len(cols))
		for i, c := range cols {
			name := c.ColumnName
			val := c.Value
			rows = append(rows, giu.TableRow(
				copyableCell(name),
				copyableCell(c.DataType),
				copyableCell(val),
				giu.ContextMenu().ID(giu.ID(fmt.Sprintf("rowdata%d", i))).Layout(
					giu.MenuItem("Copy Column Name").OnClick(func() { clipCopy(name) }),
					giu.MenuItem("Copy Value").OnClick(func() { clipCopy(val) }),
					giu.MenuItem("Copy as Name=Value").OnClick(func() { clipCopy(name + "=" + val) }),
				),
			))
		}

		widgets = append(widgets,
			giu.Table().Flags(giu.TableFlagsSizingFixedFit|giu.TableFlagsBordersInnerV).FastMode(true).Columns(
				giu.TableColumn("Column").InnerWidthOrWeight(150),
				giu.TableColumn("Type").InnerWidthOrWeight(120),
				giu.TableColumn("Value").InnerWidthOrWeight(400),
			).Rows(rows...),
		)

	case pr.Operation == parser.LOP_MODIFY_ROW || pr.Operation == parser.LOP_MODIFY_COLUMNS:
		widgets = append(widgets,
			giu.Label(fmt.Sprintf("UPDATE %s (LSN %s) [Clustered - Patch]", rec.TableName, rec.LSN)),
			giu.Separator(),
		)
		if rec.PrimaryKey != "" {
			widgets = append(widgets, copyableCell(fmt.Sprintf("Primary Key: %s", rec.PrimaryKey)))
		}
		if pr.PatchOldData != nil && pr.PatchNewData != nil {
			widgets = append(widgets, giu.Label(fmt.Sprintf("Patch: %d old bytes -> %d new bytes at row offset %d",
				len(pr.PatchOldData), len(pr.PatchNewData), pr.PatchRowOffset)))
			oldHex := formatBytes(pr.PatchOldData)
			newHex := formatBytes(pr.PatchNewData)
			widgets = append(widgets,
				copyableCell(fmt.Sprintf("OLD: %s", oldHex)),
				copyableCell(fmt.Sprintf("NEW: %s", newHex)),
			)
		}

	default:
		widgets = append(widgets, giu.Label(fmt.Sprintf("%s (LSN %s)", rec.Operation, rec.LSN)))
		if rec.TableName != "" {
			widgets = append(widgets, giu.Label(fmt.Sprintf("Table: %s", rec.TableName)))
		}
	}

	return widgets
}

// selectableText renders text in a read-only InputTextMultiline so users can select and copy.
func selectableText(id string, text *string) giu.Widget {
	lines := strings.Count(*text, "\n") + 1
	height := float32(lines)*17 + 8
	if height < 30 {
		height = 30
	}
	if height > 400 {
		height = 400
	}
	return giu.InputTextMultiline(text).
		Label("##" + id).
		Size(-1, height).
		Flags(giu.InputTextFlagsReadOnly)
}

// Tab 2: Hex View
func (a *App) tabHexView() []giu.Widget {
	rec := a.selectedRecord
	if rec == nil || rec.Record == nil {
		return []giu.Widget{giu.Label("No record selected")}
	}

	data := rec.Record.RawData
	var sb strings.Builder
	fmt.Fprintf(&sb, "Record: %d bytes, DataOffset=%d, ServerVersion=%d\n\n",
		len(data), rec.Record.DataOffset, rec.Record.ServerVersion)

	for offset := 0; offset < len(data); offset += 16 {
		end := offset + 16
		if end > len(data) {
			end = len(data)
		}
		chunk := data[offset:end]

		hexParts := make([]string, len(chunk))
		ascii := make([]byte, len(chunk))
		for i, b := range chunk {
			hexParts[i] = fmt.Sprintf("%02X", b)
			if b >= 0x20 && b < 0x7F {
				ascii[i] = b
			} else {
				ascii[i] = '.'
			}
		}

		hexStr := strings.Join(hexParts, " ")
		for len(hexStr) < 47 {
			hexStr += "   "
		}
		fmt.Fprintf(&sb, "%04X: %s  |%s|\n", offset, hexStr, string(ascii))
	}

	if len(data) >= 24 {
		fmt.Fprintf(&sb, "\nOp=%s  Ctx=%s  Flags=0x%04X  XdesId=%s  AllocUnit=%d\n",
			rec.Record.Operation, rec.Record.Context, rec.Record.FlagBits,
			rec.Record.TransactionID, rec.Record.AllocUnitID)
	}

	hexText := sb.String()
	return []giu.Widget{selectableText("hexview", &hexText)}
}

// Tab 3: Key Details
func (a *App) tabKeyDetails() []giu.Widget {
	rec := a.selectedRecord
	if rec == nil || rec.Record == nil {
		return []giu.Widget{giu.Label("No record selected")}
	}

	pr := rec.Record
	var sb strings.Builder

	if pr.ModifyKeyRaw == nil {
		if a.metadata != nil && a.metadata.IsHeapTable(pr.AllocUnitID) {
			fmt.Fprintf(&sb, "No clustered index key (heap table)\n")
			fmt.Fprintf(&sb, "  Slot ID: %d\n", pr.SlotID)
			fmt.Fprintf(&sb, "  Page ID: %s\n", pr.PageID)
		} else if pr.RowData != nil && rec.PrimaryKey != "" {
			fmt.Fprintf(&sb, "Primary Key (from row data):\n  %s\n", rec.PrimaryKey)
		} else {
			fmt.Fprintf(&sb, "No key data available for this record\n")
		}
		text := sb.String()
		return []giu.Widget{selectableText("keydetails", &text)}
	}

	fmt.Fprintf(&sb, "Clustered Index Key (elem[2])\n\n")
	fmt.Fprintf(&sb, "Raw bytes: %s\n", formatBytes(pr.ModifyKeyRaw))

	if len(pr.ModifyKeyRaw) > 0 {
		fmt.Fprintf(&sb, "Flag byte: 0x%02X (%d)\n", pr.ModifyKeyRaw[0], pr.ModifyKeyRaw[0])
	}

	if len(rec.KeyCols) > 0 {
		fmt.Fprintf(&sb, "\nKey Columns:\n")
		pos := 1
		for _, kc := range rec.KeyCols {
			var col *parser.ColumnDef
			for i := range rec.TableCols {
				if rec.TableCols[i].ColumnID == kc.ColumnID {
					col = &rec.TableCols[i]
					break
				}
			}
			if col == nil {
				continue
			}
			size := parser.FixedTypeSize(*col)
			val := "<out of bounds>"
			if pos+size <= len(pr.ModifyKeyRaw) {
				val = parser.DecodeFixedValue(pr.ModifyKeyRaw[pos:pos+size], *col)
			}
			fmt.Fprintf(&sb, "  %s (%s, %d bytes): %s\n", col.ColumnName, col.DataType, size, val)
			pos += size
		}

		if pos < len(pr.ModifyKeyRaw) {
			fmt.Fprintf(&sb, "\nTrailing bytes: %s\n", formatBytes(pr.ModifyKeyRaw[pos:]))
		}
	}

	text := sb.String()
	return []giu.Widget{selectableText("keydetails", &text)}
}

// Tab 4: Patch Details
func (a *App) tabPatchDetails() []giu.Widget {
	rec := a.selectedRecord
	if rec == nil || rec.Record == nil {
		return []giu.Widget{giu.Label("No record selected")}
	}

	pr := rec.Record
	var sb strings.Builder

	switch pr.Operation {
	case parser.LOP_MODIFY_ROW:
		fmt.Fprintf(&sb, "MODIFY_ROW Patch Analysis\n\n")
		fmt.Fprintf(&sb, "Row Offset: %d (0x%02X)\n", pr.PatchRowOffset, pr.PatchRowOffset)
		fmt.Fprintf(&sb, "Old Fragment: %d bytes\n", len(pr.PatchOldData))
		fmt.Fprintf(&sb, "New Fragment: %d bytes\n", len(pr.PatchNewData))

		if len(pr.PatchOldData) > 0 {
			fmt.Fprintf(&sb, "\nOLD: %s\n", formatBytes(pr.PatchOldData))
			fmt.Fprintf(&sb, "NEW: %s\n", formatBytes(pr.PatchNewData))
		}

		if len(rec.TableCols) > 0 {
			fmt.Fprintf(&sb, "\nRow Layout:\n")
			fmt.Fprintf(&sb, "  [0-3]   Header (StatusA, StatusB, FixedEndOffset)\n")
			offset := 4
			for _, col := range rec.TableCols {
				if parser.IsFixedType(col.DataType) {
					size := parser.FixedTypeSize(col)
					marker := ""
					if int(pr.PatchRowOffset) >= offset && int(pr.PatchRowOffset) < offset+size {
						marker = "  <-- PATCH HERE"
					}
					fmt.Fprintf(&sb, "  [%d-%d]  %s (%s, %d bytes)%s\n",
						offset, offset+size-1, col.ColumnName, col.DataType, size, marker)
					offset += size
				}
			}
		}

	case parser.LOP_MODIFY_COLUMNS:
		fmt.Fprintf(&sb, "MODIFY_COLUMNS Patch Analysis\n\n")
		fmt.Fprintf(&sb, "Region Count: %d\n", len(pr.ModifyColumnsRegions))

		for i, region := range pr.ModifyColumnsRegions {
			fmt.Fprintf(&sb, "\nRegion %d: row offset %d -> %d\n", i, region.OldOffset, region.NewOffset)
			if len(region.OldData) > 0 {
				fmt.Fprintf(&sb, "  OLD: %s\n", formatBytes(region.OldData))
			}
			if len(region.NewData) > 0 {
				fmt.Fprintf(&sb, "  NEW: %s\n", formatBytes(region.NewData))
			}
		}

	default:
		fmt.Fprintf(&sb, "No patch data (not a MODIFY operation)\n")
	}

	text := sb.String()
	return []giu.Widget{selectableText("patchdetails", &text)}
}

// Tab 5: Raw Record
func (a *App) tabRawRecord() []giu.Widget {
	rec := a.selectedRecord
	if rec == nil || rec.Record == nil {
		return []giu.Widget{giu.Label("No record selected")}
	}

	pr := rec.Record
	var sb strings.Builder

	if len(pr.Elements) == 0 {
		sb.WriteString("No element area in this record\n")
		text := sb.String()
		return []giu.Widget{selectableText("rawrecord", &text)}
	}

	fmt.Fprintf(&sb, "Element Area (%d elements at DataOffset+4):\n\n", len(pr.Elements))

	elemLabels := elemLabelsByOp(pr.Operation)

	for i, elem := range pr.Elements {
		label := ""
		if i < len(elemLabels) && elemLabels[i] != "" {
			label = fmt.Sprintf(" %q", elemLabels[i])
		}

		if len(elem) == 0 {
			fmt.Fprintf(&sb, "elem[%d]%s (0 bytes)\n", i, label)
		} else {
			fmt.Fprintf(&sb, "elem[%d]%s (%d bytes):\n", i, label, len(elem))
			hexStr := formatBytes(elem)
			for len(hexStr) > 0 {
				end := 90
				if end > len(hexStr) {
					end = len(hexStr)
				}
				for end < len(hexStr) && hexStr[end] != ' ' {
					end++
				}
				fmt.Fprintf(&sb, "  %s\n", hexStr[:end])
				hexStr = hexStr[end:]
				if len(hexStr) > 0 && hexStr[0] == ' ' {
					hexStr = hexStr[1:]
				}
			}
		}
	}

	text := sb.String()
	return []giu.Widget{selectableText("rawrecord", &text)}
}

func elemLabelsByOp(op parser.LogOperation) []string {
	switch op {
	case parser.LOP_INSERT_ROWS:
		return []string{"Full Row", "", "Log Metadata"}
	case parser.LOP_DELETE_ROWS:
		return []string{"Full Row", "Log Metadata"}
	case parser.LOP_MODIFY_ROW:
		return []string{"Old Fragment", "New Fragment", "Clustered Key", "Log Metadata"}
	case parser.LOP_MODIFY_COLUMNS:
		return []string{"Offset Pairs", "Reserved", "Clustered Key", "Log Metadata"}
	default:
		return nil
	}
}

// Tab 6: Transaction
func (a *App) tabTransaction() []giu.Widget {
	rec := a.selectedRecord
	if rec == nil || rec.Record == nil {
		return []giu.Widget{giu.Label("No record selected")}
	}

	txID := rec.TxID
	var sb strings.Builder
	fmt.Fprintf(&sb, "Transaction %s\n\n", txID)

	count := 0
	for i := range a.allRecords {
		r := &a.allRecords[i]
		if r.TxID != txID {
			continue
		}
		count++
		tablePart := ""
		if r.TableName != "" {
			tablePart = fmt.Sprintf("  %s", r.TableName)
		}
		pkPart := ""
		if r.PrimaryKey != "" {
			pkPart = fmt.Sprintf("  PK: %s", r.PrimaryKey)
		}
		fmt.Fprintf(&sb, "LSN %s  %-22s%s%s\n", r.LSN, r.Operation, tablePart, pkPart)
	}

	fmt.Fprintf(&sb, "\nTotal records: %d\n", count)

	text := sb.String()
	return []giu.Widget{selectableText("txview", &text)}
}

func formatBytes(data []byte) string {
	if len(data) == 0 {
		return ""
	}
	parts := make([]string, len(data))
	for i, b := range data {
		parts[i] = fmt.Sprintf("%02X", b)
	}
	return strings.Join(parts, " ")
}
