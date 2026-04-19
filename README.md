# LumberJack

A GUI viewer for SQL Server transaction logs. Opens both live `.ldf` files and `.trn` backup files and decodes the log records into something you can actually read — operation type, transaction ID, table, primary key, and row images.

![Screenshot](image.png)

## What it reads

- **`.ldf`** — live SQL Server log files. Detected by the VLF `LogFileHeader` tag (`0xAB`) at each page boundary.
- **`.trn`** — native SQL Server transaction log backups. Detected by the `TAPE` MTF header.

### Limitations

- **No encryption support.** If the database has TDE or the backup is encrypted, LumberJack cannot read it. Only plain (non-encrypted) logs with the expected header are accepted — anything else is rejected up front.

## Features

- Browse every log record in a VLF with LSN, transaction ID, operation, and context.
- Resolve table names and primary key values from dumped catalog metadata.
- Decode `LOP_INSERT_ROWS` / `LOP_DELETE_ROWS` / `LOP_MODIFY_ROW` payloads against the schema.
- Works on heap tables **if CDC is enabled on the table**. Enabling CDC forces SQL Server to log the full `sys`-row image for every DML on that table — even if the CDC capture job is disabled or never runs. Without CDC, heap-table modifications log a compact delta that can't be reconstructed standalone.

## Dumping metadata

The log itself only references tables and columns by internal IDs (object_id, allocation_unit_id, column_id). To display real names and decode column values you have to export the catalog from the source database first.

Run `dump_metadata.sql` against the database that produced the log:

```
sqlcmd -S <server> -d <YourDB> -i dump_metadata.sql -o metadata.json -y 0 -h -1
```

Trim any leading/trailing junk so the file is clean JSON, then point LumberJack at it alongside the log file.

## Building

Requires Go 1.26+ and a C toolchain (CGO is needed for the GUI). On Windows the included `build.bat` expects MinGW-w64 at `C:\msys64\mingw64\bin`:

```
build.bat
```

Or manually:

```
set CGO_ENABLED=1
go build -o tlogviewer.exe .
```

## Usage

GUI:

```
tlogviewer.exe <file.trn|file.ldf> [metadata.json]
```

CLI dump (stdout table of records):

```
tlogviewer.exe -dump <file.trn|file.ldf> [metadata.json]
```
