package parser

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
)

// ColumnDef represents a column definition from metadata.
type ColumnDef struct {
	ObjectID   int64  `json:"object_id"`
	TableName  string `json:"table_name"`
	ObjectType string `json:"object_type"`
	ColumnID   int    `json:"column_id"`
	ColumnName string `json:"column_name"`
	DataType   string `json:"data_type"`
	MaxLength  int    `json:"max_length"`
	Precision  int    `json:"precision"`
	Scale      int    `json:"scale"`
	IsNullable bool   `json:"is_nullable"`
	IsIdentity bool   `json:"is_identity"`
}

// AllocationUnitDef represents an allocation unit from metadata.
type AllocationUnitDef struct {
	AllocationUnitID int64  `json:"allocation_unit_id"`
	AllocType        string `json:"alloc_type"`
	TableName        string `json:"table_name"`
	ObjectID         int64  `json:"object_id"`
	IndexID          int    `json:"index_id"`
	IndexName        string `json:"index_name"`
	IndexType        string `json:"index_type"`
}

// IndexColumnDef represents an index column from metadata.
type IndexColumnDef struct {
	TableName        string `json:"table_name"`
	IndexName        string `json:"index_name"`
	IndexID          int    `json:"index_id"`
	ColumnID         int    `json:"column_id"`
	ColumnName       string `json:"column_name"`
	KeyOrdinal       int    `json:"key_ordinal"`
	IsIncludedColumn bool   `json:"is_included_column"`
}

type MetadataJSON struct {
	Columns         []ColumnDef         `json:"columns"`
	AllocationUnits []AllocationUnitDef `json:"allocation_units"`
	IndexColumns    []IndexColumnDef    `json:"index_columns"`
}

// MetadataStore provides lookups from parsed metadata.
type MetadataStore struct {
	allocUnits    map[int64]*AllocationUnitDef
	columns       map[int64][]ColumnDef // objectID -> columns sorted by column_id
	indexColumns  map[string][]IndexColumnDef // "tableName:indexID" -> columns sorted by key_ordinal
	tableNames    map[int64]string // allocUnitID -> tableName
}

func LoadMetadata(path string) (*MetadataStore, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read metadata: %w", err)
	}

	// Strip UTF-8 BOM if present
	if len(data) >= 3 && data[0] == 0xEF && data[1] == 0xBB && data[2] == 0xBF {
		data = data[3:]
	}

	var md MetadataJSON
	if err := json.Unmarshal(data, &md); err != nil {
		return nil, fmt.Errorf("parse metadata: %w", err)
	}

	store := &MetadataStore{
		allocUnits:   make(map[int64]*AllocationUnitDef),
		columns:      make(map[int64][]ColumnDef),
		indexColumns: make(map[string][]IndexColumnDef),
		tableNames:   make(map[int64]string),
	}

	for i := range md.AllocationUnits {
		au := &md.AllocationUnits[i]
		store.allocUnits[au.AllocationUnitID] = au
		store.tableNames[au.AllocationUnitID] = au.TableName
	}

	for _, col := range md.Columns {
		store.columns[col.ObjectID] = append(store.columns[col.ObjectID], col)
	}
	for objID := range store.columns {
		sort.Slice(store.columns[objID], func(i, j int) bool {
			return store.columns[objID][i].ColumnID < store.columns[objID][j].ColumnID
		})
	}

	for _, ic := range md.IndexColumns {
		key := fmt.Sprintf("%s:%d", ic.TableName, ic.IndexID)
		store.indexColumns[key] = append(store.indexColumns[key], ic)
	}
	for key := range store.indexColumns {
		sort.Slice(store.indexColumns[key], func(i, j int) bool {
			return store.indexColumns[key][i].KeyOrdinal < store.indexColumns[key][j].KeyOrdinal
		})
	}

	return store, nil
}

func (s *MetadataStore) TableNameByAllocUnit(allocUnitID int64) string {
	if name, ok := s.tableNames[allocUnitID]; ok {
		return name
	}
	return ""
}

func (s *MetadataStore) AllocUnit(allocUnitID int64) *AllocationUnitDef {
	return s.allocUnits[allocUnitID]
}

func (s *MetadataStore) ColumnsForTable(objectID int64) []ColumnDef {
	return s.columns[objectID]
}

func (s *MetadataStore) ColumnsForTableName(tableName string) []ColumnDef {
	for _, cols := range s.columns {
		if len(cols) > 0 && cols[0].TableName == tableName {
			return cols
		}
	}
	return nil
}

func (s *MetadataStore) ClusteredKeyColumns(tableName string) []IndexColumnDef {
	key := fmt.Sprintf("%s:1", tableName)
	cols := s.indexColumns[key]
	var result []IndexColumnDef
	for _, c := range cols {
		if !c.IsIncludedColumn {
			result = append(result, c)
		}
	}
	return result
}

func (s *MetadataStore) IsHeapTable(allocUnitID int64) bool {
	au := s.allocUnits[allocUnitID]
	if au == nil {
		return false
	}
	return au.IndexType == "HEAP"
}

func (s *MetadataStore) ObjectIDForTable(tableName string) int64 {
	for _, au := range s.allocUnits {
		if au.TableName == tableName {
			return au.ObjectID
		}
	}
	return 0
}

func (s *MetadataStore) AllTableNames() []string {
	seen := make(map[string]bool)
	var names []string
	for _, name := range s.tableNames {
		if name != "" && !seen[name] {
			seen[name] = true
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

// FixedColumns returns only the fixed-length columns for a table, sorted by column_id.
func (s *MetadataStore) FixedColumns(tableName string) []ColumnDef {
	cols := s.ColumnsForTableName(tableName)
	var fixed []ColumnDef
	for _, c := range cols {
		if IsFixedType(c.DataType) {
			fixed = append(fixed, c)
		}
	}
	return fixed
}

// VarColumns returns only the variable-length columns for a table, sorted by column_id.
func (s *MetadataStore) VarColumns(tableName string) []ColumnDef {
	cols := s.ColumnsForTableName(tableName)
	var variable []ColumnDef
	for _, c := range cols {
		if !IsFixedType(c.DataType) {
			variable = append(variable, c)
		}
	}
	return variable
}
