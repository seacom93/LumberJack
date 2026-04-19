package ui

import (
	"fmt"
	"strings"

	"tlogviewer/parser"

	"github.com/AllenDang/cimgui-go/imgui"
	"github.com/AllenDang/giu"
	"github.com/sqweek/dialog"
)

// App holds all application state.
type App struct {
	// File paths
	trnPath      string
	metadataPath string

	// Parsed data
	allRecords      []parser.DisplayRecord
	filteredRecords []*parser.DisplayRecord
	metadata        *parser.MetadataStore
	blobIndex       *parser.BlobNodeIndex

	// Filter state
	filterUserTablesOnly bool
	filterInsert         bool
	filterUpdate         bool
	filterDelete         bool
	filterTableIndex     int32
	filterTxID           string
	filterPKSearch       string
	tableNames           []string

	// Selection
	selectedIndex  int
	selectedRecord *parser.DisplayRecord

	// Status
	statusMsg     string
	totalCount    int
	filteredCount int
}

func NewApp() *App {
	return &App{
		filterUserTablesOnly: true,
		filterInsert:         true,
		filterUpdate:         true,
		filterDelete:         true,
		selectedIndex:        -1,
	}
}

func (a *App) SetTRNPath(p string)     { a.trnPath = p }
func (a *App) SetMetadataPath(p string) { a.metadataPath = p }

func (a *App) Run() {
	wnd := giu.NewMasterWindow("LumberJack - SQL Server Transaction Log Viewer", 1400, 900, 0)

	// Auto-load if paths were set
	if a.trnPath != "" {
		a.reload()
	}

	wnd.Run(a.loop)
}

func (a *App) handleKeyboard() {
	if giu.IsKeyPressed(giu.KeyDown) {
		if a.selectedIndex < len(a.filteredRecords)-1 {
			a.selectedIndex++
			a.selectedRecord = a.filteredRecords[a.selectedIndex]
		}
	}
	if giu.IsKeyPressed(giu.KeyUp) {
		if a.selectedIndex > 0 {
			a.selectedIndex--
			a.selectedRecord = a.filteredRecords[a.selectedIndex]
		}
	}
	if giu.IsKeyPressed(giu.KeyHome) {
		if len(a.filteredRecords) > 0 {
			a.selectedIndex = 0
			a.selectedRecord = a.filteredRecords[0]
		}
	}
	if giu.IsKeyPressed(giu.KeyEnd) {
		if len(a.filteredRecords) > 0 {
			a.selectedIndex = len(a.filteredRecords) - 1
			a.selectedRecord = a.filteredRecords[a.selectedIndex]
		}
	}
}

func (a *App) loop() {
	a.handleKeyboard()

	giu.SingleWindow().Layout(
		a.buildToolbar(),
		giu.Separator(),
		a.buildFilterBar(),
		giu.Separator(),
		giu.Custom(func() {
			_, availH := giu.GetAvailableRegion()
			tableH := availH*0.6 - 30
			detailH := availH*0.4 - 10
			if tableH < 100 {
				tableH = 100
			}
			if detailH < 100 {
				detailH = 100
			}
			a.buildRecordTableSized(tableH).Build()
			giu.Separator().Build()
			a.buildDetailPaneSized(detailH).Build()
		}),
		a.buildStatusBar(),
	)
}

func (a *App) buildToolbar() giu.Widget {
	return giu.Row(
		giu.Button("Open TRN...").OnClick(a.openTRN),
		giu.Button("Open Metadata...").OnClick(a.openMetadata),
		giu.Button("Reload").OnClick(a.reload),
		giu.Button("Export JSON...").OnClick(a.exportJSON),
		giu.Dummy(20, 0),
		giu.Label(fmt.Sprintf("TRN: %s", displayPath(a.trnPath))),
		giu.Dummy(10, 0),
		giu.Label(fmt.Sprintf("Metadata: %s", displayPath(a.metadataPath))),
		giu.Dummy(20, 0),
		giu.Label(fmt.Sprintf("Records: %d (filtered: %d)", a.totalCount, a.filteredCount)),
	)
}

func (a *App) buildFilterBar() giu.Widget {
	return giu.Row(
		giu.Label("Filters:"),
		giu.Checkbox("User Tables Only", &a.filterUserTablesOnly).OnChange(a.applyFilters),
		giu.Dummy(10, 0),
		giu.Checkbox("INSERT", &a.filterInsert).OnChange(a.applyFilters),
		giu.Checkbox("UPDATE", &a.filterUpdate).OnChange(a.applyFilters),
		giu.Checkbox("DELETE", &a.filterDelete).OnChange(a.applyFilters),
		giu.Dummy(10, 0),
		giu.Label("Table:"),
		giu.Combo("##table", a.currentTableFilter(), a.tableFilterOptions(), &a.filterTableIndex).
			Size(200).OnChange(a.applyFilters),
		giu.Label("TxID:"),
		giu.InputText(&a.filterTxID).Label("##txid").Size(120).OnChange(a.applyFilters),
		giu.Label("PK:"),
		giu.InputText(&a.filterPKSearch).Label("##pk").Size(120).OnChange(a.applyFilters),
	)
}

