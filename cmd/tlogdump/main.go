// tlogdump is a CLI tool that parses a .trn file and dumps records to stdout.
// Usage: tlogdump <file.trn> [metadata.json]
package main

import (
	"fmt"
	"os"

	"tlogviewer/parser"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintf(os.Stderr, "Usage: %s <file.trn> [metadata.json]\n", os.Args[0])
		os.Exit(1)
	}

	trnPath := os.Args[1]
	var metaPath string
	if len(os.Args) > 2 {
		metaPath = os.Args[2]
	}

	// Load metadata
	var meta *parser.MetadataStore
	if metaPath != "" {
		var err error
		meta, err = parser.LoadMetadata(metaPath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Warning: metadata load failed: %v\n", err)
		} else {
			fmt.Fprintf(os.Stderr, "Loaded metadata: %d tables\n", len(meta.AllTableNames()))
		}
	}

	// Parse TRN
	fmt.Fprintf(os.Stderr, "Reading %s...\n", trnPath)
	vlfs, err := parser.ReadLogFile(trnPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	fmt.Fprintf(os.Stderr, "Found %d VLF(s)\n", len(vlfs))

	for i, vlf := range vlfs {
		fmt.Fprintf(os.Stderr, "  VLF[%d]: seq=%d, parity=0x%02X, data=%d bytes\n",
			i, vlf.SequenceNumber, vlf.Parity, len(vlf.RawLogData))
	}

	records, err := parser.ParseBlocks(vlfs)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	fmt.Fprintf(os.Stderr, "Parsed %d records\n\n", len(records))

	// Build display records
	display := parser.BuildDisplayRecords(records, meta)

	// Print header
	fmt.Printf("%-6s %-26s %-14s %-8s %-22s %-16s %-15s %s\n",
		"#", "LSN", "TxID", "Event", "Operation", "Context", "Table", "PK")
	fmt.Println(repeat('-', 130))

	for _, d := range display {
		evt := d.EventType
		if evt == "" {
			evt = "-"
		}
		fmt.Printf("%-6d %-26s %-14s %-8s %-22s %-16s %-15s %s\n",
			d.Index, d.LSN, d.TxID, evt, d.Operation, d.Context, d.TableName, d.PrimaryKey)
	}

	// Summary
	var inserts, updates, deletes, other int
	for _, d := range display {
		switch d.EventType {
		case "INSERT":
			inserts++
		case "UPDATE":
			updates++
		case "DELETE":
			deletes++
		default:
			other++
		}
	}
	fmt.Fprintf(os.Stderr, "\nSummary: %d INSERT, %d UPDATE, %d DELETE, %d other\n",
		inserts, updates, deletes, other)
}

func repeat(ch byte, n int) string {
	b := make([]byte, n)
	for i := range b {
		b[i] = ch
	}
	return string(b)
}
