package main

import (
	"encoding/json"
	subsystem "github.com/Tyravex/agent/internal/sftp"
	"io"
	"os"
)

type stream struct {
	io.Reader
	io.Writer
}

func (stream) Close() error { return nil }
func main() {
	var g subsystem.Grant
	if json.Unmarshal([]byte(os.Getenv("TYRAVEX_SFTP_GRANT")), &g) != nil {
		os.Exit(1)
	}
	if err := subsystem.ServeFiles(stream{os.Stdin, os.Stdout}, "/data", g); err != nil && err != io.EOF {
		os.Exit(1)
	}
}