func (a *App) buildRecordTableSized(height float32) giu.Widget {
	rows := make([]*giu.TableRowWidget, 0, len(a.filteredRecords))
	for i := range a.filteredRecords {
		rec := a.filteredRecords[i]
		idx := i
		isSelected := a.selectedIndex == idx

		row := giu.TableRow(
			giu.Selectable(fmt.Sprintf("%d##row%d", rec.Index, i)).
				Selected(isSelected).
				Flags(giu.SelectableFlagsSpanAllColumns).
				OnClick(func() {
					a.selectedIndex = idx
					a.selectedRecord = rec
				}),
			giu.ContextMenu().ID(giu.ID(fmt.Sprintf("ctx##row%d", i))).Layout(
				giu.MenuItem("Copy LSN").OnClick(func() { clipCopy(rec.LSN) }),
				giu.MenuItem("Copy Transaction ID").OnClick(func() { clipCopy(rec.TxID) }),
				giu.MenuItem("Copy Table Name").OnClick(func() { clipCopy(rec.TableName) }),
				giu.MenuItem("Copy Primary Key").OnClick(func() { clipCopy(rec.PrimaryKey) }),
				giu.MenuItem("Copy Row (tab-separated)").OnClick(func() {
					clipCopy(strings.Join([]string{
						rec.LSN, rec.TxID, rec.EventType, rec.Operation,
						rec.Context, rec.TableName, rec.PrimaryKey, rec.PageID,
						fmt.Sprintf("%d", rec.SlotID),
					}, "\t"))
				}),
			),
			giu.Label(rec.LSN),
			giu.Label(rec.TxID),
			a.eventBadge(rec.EventType),
			giu.Label(rec.Operation),
			giu.Label(rec.Context),
			giu.Label(rec.TableName),
			giu.Label(rec.PrimaryKey),
			giu.Label(rec.PageID),
			giu.Label(fmt.Sprintf("%d", rec.SlotID)),
		)

		rows = append(rows, row)
	}

	return giu.Child().Size(-1, height).Layout(
		giu.Table().
			Flags(giu.TableFlagsSizingFixedFit|giu.TableFlagsBordersInnerV|giu.TableFlagsRowBg|giu.TableFlagsResizable|giu.TableFlagsScrollY).
			FastMode(true).
			Freeze(0, 1).
			Columns(
				giu.TableColumn("#").InnerWidthOrWeight(40),
				giu.TableColumn("LSN").InnerWidthOrWeight(200),
				giu.TableColumn("Transaction ID").InnerWidthOrWeight(120),
				giu.TableColumn("Event").InnerWidthOrWeight(70),
				giu.TableColumn("Operation").InnerWidthOrWeight(180),
				giu.TableColumn("Context").InnerWidthOrWeight(140),
				giu.TableColumn("Table").InnerWidthOrWeight(120),
				giu.TableColumn("Primary Key").InnerWidthOrWeight(180),
				giu.TableColumn("Page ID").InnerWidthOrWeight(120),
				giu.TableColumn("Slot").InnerWidthOrWeight(50),
			).
			Rows(rows...),
	)
}

func (a *App) eventBadge(eventType string) giu.Widget {
	if eventType == "" {
		return giu.Label("-")
	}

	var col [4]float32
	switch eventType {
	case "INSERT":
		col = [4]float32{0.2, 0.8, 0.2, 1.0}
	case "UPDATE":
		col = [4]float32{0.9, 0.7, 0.1, 1.0}
	case "DELETE":
		col = [4]float32{0.9, 0.2, 0.2, 1.0}
	}

	return giu.Style().
		SetColor(giu.StyleColorText, colorFromFloat(col)).
		To(giu.Label(eventType))
}

func (a *App) buildDetailPaneSized(height float32) giu.Widget {
	if a.selectedRecord == nil {
		return giu.Child().Size(-1, height).Layout(
			giu.Label("Select a record to view details"),
		)
	}

	return giu.Child().Size(-1, height).Layout(
		giu.TabBar().TabItems(
			giu.TabItem("Row Data").Layout(a.tabRowData()...),
			giu.TabItem("Hex View").Layout(a.tabHexView()...),
			giu.TabItem("Key Details").Layout(a.tabKeyDetails()...),
			giu.TabItem("Patch Details").Layout(a.tabPatchDetails()...),
			giu.TabItem("Raw Record").Layout(a.tabRawRecord()...),
			giu.TabItem("Transaction").Layout(a.tabTransaction()...),
		),
	)
}

