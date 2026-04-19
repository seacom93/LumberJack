package parser

import (
	"encoding/binary"
	"fmt"
)

const sectorSize = 512

// BlockHeader is the 24-byte log block header.
type BlockHeader struct {
	ServerVersion uint16
	NoOfRecords   uint16
	OffsetSlotArr uint16
	TotalSize     uint16
	Status        uint16
	PrevBlkSize   uint16
	StartLsn      SQLLSN
}

// ParseBlocks parses all log blocks from raw VLF data.
func ParseBlocks(vlfs []VLFInfo) ([]ParsedRecord, error) {
	var allRecords []ParsedRecord

	for _, vlf := range vlfs {
		records, err := parseVLFBlocks(vlf)
		if err != nil {
			// Non-fatal: log and continue with other VLFs
			fmt.Printf("Warning: VLF seq=%d: %v\n", vlf.SequenceNumber, err)
			continue
		}
		allRecords = append(allRecords, records...)
	}

	return allRecords, nil
}

func parseVLFBlocks(vlf VLFInfo) ([]ParsedRecord, error) {
	data := vlf.RawLogData
	expectedFileID := vlf.SequenceNumber
	expectedParity := vlf.Parity

	var allRecords []ParsedRecord
	pos := 0

	for pos+sectorSize <= len(data) {
		// Determine block size: read from sector, minimum 512
		blockSize := sectorSize
		if pos+8 <= len(data) {
			// TotalSize is at offset 6 after parity restore
			// But we need to at least peek at the first sector
			ts := binary.LittleEndian.Uint16(data[pos+6 : pos+8])
			if int(ts) > blockSize && int(ts) <= len(data)-pos {
				blockSize = int(ts)
			}
		}

		if pos+blockSize > len(data) {
			break
		}

		// Copy block data so we don't modify original
		block := make([]byte, blockSize)
		copy(block, data[pos:pos+blockSize])

		// Before parity restoration, block[0] contains the parity byte
		// (SQL Server replaced the original first byte with parity during backup)
		parityByte := block[0]

		// Validate parity before restoring
		if parityByte == 0 {
			// Empty block, skip
			pos += sectorSize
			continue
		}

		if parityByte&expectedParity == 0 {
			// Parity mismatch, stop this VLF
			break
		}

		if parityByte&0x10 == 0 {
			// Integrity bit not set, stop
			break
		}

		// Parity restoration: swap first byte of each sector with corresponding tail byte
		// This restores the original data that was replaced by parity bytes
		totalSectors := len(block) / sectorSize
		for j := 0; j < totalSectors; j++ {
			block[j*sectorSize], block[len(block)-1-j] = block[len(block)-1-j], block[j*sectorSize]
		}

		// Parse block header (after parity restoration)
		// block[0] contains the restored original version byte
		// block[1] is the second byte (typically 0)
		hdr := BlockHeader{
			ServerVersion: binary.LittleEndian.Uint16(block[0:2]),
			NoOfRecords:   binary.LittleEndian.Uint16(block[2:4]),
			OffsetSlotArr: binary.LittleEndian.Uint16(block[4:6]),
			TotalSize:     binary.LittleEndian.Uint16(block[6:8]),
			Status:        binary.LittleEndian.Uint16(block[8:10]),
			PrevBlkSize:   binary.LittleEndian.Uint16(block[10:12]),
			StartLsn: SQLLSN{
				FileID:  binary.LittleEndian.Uint32(block[12:16]),
				BlockID: binary.LittleEndian.Uint32(block[16:20]),
				SlotID:  binary.LittleEndian.Uint16(block[20:22]),
			},
		}

		// Validate FileID
		if hdr.StartLsn.FileID != expectedFileID {
			break
		}

		// SQL version detection
		// The version byte is block[0] after parity restore.
		// version = block[0] + 6 gives the SQL Server internal version.
		// Values: SQL 2005=9, 2008=10, 2012=11, 2014=12, 2016=13, etc.
		// We use the low byte if high byte is 0, else use high byte (for compatibility).
		versionByte := int(hdr.ServerVersion >> 8)
		if versionByte == 0 {
			versionByte = int(hdr.ServerVersion & 0xFF)
		}
		version := versionByte + 6
		dataOffset := 58
		if version <= 8 {
			pos += int(hdr.TotalSize)
			if hdr.TotalSize == 0 {
				pos += sectorSize
			}
			continue
		}

		// Parse records from slot array
		records := parseBlockRecords(block, hdr, dataOffset)
		allRecords = append(allRecords, records...)

		// Move to next block
		advance := int(hdr.TotalSize)
		if advance == 0 {
			advance = sectorSize
		}
		pos += advance
	}

	return allRecords, nil
}

