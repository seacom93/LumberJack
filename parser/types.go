package parser

import (
	"fmt"
)

// SQLLSN represents a Log Sequence Number.
type SQLLSN struct {
	FileID  uint32
	BlockID uint32
	SlotID  uint16
}

func (l SQLLSN) String() string {
	return fmt.Sprintf("%08X:%08X:%04X", l.FileID, l.BlockID, l.SlotID)
}

func (l SQLLSN) Less(other SQLLSN) bool {
	if l.FileID != other.FileID {
		return l.FileID < other.FileID
	}
	if l.BlockID != other.BlockID {
		return l.BlockID < other.BlockID
	}
	return l.SlotID < other.SlotID
}

// SQLXDES represents a Transaction ID.
type SQLXDES struct {
	High uint32
	Low  uint16
}

func (x SQLXDES) String() string {
	return fmt.Sprintf("%04X:%04X", x.High, x.Low)
}

// PageID represents a database page reference.
type PageID struct {
	PageNo int32
	FileID int16
}

func (p PageID) String() string {
	return fmt.Sprintf("%04X:%08X", p.FileID, p.PageNo)
}

// LogOperation represents a transaction log operation type.
type LogOperation uint8

const (
	LOP_FORMAT_PAGE      LogOperation = 1
	LOP_INSERT_ROWS      LogOperation = 2
	LOP_DELETE_ROWS      LogOperation = 3
	LOP_MODIFY_ROW       LogOperation = 4
	LOP_MODIFY_HEADER    LogOperation = 5
	LOP_MODIFY_COLUMNS   LogOperation = 6
	LOP_SET_BITS         LogOperation = 7
	LOP_DELETE_SPLIT     LogOperation = 11
	LOP_EXPUNGE_ROWS     LogOperation = 13
	LOP_ROOT_CHANGE      LogOperation = 19
	LOP_INSYSXACT        LogOperation = 22
	LOP_BEGIN_XACT       LogOperation = 128
	LOP_COMMIT_XACT      LogOperation = 129
	LOP_ABORT_XACT       LogOperation = 130
	LOP_LOCK_XACT        LogOperation = 141
	LOP_BEGIN_CKPT       LogOperation = 133
	LOP_END_CKPT         LogOperation = 134
)

var operationNames = map[LogOperation]string{
	1: "LOP_FORMAT_PAGE", 2: "LOP_INSERT_ROWS", 3: "LOP_DELETE_ROWS",
	4: "LOP_MODIFY_ROW", 5: "LOP_MODIFY_HEADER", 6: "LOP_MODIFY_COLUMNS",
	7: "LOP_SET_BITS", 8: "LOP_DELTA_SYSIND", 9: "LOP_HOBT_DDL",
	10: "LOP_UNDO_DELETE_SPLIT", 11: "LOP_DELETE_SPLIT",
	12: "LOP_COUNT_DELTA", 13: "LOP_EXPUNGE_ROWS",
	14: "LOP_LOCK_FREE", 15: "LOP_UNDO_INSYSXACT",
	16: "LOP_COMPRESS_ROWS", 17: "LOP_FILE_HDR_MODIFY",
	18: "LOP_RANGE_INSERT", 19: "LOP_ROOT_CHANGE",
	20: "LOP_APPLY_XACT", 21: "LOP_MIGRATE_XACT",
	22: "LOP_INSYSXACT", 23: "LOP_SET_FREE_SPACE",
	24: "LOP_BUF_WRITE", 25: "LOP_UNDO_BUF_WRITE",
	26: "LOP_FORGET_XACT", 27: "LOP_XACT_CKPT",
	28: "LOP_PREP_XACT", 29: "LOP_CREATE_ALLOCCHAIN",
	30: "LOP_MARK_SAVEPOINT",
	128: "LOP_BEGIN_XACT", 129: "LOP_COMMIT_XACT",
	130: "LOP_ABORT_XACT", 131: "LOP_INSERT_XACT",
	133: "LOP_BEGIN_CKPT", 134: "LOP_END_CKPT",
	135: "LOP_SAVE_XACT", 136: "LOP_BACKUP_LOG",
	137: "LOP_BACKUP_XACT", 138: "LOP_BACKUP_SAVEPOINT",
	139: "LOP_TEXTINFO_BEGIN", 140: "LOP_TEXTINFO_END",
	141: "LOP_LOCK_XACT",
}

