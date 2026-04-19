package parser

import (
	"encoding/binary"
	"fmt"
	"math"
	"math/big"
	"strings"
	"time"
	"unicode/utf16"
)

// IsFixedType returns true if the SQL type is stored in the fixed part of the row.
func IsFixedType(dataType string) bool {
	switch dataType {
	case "int", "bigint", "smallint", "tinyint", "bit",
		"decimal", "numeric", "money", "smallmoney",
		"datetime", "datetime2", "smalldatetime", "date", "time",
		"float", "real",
		"uniqueidentifier", "char", "nchar", "binary":
		return true
	}
	return false
}

// FixedTypeSize returns the byte size of a fixed-length type.
func FixedTypeSize(col ColumnDef) int {
	switch col.DataType {
	case "int":
		return 4
	case "bigint":
		return 8
	case "smallint":
		return 2
	case "tinyint":
		return 1
	case "bit":
		return 1
	case "decimal", "numeric":
		return decimalSize(col.Precision)
	case "money":
		return 8
	case "smallmoney":
		return 4
	case "datetime":
		return 8
	case "smalldatetime":
		return 4
	case "datetime2":
		return datetime2Size(col.Scale)
	case "date":
		return 3
	case "time":
		return timeSize(col.Scale)
	case "float":
		if col.MaxLength <= 4 {
			return 4
		}
		return 8
	case "real":
		return 4
	case "uniqueidentifier":
		return 16
	case "char", "nchar", "binary":
		return col.MaxLength
	}
	return col.MaxLength
}

func decimalSize(precision int) int {
	switch {
	case precision <= 9:
		return 5
	case precision <= 19:
		return 9
	case precision <= 28:
		return 13
	default:
		return 17
	}
}

func datetime2Size(scale int) int {
	switch {
	case scale <= 2:
		return 6
	case scale <= 4:
		return 7
	default:
		return 8
	}
}

func timeSize(scale int) int {
	switch {
	case scale <= 2:
		return 3
	case scale <= 4:
		return 4
	default:
		return 5
	}
}

// DecodeFixedValue decodes a fixed-length column value from raw bytes.
func DecodeFixedValue(data []byte, col ColumnDef) string {
	size := FixedTypeSize(col)
	if len(data) < size {
		return fmt.Sprintf("<truncated: need %d bytes, have %d>", size, len(data))
	}

	switch col.DataType {
	case "int":
		return fmt.Sprintf("%d", int32(binary.LittleEndian.Uint32(data[:4])))
	case "bigint":
		return fmt.Sprintf("%d", int64(binary.LittleEndian.Uint64(data[:8])))
	case "smallint":
		return fmt.Sprintf("%d", int16(binary.LittleEndian.Uint16(data[:2])))
	case "tinyint":
		return fmt.Sprintf("%d", data[0])
	case "bit":
		return fmt.Sprintf("%d", data[0]&1)
	case "float":
		if size == 4 {
			return fmt.Sprintf("%g", math.Float32frombits(binary.LittleEndian.Uint32(data[:4])))
		}
		return fmt.Sprintf("%g", math.Float64frombits(binary.LittleEndian.Uint64(data[:8])))
	case "real":
		return fmt.Sprintf("%g", math.Float32frombits(binary.LittleEndian.Uint32(data[:4])))
	case "decimal", "numeric":
		return decodeDecimal(data[:size], col.Scale)
	case "money":
		hi := int32(binary.LittleEndian.Uint32(data[4:8]))
		lo := binary.LittleEndian.Uint32(data[0:4])
		val := int64(hi)<<32 | int64(lo)
		return fmt.Sprintf("%.4f", float64(val)/10000.0)
	case "smallmoney":
		val := int32(binary.LittleEndian.Uint32(data[:4]))
		return fmt.Sprintf("%.4f", float64(val)/10000.0)
	case "datetime":
		return decodeDatetime(data[:8])
	case "smalldatetime":
		return decodeSmallDatetime(data[:4])
	case "datetime2":
		return decodeDatetime2(data[:size], col.Scale)
	case "date":
		return decodeDate(data[:3])
	case "time":
		return decodeTime(data[:size], col.Scale)
	case "uniqueidentifier":
		return decodeGUID(data[:16])
	case "char":
		return strings.TrimRight(string(data[:size]), " ")
	case "nchar":
		return decodeUTF16LE(data[:size])
	case "binary":
		return fmt.Sprintf("0x%X", data[:size])
	}

	return fmt.Sprintf("0x%X", data[:size])
}