func parseBlockRecords(block []byte, hdr BlockHeader, dataOffset int) []ParsedRecord {
	var records []ParsedRecord

	for i := 0; i < int(hdr.NoOfRecords); i++ {
		slotAddr := int(hdr.OffsetSlotArr) - (i+1)*2
		if slotAddr < 0 || slotAddr+2 > len(block) {
			break
		}

		recordOffset := int(binary.LittleEndian.Uint16(block[slotAddr : slotAddr+2]))

		var nextOffset int
		if i < int(hdr.NoOfRecords)-1 {
			nextSlotAddr := slotAddr - 2
			if nextSlotAddr < 0 || nextSlotAddr+2 > len(block) {
				break
			}
			nextOffset = int(binary.LittleEndian.Uint16(block[nextSlotAddr : nextSlotAddr+2]))
		} else {
			nextOffset = slotAddr
		}

		recordLen := nextOffset - recordOffset
		if recordOffset < 0 || recordOffset+recordLen > len(block) || recordLen < 24 {
			continue
		}

		recData := make([]byte, recordLen)
		copy(recData, block[recordOffset:recordOffset+recordLen])

		rec := parseRecord(recData, dataOffset, hdr.StartLsn, uint16(i))
		if rec != nil {
			records = append(records, *rec)
		}
	}

	return records
}

func parseRecord(data []byte, dataOffset int, blockLSN SQLLSN, slotIndex uint16) *ParsedRecord {
	if len(data) < 24 {
		return nil
	}

	rec := &ParsedRecord{
		RawData:    data,
		DataOffset: dataOffset,
	}

	// Parse Header (24 bytes)
	rec.LSN = SQLLSN{
		FileID:  blockLSN.FileID,
		BlockID: blockLSN.BlockID,
		SlotID:  blockLSN.SlotID + slotIndex,
	}

	// TagBits at 0-1
	// Length at 2-3
	length := binary.LittleEndian.Uint16(data[2:4])
	_ = length

	// PrevRec at 4-13
	// FlagBits at 14-15
	rec.FlagBits = binary.LittleEndian.Uint16(data[14:16])

	// XdesId at 16-21
	rec.TransactionID = SQLXDES{
		High: binary.LittleEndian.Uint32(data[16:20]),
		Low:  binary.LittleEndian.Uint16(data[20:22]),
	}

	// Operation at 22
	rec.Operation = LogOperation(data[22])

	// Context at 23
	rec.Context = LogContext(data[23])

	// Page operation data for operations < 128
	if rec.Operation < 128 && len(data) >= 32 {
		rec.PageID = PageID{
			PageNo: int32(binary.LittleEndian.Uint32(data[24:28])),
			FileID: int16(binary.LittleEndian.Uint16(data[28:30])),
		}
		rec.SlotID = binary.LittleEndian.Uint16(data[30:32])
	}

	// AllocUnitID assembly
	if len(data) >= 48 {
		buf := [8]byte{0x00, 0x00, data[32], data[33], data[34], data[35], data[46], data[47]}
		rec.AllocUnitID = int64(binary.LittleEndian.Uint64(buf[:]))
	}

	// Server version from block
	if len(data) >= 2 {
		sv := binary.LittleEndian.Uint16(data[0:2])
		rec.ServerVersion = int(sv>>8) + 6
	}

	// Parse elements and row data
	if rec.Operation < 128 && len(data) > dataOffset+4 {
		rec.Elements = parseElements(data, dataOffset)
		parseRecordData(rec)
	}

	return rec
}

func parseElements(data []byte, dataOffset int) [][]byte {
	elemStart := dataOffset + 4
	if elemStart+2 > len(data) {
		return nil
	}

	elemCount := int(binary.LittleEndian.Uint16(data[elemStart : elemStart+2]))
	if elemCount <= 0 || elemCount > 20 {
		return nil
	}

	sizesStart := elemStart + 2
	if sizesStart+elemCount*2 > len(data) {
		return nil
	}

	sizes := make([]uint16, elemCount)
	for i := 0; i < elemCount; i++ {
		sizes[i] = binary.LittleEndian.Uint16(data[sizesStart+i*2 : sizesStart+i*2+2])
	}

	// Element data starts after size array, word-aligned
	dataPos := sizesStart + elemCount*2
	dataPos = (dataPos + 3) / 4 * 4

	elements := make([][]byte, elemCount)
	for i := 0; i < elemCount; i++ {
		sz := int(sizes[i])
		if dataPos+sz > len(data) {
			sz = len(data) - dataPos
			if sz < 0 {
				sz = 0
			}
		}
		if sz > 0 {
			elements[i] = make([]byte, sz)
			copy(elements[i], data[dataPos:dataPos+sz])
		}
		dataPos += sz
		// Word-align for next element
		dataPos = (dataPos + 3) / 4 * 4
	}

	return elements
}

