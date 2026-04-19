package parser

import "strings"

// ReadLogFile reads a SQL Server log file (TRN backup or LDF live log) and
// returns the extracted VLFs. File type is detected by extension.
func ReadLogFile(path string) ([]VLFInfo, error) {
	if strings.HasSuffix(strings.ToLower(path), ".ldf") {
		return ReadLDF(path)
	}
	return ReadTRN(path)
}
