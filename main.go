package main

import (
	"flag"
	"fmt"
	"os"

	"tlogviewer/parser"
	"tlogviewer/ui"
)

func main() {
	dump := flag.Bool("dump", false, "Dump records to stdout instead of launching GUI")
	flag.Parse()

	args := flag.Args()
	var trnPath, metaPath string
	if len(args) > 0 {
		trnPath = args[0]
	}
	if len(args) > 1 {
		metaPath = args[1]
	}

	if *dump {
		runDump(trnPath, metaPath)
		return
	}

	app := ui.NewApp()
	if trnPath != "" {
		app.SetTRNPath(trnPath)
	}
	if metaPath != "" {
		app.SetMetadataPath(metaPath)
	}

	fmt.Println("Starting LogUI - SQL Server Transaction Log Viewer")
	app.Run()
}

func runDump(trnPath, metaPath string) {
	if trnPath == "" {
		fmt.Fprintf(os.Stderr, "Usage: tlogviewer -dump <file.trn> [metadata.json]\n")
		os.Exit(1)
	}

	var meta *parser.MetadataStore
	if metaPath != "" {
		var err error
		meta, err = parser.LoadMetadata(metaPath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Warning: %v\n", err)
		}
	}

	vlfs, err := parser.ReadLogFile(trnPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	records, err := parser.ParseBlocks(vlfs)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	display := parser.BuildDisplayRecords(records, meta)

	fmt.Printf("%-6s %-26s %-14s %-8s %-22s %-16s %-15s %s\n",
		"#", "LSN", "TxID", "Event", "Operation", "Context", "Table", "PK")

	for _, d := range display {
		evt := d.EventType
		if evt == "" {
			evt = "-"
		}
		fmt.Printf("%-6d %-26s %-14s %-8s %-22s %-16s %-15s %s\n",
			d.Index, d.LSN, d.TxID, evt, d.Operation, d.Context, d.TableName, d.PrimaryKey)
	}
}
