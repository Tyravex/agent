package steamgames

import "strings"

// Dedicated servers may contain spaces in their compiled executable names.
// Single-quote the complete path so installation checks retain one argument.
func quotedInstallBinaryPath(binary string) string {
	return "'" + strings.ReplaceAll("/app/project/"+binary, "'", "'\"'\"'") + "'"
}
