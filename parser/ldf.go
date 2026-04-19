package parser

import (
	"encoding/binary"
	"fmt"
	"io"
	"os"
)

const (
	ldfPageSize       = 8192
	ldfFileHeaderPage = 0      // Page 0 is the FILE_HEADER (proprietary, skip)
	logFileHeaderTag  = 0xAB   // First byte of every LogFileHeader
)

// LogFileHeader is the SQL Server LDF VLF header (at the start of each VLF page).
type LogFileHeader struct {
	FixedValue  uint8  // 0xAB
	Parity      uint8
	VersionNo   uint16
	FileSeqNo   uint32 // VLF FileId
	Status      uint32
	WriteSeqNo  uint32
	FileSize    uint64 // total size of this VLF in bytes (including header page)
	StartOffset uint64 // file offset of this VLF
}

// ReadLDF reads a SQL Server .ldf file and extracts VLF info, identical in shape
// to ReadTRN's output so the rest of the pipeline can consume it unchanged.
func ReadLDF(path string) ([]VLFInfo, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open ldf: %w", err)
	}
	defer f.Close()

	data, err := io.ReadAll(f)
	if err != nil {
		return nil, fmt.Errorf("read ldf: %w", err)
	}

	if len(data) < ldfPageSize*2 {
		return nil, fmt.Errorf("ldf file too small: %d bytes", len(data))
	}

	var vlfs []VLFInfo

	// Walk page-aligned boundaries looking for LogFileHeaders.
	// We start at page 1 (skip page 0 = FILE_HEADER).
	pos := ldfPageSize
	for pos+ldfPageSize <= len(data) {
		hdr, ok := readLogFileHeader(data, pos)
		if !ok {
			// Not a VLF header at this offset — try next page boundary.
			pos += ldfPageSize
			continue
		}

		// Skip unused VLFs (never written: parity=0, fileSeq=0, writeSeq=0)
		if hdr.FileSeqNo == 0 || hdr.Parity == 0 {
			// Still advance by FileSize so we don't waste time scanning empty space
			advance := int(hdr.FileSize)
			if advance < ldfPageSize {
				advance = ldfPageSize
			}
			pos += advance
			continue
		}

		// Log blocks begin one page after the VLF header.
		dataStart := pos + ldfPageSize
		dataEnd := pos + int(hdr.FileSize)
		if dataEnd > len(data) {
			dataEnd = len(data)
		}
		if dataStart >= dataEnd {
			pos += ldfPageSize
			continue
		}

		logData := make([]byte, dataEnd-dataStart)
		copy(logData, data[dataStart:dataEnd])

		vlfs = append(vlfs, VLFInfo{
			SequenceNumber: hdr.FileSeqNo,
			Parity:         hdr.Parity,
			RawLogData:     logData,
		})

		// Advance to the next VLF
		advance := int(hdr.FileSize)
		if advance < ldfPageSize {
			advance = ldfPageSize
		}
		pos += advance
	}

	if len(vlfs) == 0 {
		return nil, fmt.Errorf("no usable VLFs found in LDF file")
	}

	return vlfs, nil
}

func readLogFileHeader(data []byte, pos int) (LogFileHeader, bool) {
	if pos+32 > len(data) {
		return LogFileHeader{}, false
	}
	if data[pos] != logFileHeaderTag {
		return LogFileHeader{}, false
	}
	hdr := LogFileHeader{
		FixedValue:  data[pos],
		Parity:      data[pos+1],
		VersionNo:   binary.LittleEndian.Uint16(data[pos+2 : pos+4]),
		FileSeqNo:   binary.LittleEndian.Uint32(data[pos+4 : pos+8]),
		Status:      binary.LittleEndian.Uint32(data[pos+8 : pos+12]),
		WriteSeqNo:  binary.LittleEndian.Uint32(data[pos+12 : pos+16]),
		FileSize:    binary.LittleEndian.Uint64(data[pos+16 : pos+24]),
		StartOffset: binary.LittleEndian.Uint64(data[pos+24 : pos+32]),
	}
	// Sanity-check FileSize: must be a positive multiple of page size and not absurd
	if hdr.FileSize < ldfPageSize || hdr.FileSize > uint64(len(data)) {
		return LogFileHeader{}, false
	}
	return hdr, true
}
