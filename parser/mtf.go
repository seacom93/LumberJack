package parser

import (
	"encoding/binary"
	"fmt"
	"io"
	"os"
)

const (
	tagTAPE uint32 = 0x45504154
	tagSFMB uint32 = 0x424D4653
	tagSSET uint32 = 0x54455353
	tagMSTL uint32 = 0x4C54534D
	tagMQTL uint32 = 0x4C54514D
	tagESET uint32 = 0x54455345
	tagSPAD uint32 = 0x44415053
	tagAPAD uint32 = 0x44415041

	blockAlignment = 1024
)

// ReadTRN reads a .trn file and extracts VLF info (raw log data with parity/fileId).
func ReadTRN(path string) ([]VLFInfo, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open trn: %w", err)
	}
	defer f.Close()

	data, err := io.ReadAll(f)
	if err != nil {
		return nil, fmt.Errorf("read trn: %w", err)
	}

	if len(data) < 4 {
		return nil, fmt.Errorf("file too small")
	}

	tag := binary.LittleEndian.Uint32(data[0:4])
	if tag != tagTAPE {
		return nil, fmt.Errorf("not a valid TRN file: expected TAPE header, got %08X", tag)
	}

	var vlfs []VLFInfo
	pos := 0

	for pos+4 <= len(data) {
		blockTag := binary.LittleEndian.Uint32(data[pos : pos+4])

		switch blockTag {
		case tagMSTL:
			vlf, nextPos := parseMSTL(data, pos)
			if vlf != nil {
				vlfs = append(vlfs, *vlf)
			}
			pos = nextPos

		default:
			pos = nextAligned(pos+blockAlignment, blockAlignment)
		}

		if pos <= 0 || pos >= len(data) {
			break
		}
	}

	if len(vlfs) == 0 {
		return nil, fmt.Errorf("no MSTL/MQTL log data found in TRN file")
	}

	return vlfs, nil
}

func parseMSTL(data []byte, pos int) (*VLFInfo, int) {
	if pos+52 > len(data) {
		return nil, len(data)
	}

	// DBLK common header:
	//   offset 0: Block Type (4 bytes) = MSTL
	//   offset 4: Block Attributes (4 bytes)
	//   offset 8: OffsetToFirstEvent (2 bytes)
	offsetToFirstEvent := binary.LittleEndian.Uint16(data[pos+8 : pos+10])

	// Walk streams to find MQTL
	var logData []byte

	if offsetToFirstEvent > 0 {
		streamStart := pos + int(offsetToFirstEvent)
		logData = walkStreams(data, streamStart)
	}

	// Find next DBLK
	nextPos := nextAligned(pos+blockAlignment, blockAlignment)
	for nextPos+4 <= len(data) {
		nextTag := binary.LittleEndian.Uint32(data[nextPos : nextPos+4])
		if isDblkTag(nextTag) {
			break
		}
		nextPos += blockAlignment
	}

	if len(logData) == 0 {
		return nil, nextPos
	}

	// Infer SequenceNumber (FileID) and Parity from the first log block.
	// Before parity restoration, block[0] is the parity byte.
	// The FileID of the first block is at offset 12 (uint32 LE) in the raw block data.
	// This field is NOT affected by parity (it's not at a sector boundary).
	var seqNum uint32
	var parity byte
	if len(logData) >= 16 {
		// The parity byte has format: [integrity(0x10)] | [parity(0x40 or 0x80)]
		// Extract the parity generation bits (0x60 mask covers both parity bits)
		rawParity := logData[0]
		parity = rawParity & 0x60 // Keep only the parity bits
		if parity == 0 {
			parity = rawParity & 0xE0 // Wider mask as fallback
		}
		seqNum = binary.LittleEndian.Uint32(logData[12:16])
	}

	return &VLFInfo{
		SequenceNumber: seqNum,
		Parity:         parity,
		RawLogData:     logData,
	}, nextPos
}

func walkStreams(data []byte, streamStart int) []byte {
	var logData []byte
	spos := streamStart

	for spos+22 <= len(data) {
		stag := binary.LittleEndian.Uint32(data[spos : spos+4])

		// Stop at zeroes or DBLK markers
		if stag == 0 || isDblkTag(stag) {
			break
		}

		// Stream header: 4 byte type + 18 byte header
		// Header layout: [0-1] FSAttrs [2-3] MFAttrs [4-11] Length [12-13] Encrypt [14-15] Compress [16-17] Checksum
		streamLen := binary.LittleEndian.Uint64(data[spos+8 : spos+16])
		streamDataStart := spos + 22

		if stag == tagMQTL && streamLen >= 2 {
			// MQTL: skip 2-byte prefix, rest is raw log data
			dataStart := streamDataStart + 2
			dataEnd := streamDataStart + int(streamLen)
			if dataEnd > len(data) {
				dataEnd = len(data)
			}
			if dataStart < dataEnd {
				chunk := make([]byte, dataEnd-dataStart)
				copy(chunk, data[dataStart:dataEnd])
				logData = append(logData, chunk...)
			}
		}

		// Advance to next stream (4-byte aligned)
		nextStream := streamDataStart + int(streamLen)
		nextStream = (nextStream + 3) & ^3
		if nextStream <= spos {
			break
		}
		spos = nextStream
	}

	return logData
}

func isDblkTag(tag uint32) bool {
	switch tag {
	case tagTAPE, tagSFMB, tagSSET, tagMSTL, tagESET, tagSPAD:
		return true
	}
	return false
}

func nextAligned(pos, alignment int) int {
	return ((pos + alignment - 1) / alignment) * alignment
}