func decodeDecimal(data []byte, scale int) string {
	if len(data) < 2 {
		return "<invalid decimal>"
	}
	sign := data[0]
	absBytes := data[1:]

	// Read absolute value as little-endian
	val := new(big.Int)
	// Reverse to big-endian for big.Int
	reversed := make([]byte, len(absBytes))
	for i, b := range absBytes {
		reversed[len(absBytes)-1-i] = b
	}
	val.SetBytes(reversed)

	// Format with scale
	str := val.String()
	if scale > 0 {
		for len(str) <= scale {
			str = "0" + str
		}
		intPart := str[:len(str)-scale]
		fracPart := str[len(str)-scale:]
		str = intPart + "." + fracPart
	}

	if sign == 0 {
		str = "-" + str
	}
	return str
}

func decodeDatetime(data []byte) string {
	days := int32(binary.LittleEndian.Uint32(data[4:8]))
	ticks := binary.LittleEndian.Uint32(data[0:4])

	base := time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC)
	t := base.AddDate(0, 0, int(days))
	ms := float64(ticks) / 300.0 * 1000.0
	t = t.Add(time.Duration(ms) * time.Millisecond)
	return t.Format("2006-01-02 15:04:05.000")
}

func decodeSmallDatetime(data []byte) string {
	days := binary.LittleEndian.Uint16(data[0:2])
	minutes := binary.LittleEndian.Uint16(data[2:4])
	base := time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC)
	t := base.AddDate(0, 0, int(days))
	t = t.Add(time.Duration(minutes) * time.Minute)
	return t.Format("2006-01-02 15:04")
}

func decodeDatetime2(data []byte, scale int) string {
	if scale < 0 {
		scale = 7
	}
	timeBytes := len(data) - 3
	if timeBytes < 0 {
		return "<invalid>"
	}

	// Time ticks (little-endian, timeBytes bytes)
	var timeTicks uint64
	for i := 0; i < timeBytes; i++ {
		timeTicks |= uint64(data[i]) << (uint(i) * 8)
	}

	// Date (3 bytes LE, days since 0001-01-01)
	dateVal := uint32(data[timeBytes]) | uint32(data[timeBytes+1])<<8 | uint32(data[timeBytes+2])<<16
	base := time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC)
	t := base.AddDate(0, 0, int(dateVal))

	divisor := uint64(1)
	for i := 0; i < scale; i++ {
		divisor *= 10
	}
	totalNanos := timeTicks * uint64(math.Pow10(9-scale))
	t = t.Add(time.Duration(totalNanos))

	fmtStr := "2006-01-02 15:04:05"
	if scale > 0 {
		fmtStr += "." + strings.Repeat("0", scale)
	}
	return t.Format(fmtStr)
}

func decodeDate(data []byte) string {
	dateVal := uint32(data[0]) | uint32(data[1])<<8 | uint32(data[2])<<16
	base := time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC)
	t := base.AddDate(0, 0, int(dateVal))
	return t.Format("2006-01-02")
}

func decodeTime(data []byte, scale int) string {
	if scale < 0 {
		scale = 7
	}
	var timeTicks uint64
	for i := 0; i < len(data); i++ {
		timeTicks |= uint64(data[i]) << (uint(i) * 8)
	}
	totalNanos := timeTicks * uint64(math.Pow10(9-scale))
	t := time.Duration(totalNanos)
	h := int(t.Hours())
	m := int(t.Minutes()) % 60
	s := int(t.Seconds()) % 60
	ns := int(t.Nanoseconds()) % 1000000000
	if scale > 0 {
		frac := ns / int(math.Pow10(9-scale))
		return fmt.Sprintf("%02d:%02d:%02d.%0*d", h, m, s, scale, frac)
	}
	return fmt.Sprintf("%02d:%02d:%02d", h, m, s)
}