func (a *App) buildStatusBar() giu.Widget {
	return giu.Label(a.statusMsg)
}

// File operations

func (a *App) openTRN() {
	path, err := dialog.File().
		Filter("Log Files (*.trn, *.ldf)", "trn", "ldf").
		Title("Open TRN or LDF File").Load()
	if err != nil {
		return
	}
	a.trnPath = path
	a.reload()
}

func (a *App) openMetadata() {
	path, err := dialog.File().Filter("JSON Files", "json").Title("Open Metadata JSON").Load()
	if err != nil {
		return
	}
	a.metadataPath = path
	a.reload()
}

func (a *App) exportJSON() {
	if len(a.filteredRecords) == 0 {
		a.statusMsg = "Nothing to export"
		return
	}
	path, err := dialog.File().Filter("JSON Files", "json").Title("Export Filtered Records").Save()
	if err != nil {
		return
	}
	if err := parser.ExportJSON(path, a.filteredRecords); err != nil {
		a.statusMsg = fmt.Sprintf("Export error: %v", err)
		return
	}
	a.statusMsg = fmt.Sprintf("Exported %d records to %s", len(a.filteredRecords), path)
}

func (a *App) reload() {
	if a.trnPath == "" {
		a.statusMsg = "No TRN file selected"
		return
	}

	a.statusMsg = "Loading..."
	a.selectedIndex = -1
	a.selectedRecord = nil

	// Load metadata if available
	if a.metadataPath != "" {
		meta, err := parser.LoadMetadata(a.metadataPath)
		if err != nil {
			a.statusMsg = fmt.Sprintf("Metadata error: %v", err)
		} else {
			a.metadata = meta
			a.tableNames = meta.AllTableNames()
		}
	}

	// Parse TRN or LDF (auto-detect)
	vlfs, err := parser.ReadLogFile(a.trnPath)
	if err != nil {
		a.statusMsg = fmt.Sprintf("Read error: %v", err)
		return
	}

	records, err := parser.ParseBlocks(vlfs)
	if err != nil {
		a.statusMsg = fmt.Sprintf("Parse error: %v", err)
		return
	}

	// Build blob index for LOB resolution
	a.blobIndex = parser.BuildBlobIndex(records)

	a.allRecords = parser.BuildDisplayRecords(records, a.metadata)
	a.totalCount = len(a.allRecords)

	a.applyFilters()
	a.statusMsg = fmt.Sprintf("Loaded %d records from %s", a.totalCount, a.trnPath)
}

// Filters

func (a *App) applyFilters() {
	a.filteredRecords = a.filteredRecords[:0]

	selectedTable := ""
	if a.filterTableIndex > 0 && int(a.filterTableIndex)-1 < len(a.tableNames) {
		selectedTable = a.tableNames[a.filterTableIndex-1]
	}

	txFilter := strings.TrimSpace(a.filterTxID)
	pkFilter := strings.TrimSpace(strings.ToLower(a.filterPKSearch))

	for i := range a.allRecords {
		rec := &a.allRecords[i]

		if a.filterUserTablesOnly {
			if !rec.IsUserTable || !rec.IsDML {
				continue
			}
		}

		if rec.IsDML {
			switch rec.EventType {
			case "INSERT":
				if !a.filterInsert {
					continue
				}
			case "UPDATE":
				if !a.filterUpdate {
					continue
				}
			case "DELETE":
				if !a.filterDelete {
					continue
				}
			}
		}

		if selectedTable != "" && rec.TableName != selectedTable {
			continue
		}

		if txFilter != "" && !strings.Contains(rec.TxID, txFilter) {
			continue
		}

		if pkFilter != "" && !strings.Contains(strings.ToLower(rec.PrimaryKey), pkFilter) {
			continue
		}

		a.filteredRecords = append(a.filteredRecords, rec)
	}

	a.filteredCount = len(a.filteredRecords)
}

func (a *App) currentTableFilter() string {
	if a.filterTableIndex == 0 {
		return "All Tables"
	}
	idx := int(a.filterTableIndex) - 1
	if idx < len(a.tableNames) {
		return a.tableNames[idx]
	}
	return "All Tables"
}

func (a *App) tableFilterOptions() []string {
	opts := []string{"All Tables"}
	return append(opts, a.tableNames...)
}

func clipCopy(text string) {
	imgui.SetClipboardText(text)
}

func displayPath(p string) string {
	if p == "" {
		return "(none)"
	}
	if len(p) > 60 {
		return "..." + p[len(p)-57:]
	}
	return p
}
