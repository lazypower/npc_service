package paths

import "log"

// LogProgress prints a per-file progress message.
func LogProgress(index, total int, path string) {
	log.Printf("INFO: Processing file %d/%d: %s", index, total, path)
}
