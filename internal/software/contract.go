package software

import "encoding/json"

type Selection struct {
	EggID         string `json:"eggId"`
	Engine        string `json:"engine"`
	GameVersion   string `json:"gameVersion,omitempty"`
	EngineVersion string `json:"engineVersion,omitempty"`
	Management    string `json:"management"`
}
type Plan struct {
	FormatVersion int `json:"formatVersion"`
	Input         struct {
		ExpectedUpdatedAt  string    `json:"expectedUpdatedAt"`
		Action             string    `json:"action"`
		Target             Selection `json:"target"`
		StartAfter         bool      `json:"startAfter"`
		RestoreOperationID string    `json:"restoreOperationId,omitempty"`
	} `json:"input"`
	Before             json.RawMessage `json:"before"`
	Payload            json.RawMessage `json:"payload"`
	Artifact           *Artifact       `json:"artifact"`
	KeepsData          bool            `json:"keepsData"`
	BackupRequired     bool            `json:"backupRequired"`
	Replaces           []string        `json:"replaces"`
	Preserves          []string        `json:"preserves"`
	Warnings           []string        `json:"warnings"`
	RestoreOperationID string          `json:"restoreOperationId,omitempty"`
}
type Artifact struct {
	GameVersion string `json:"gameVersion,omitempty"`
	Engine      string `json:"engine"`
	Version     string `json:"version"`
	URL         string `json:"url"`
	SHA256      string `json:"sha256,omitempty"`
	Bytes       int64  `json:"bytes,omitempty"`
	Loader      string `json:"loader,omitempty"`
	Installer   string `json:"installer,omitempty"`
}