func (op LogOperation) String() string {
	if name, ok := operationNames[op]; ok {
		return name
	}
	return fmt.Sprintf("LOP_UNKNOWN_%d", op)
}

// LogContext represents the context of a log operation.
type LogContext uint8

const (
	LCX_NULL           LogContext = 0
	LCX_HEAP           LogContext = 1
	LCX_CLUSTERED      LogContext = 2
	LCX_INDEX_LEAF     LogContext = 7
	LCX_INDEX_INTERIOR LogContext = 8
	LCX_TEXT_MIX       LogContext = 10
	LCX_TEXT_TREE      LogContext = 11
	LCX_PFS            LogContext = 12
	LCX_GAM            LogContext = 13
	LCX_SGAM           LogContext = 14
	LCX_IAM            LogContext = 15
	LCX_MARK_AS_GHOST  LogContext = 19
)

var contextNames = map[LogContext]string{
	0: "LCX_NULL", 1: "LCX_HEAP", 2: "LCX_CLUSTERED",
	3: "LCX_REPL_XACT_COMMIT", 4: "LCX_BOOT_PAGE_REDO",
	5: "LCX_BOOT_PAGE_UNDO", 6: "LCX_LOCKED",
	7: "LCX_INDEX_LEAF", 8: "LCX_INDEX_INTERIOR",
	9: "LCX_SORT", 10: "LCX_TEXT_MIX", 11: "LCX_TEXT_TREE",
	12: "LCX_PFS", 13: "LCX_GAM", 14: "LCX_SGAM",
	15: "LCX_IAM", 16: "LCX_DIFF_MAP", 17: "LCX_ML_MAP",
	18: "LCX_BULK_OP", 19: "LCX_MARK_AS_GHOST",
}

func (ctx LogContext) String() string {
	if name, ok := contextNames[ctx]; ok {
		return name
	}
	return fmt.Sprintf("LCX_UNKNOWN_%d", ctx)
}

// ParsedRecord represents one parsed log entry.
type ParsedRecord struct {
	LSN           SQLLSN
	TransactionID SQLXDES
	Operation     LogOperation
	Context       LogContext
	FlagBits      uint16
	PageID        PageID
	SlotID        uint16
	AllocUnitID   int64
	ServerVersion int
	RawData       []byte
	DataOffset    int

	// Row data for INSERT/DELETE
	RowData *RowData

	// MODIFY records
	ModifyKeyRaw []byte
	ModifyOldRow *RowData
	ModifyNewRow *RowData

	// Element data
	Elements [][]byte

	// Patch info for MODIFY_ROW
	PatchRowOffset uint16
	PatchOldData   []byte
	PatchNewData   []byte

	// Patch info for MODIFY_COLUMNS
	ModifyColumnsRegions []ModifyColumnRegion
}

type ModifyColumnRegion struct {
	OldOffset uint16
	NewOffset uint16
	OldData   []byte
	NewData   []byte
}

// RowData represents a parsed SQL Server internal row.
type RowData struct {
	StatusA        uint8
	StatusB        uint8
	FixedEndOffset uint16
	FixedValues    []byte
	ColumnCount    uint16
	NullBitmap     []byte
	VarColumns     []VarColumnValue
}

// VarColumnValue holds a single variable-length column value.
type VarColumnValue struct {
	Index  int
	IsBLOB bool
	Data   []byte
}

// VLFInfo holds Virtual Log File metadata from MSTL blocks.
type VLFInfo struct {
	SequenceNumber uint32
	Parity         byte
	RawLogData     []byte
}
