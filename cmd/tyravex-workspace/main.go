package main

import (
	"encoding/json"
	"github.com/Tyravex/agent/internal/workspacefs"
	"io"
	"os"
)

func main() {
	var request workspacefs.Request
	file, err := os.Open("/request/request.json")
	if err != nil {
		result(nil, err)
		return
	}
	defer file.Close()
	decoder := json.NewDecoder(io.LimitReader(file, 12*1024*1024))
	decoder.DisallowUnknownFields()
	if err = decoder.Decode(&request); err != nil {
		result(nil, err)
		return
	}
	var data map[string]any
	if request.Transfer != nil {
		data, err = workspacefs.RunTransfer("/data", "/backups", "/transfer", *request.Transfer, request.MaxBytes)
	} else {
		data, err = workspacefs.Run("/data", "/backups", request)
	}
	result(data, err)
}
func result(data map[string]any, err error) {
	if err != nil {
		_ = json.NewEncoder(os.Stdout).Encode(map[string]any{"ok": false, "error": workspacefs.ErrorCode(err)})
		return
	}
	_ = json.NewEncoder(os.Stdout).Encode(map[string]any{"ok": true, "data": data})
}