func decodeGUID(data []byte) string {
	a := binary.LittleEndian.Uint32(data[0:4])
	b := binary.LittleEndian.Uint16(data[4:6])
	c := binary.LittleEndian.Uint16(data[6:8])
	return fmt.Sprintf("%08X-%04X-%04X-%02X%02X-%02X%02X%02X%02X%02X%02X",
		a, b, c, data[8], data[9], data[10], data[11], data[12], data[13], data[14], data[15])
}

// DecodeVarValue decodes a variable-length column value.
func DecodeVarValue(data []byte, col ColumnDef) string {
	if len(data) == 0 {
		return ""
	}
	switch col.DataType {
	case "nvarchar", "ntext":
		return decodeUTF16LE(data)
	case "varchar", "text":
		return string(data)
	case "varbinary", "image":
		return fmt.Sprintf("0x%X", data)
	case "xml":
		return decodeUTF16LE(data)
	}
	return fmt.Sprintf("0x%X", data)
}

func decodeUTF16LE(data []byte) string {
	if len(data) < 2 {
		return ""
	}
	u16 := make([]uint16, len(data)/2)
	for i := range u16 {
		u16[i] = binary.LittleEndian.Uint16(data[i*2 : i*2+2])
	}
	return string(utf16.Decode(u16))
}

// DecodeClusteredKey decodes the clustered key from elem[2] raw bytes using metadata.
func DecodeClusteredKey(keyRaw []byte, keyCols []IndexColumnDef, allCols []ColumnDef) string {
	if len(keyRaw) < 2 || len(keyCols) == 0 {
		return ""
	}

	// Skip flag byte
	pos := 1
	var parts []string

	for _, kc := range keyCols {
		// Find column def
		var col *ColumnDef
		for i := range allCols {
			if allCols[i].ColumnID == kc.ColumnID {
				col = &allCols[i]
				break
			}
		}
		if col == nil {
			continue
		}

		size := FixedTypeSize(*col)
		if pos+size > len(keyRaw) {
			break
		}

		val := DecodeFixedValue(keyRaw[pos:pos+size], *col)
		parts = append(parts, fmt.Sprintf("%s=%s", col.ColumnName, val))
		pos += size
	}

	return strings.Join(parts, ", ")
}

// DecodeRowColumns decodes all column values from a RowData using metadata columns.
func DecodeRowColumns(row *RowData, tableCols []ColumnDef) []DecodedColumn {
	if row == nil || len(tableCols) == 0 {
		return nil
	}

	var result []DecodedColumn
	fixedPos := 0
	varIdx := 0

	for _, col := range tableCols {
		dc := DecodedColumn{
			ColumnName: col.ColumnName,
			DataType:   col.DataType,
			ColumnID:   col.ColumnID,
		}

		// Check null bitmap
		bitIndex := col.ColumnID - 1
		if bitIndex >= 0 && bitIndex < len(row.NullBitmap)*8 {
			if row.NullBitmap[bitIndex/8]&(1<<uint(bitIndex%8)) != 0 {
				dc.IsNull = true
				dc.Value = "NULL"
				if IsFixedType(col.DataType) {
					fixedPos += FixedTypeSize(col)
				} else {
					varIdx++
				}
				result = append(result, dc)
				continue
			}
		}

		if IsFixedType(col.DataType) {
			size := FixedTypeSize(col)
			if fixedPos+size <= len(row.FixedValues) {
				dc.Value = DecodeFixedValue(row.FixedValues[fixedPos:fixedPos+size], col)
				dc.RawBytes = row.FixedValues[fixedPos : fixedPos+size]
			} else {
				dc.Value = "<out of bounds>"
			}
			fixedPos += size
		} else {
			if varIdx < len(row.VarColumns) {
				vc := row.VarColumns[varIdx]
				dc.Value = DecodeVarValue(vc.Data, col)
				dc.RawBytes = vc.Data
				dc.IsBLOB = vc.IsBLOB
			} else {
				dc.Value = "<missing var column>"
			}
			varIdx++
		}

		result = append(result, dc)
	}

	return result
}

// DecodedColumn holds a fully decoded column value.
type DecodedColumn struct {
	ColumnName string
	DataType   string
	ColumnID   int
	Value      string
	RawBytes   []byte
	IsNull     bool
	IsBLOB     bool
}
