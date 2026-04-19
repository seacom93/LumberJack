package parser

import (
	"encoding/binary"
	"fmt"
)

// BlobNodeKey identifies a blob node by its page location.
type BlobNodeKey struct {
	PageNo int32
	FileID int16
	SlotID uint16
}

// BlobNodeIndex indexes blob nodes from LOP_INSERT_ROWS with LCX_TEXT_MIX/LCX_TEXT_TREE context.
type BlobNodeIndex struct {
	nodes map[BlobNodeKey][]byte
}

// NewBlobNodeIndex creates an empty blob node index.
func NewBlobNodeIndex() *BlobNodeIndex {
	return &BlobNodeIndex{nodes: make(map[BlobNodeKey][]byte)}
}

// AddRecord indexes a record if it's a text/blob insert.
func (idx *BlobNodeIndex) AddRecord(rec *ParsedRecord) {
	if rec.Operation != LOP_INSERT_ROWS {
		return
	}
	if rec.Context != LCX_TEXT_MIX && rec.Context != LCX_TEXT_TREE {
		return
	}
	if len(rec.Elements) == 0 || len(rec.Elements[0]) == 0 {
		return
	}

	key := BlobNodeKey{
		PageNo: rec.PageID.PageNo,
		FileID: rec.PageID.FileID,
		SlotID: rec.SlotID,
	}
	nodeData := make([]byte, len(rec.Elements[0]))
	copy(nodeData, rec.Elements[0])
	idx.nodes[key] = nodeData
}

// Resolve follows blob descriptor links to reconstruct the full value.
func (idx *BlobNodeIndex) Resolve(descriptor []byte) ([]byte, error) {
	if len(descriptor) < 2 {
		return nil, fmt.Errorf("descriptor too short")
	}

	descType := binary.LittleEndian.Uint16(descriptor[0:2])

	switch descType {
	case 4: // MaxRoot
		return idx.resolveMaxRoot(descriptor)
	default:
		return nil, fmt.Errorf("unsupported LOB descriptor type %d", descType)
	}
}

func (idx *BlobNodeIndex) resolveMaxRoot(descriptor []byte) ([]byte, error) {
	if len(descriptor) < 10 {
		return nil, fmt.Errorf("MaxRoot descriptor too short")
	}

	// Header is 10 bytes, then links of 12 bytes each
	linkStart := 10
	var result []byte

	for pos := linkStart; pos+12 <= len(descriptor); pos += 12 {
		size := binary.LittleEndian.Uint32(descriptor[pos : pos+4])
		pageNo := int32(binary.LittleEndian.Uint32(descriptor[pos+4 : pos+8]))
		fileID := int16(binary.LittleEndian.Uint16(descriptor[pos+8 : pos+10]))
		slotID := binary.LittleEndian.Uint16(descriptor[pos+10 : pos+12])

		key := BlobNodeKey{PageNo: pageNo, FileID: fileID, SlotID: slotID}
		nodeData, ok := idx.nodes[key]
		if !ok {
			return result, fmt.Errorf("blob node not found: page=%d:%d slot=%d", fileID, pageNo, slotID)
		}

		data, err := idx.extractNodeData(nodeData, int(size))
		if err != nil {
			return result, fmt.Errorf("extract node: %w", err)
		}
		result = append(result, data...)
	}

	return result, nil
}

func (idx *BlobNodeIndex) extractNodeData(nodeData []byte, expectedSize int) ([]byte, error) {
	if len(nodeData) < 14 {
		return nil, fmt.Errorf("node data too short")
	}

	nodeType := nodeData[12]

	switch nodeType {
	case 0: // SmallRoot — inline data at offset 20
		if len(nodeData) > 20 {
			data := nodeData[20:]
			if len(data) > expectedSize && expectedSize > 0 {
				data = data[:expectedSize]
			}
			return data, nil
		}
		return nil, fmt.Errorf("SmallRoot node too short")

	case 3: // LargeData — raw data at offset 14
		if len(nodeData) > 14 {
			data := nodeData[14:]
			if len(data) > expectedSize && expectedSize > 0 {
				data = data[:expectedSize]
			}
			return data, nil
		}
		return nil, fmt.Errorf("LargeData node too short")

	case 4, 5: // LargeRoot — links at offset 24
		if len(nodeData) < 24 {
			return nil, fmt.Errorf("LargeRoot node too short")
		}
		var result []byte
		for pos := 24; pos+12 <= len(nodeData); pos += 12 {
			size := binary.LittleEndian.Uint32(nodeData[pos : pos+4])
			pageNo := int32(binary.LittleEndian.Uint32(nodeData[pos+4 : pos+8]))
			fileID := int16(binary.LittleEndian.Uint16(nodeData[pos+8 : pos+10]))
			slotID := binary.LittleEndian.Uint16(nodeData[pos+10 : pos+12])

			key := BlobNodeKey{PageNo: pageNo, FileID: fileID, SlotID: slotID}
			childData, ok := idx.nodes[key]
			if !ok {
				return result, fmt.Errorf("child blob node not found")
			}
			data, err := idx.extractNodeData(childData, int(size))
			if err != nil {
				return result, err
			}
			result = append(result, data...)
		}
		return result, nil

	case 8: // NullRoot — empty
		return nil, nil

	default:
		return nil, fmt.Errorf("unknown blob node type %d", nodeType)
	}
}

// BuildBlobIndex builds a blob node index from all parsed records.
func BuildBlobIndex(records []ParsedRecord) *BlobNodeIndex {
	idx := NewBlobNodeIndex()
	for i := range records {
		idx.AddRecord(&records[i])
	}
	return idx
}