func parseRecordData(rec *ParsedRecord) {
	switch rec.Operation {
	case LOP_INSERT_ROWS:
		if (rec.Context == LCX_HEAP || rec.Context == LCX_CLUSTERED) && len(rec.Elements) > 0 && len(rec.Elements[0]) >= 4 {
			rec.RowData = ParseRowData(rec.Elements[0])
		}

	case LOP_DELETE_ROWS:
		if (rec.Context == LCX_HEAP || rec.Context == LCX_CLUSTERED || rec.Context == LCX_MARK_AS_GHOST) && len(rec.Elements) > 0 && len(rec.Elements[0]) >= 4 {
			rec.RowData = ParseRowData(rec.Elements[0])
		}

	case LOP_MODIFY_ROW:
		if len(rec.Elements) > 2 && len(rec.Elements[2]) > 0 {
			rec.ModifyKeyRaw = rec.Elements[2]
		}
		if len(rec.Elements) > 0 {
			rec.PatchOldData = rec.Elements[0]
		}
		if len(rec.Elements) > 1 {
			rec.PatchNewData = rec.Elements[1]
		}
		// Read row offset from DataOffset-2
		if rec.DataOffset >= 2 && len(rec.RawData) >= rec.DataOffset {
			rec.PatchRowOffset = binary.LittleEndian.Uint16(rec.RawData[rec.DataOffset-2 : rec.DataOffset])
		}
		// CDC heap detection: rowOffset==0, LCX_HEAP, both elements have enough data
		if rec.PatchRowOffset == 0 && rec.Context == LCX_HEAP &&
			len(rec.Elements) > 1 && len(rec.Elements[0]) >= 4 && len(rec.Elements[1]) >= 4 {
			rec.ModifyOldRow = ParseRowData(rec.Elements[0])
			rec.ModifyNewRow = ParseRowData(rec.Elements[1])
		}

	case LOP_MODIFY_COLUMNS:
		if len(rec.Elements) > 2 && len(rec.Elements[2]) > 0 {
			rec.ModifyKeyRaw = rec.Elements[2]
		}
		// Parse offset pairs from elem[0]
		if len(rec.Elements) > 0 {
			parseModifyColumns(rec)
		}
	}
}

func parseModifyColumns(rec *ParsedRecord) {
	offsets := rec.Elements[0]
	if len(offsets) < 4 {
		return
	}

	regionCount := int(binary.LittleEndian.Uint16(offsets[0:2]))
	if regionCount <= 0 || 2+regionCount*4 > len(offsets) {
		return
	}

	regions := make([]ModifyColumnRegion, regionCount)
	for i := 0; i < regionCount; i++ {
		base := 2 + i*4
		regions[i].OldOffset = binary.LittleEndian.Uint16(offsets[base : base+2])
		regions[i].NewOffset = binary.LittleEndian.Uint16(offsets[base+2 : base+4])
	}

	// Old/new data pairs are in elements 4+
	for i := 0; i < regionCount && 4+i*2+1 < len(rec.Elements); i++ {
		regions[i].OldData = rec.Elements[4+i*2]
		regions[i].NewData = rec.Elements[4+i*2+1]
	}

	rec.ModifyColumnsRegions = regions
}

// ParseRowData parses the SQL Server internal row format.
func ParseRowData(data []byte) *RowData {
	if len(data) < 4 {
		return nil
	}

	row := &RowData{
		StatusA:        data[0],
		StatusB:        data[1],
		FixedEndOffset: binary.LittleEndian.Uint16(data[2:4]),
	}

	fixedEnd := int(row.FixedEndOffset)
	if fixedEnd > len(data) {
		fixedEnd = len(data)
	}
	if fixedEnd > 4 {
		row.FixedValues = make([]byte, fixedEnd-4)
		copy(row.FixedValues, data[4:fixedEnd])
	}

	pos := fixedEnd
	if pos+2 > len(data) {
		return row
	}

	row.ColumnCount = binary.LittleEndian.Uint16(data[pos : pos+2])
	pos += 2

	nullBitmapLen := (int(row.ColumnCount) + 7) / 8
	if pos+nullBitmapLen > len(data) {
		return row
	}
	row.NullBitmap = make([]byte, nullBitmapLen)
	copy(row.NullBitmap, data[pos:pos+nullBitmapLen])
	pos += nullBitmapLen

	if pos+2 > len(data) {
		return row
	}

	varColCount := int(binary.LittleEndian.Uint16(data[pos : pos+2]))
	pos += 2

	if varColCount > 0 && pos+varColCount*2 <= len(data) {
		offsets := make([]uint16, varColCount)
		for i := 0; i < varColCount; i++ {
			offsets[i] = binary.LittleEndian.Uint16(data[pos+i*2 : pos+i*2+2])
		}
		pos += varColCount * 2

		row.VarColumns = make([]VarColumnValue, varColCount)
		for i := 0; i < varColCount; i++ {
			endOff := offsets[i]
			isBLOB := endOff&0x8000 != 0
			endOff &= 0x7FFF

			startOff := uint16(pos)
			if i > 0 {
				startOff = offsets[i-1] & 0x7FFF
			}

			var colData []byte
			if int(startOff) < len(data) && int(endOff) <= len(data) && endOff > startOff {
				colData = make([]byte, endOff-startOff)
				copy(colData, data[startOff:endOff])
			}

			row.VarColumns[i] = VarColumnValue{
				Index:  i,
				IsBLOB: isBLOB,
				Data:   colData,
			}
		}
	}

	return row
}
