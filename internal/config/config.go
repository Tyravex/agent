package config

import "time"

type Config struct {
	BackupProvider        string
	BackupResticBinary    string
	PanelURL              string
	PanelCAFile           string
	NodeID                string
	NodeToken             string
	HeartbeatInterval     time.Duration
	DockerEnabled         bool
	DockerHost            string
	ServicesEnabled       bool
	ServiceStateDirectory string
	APIListen             string
	APIToken              string
}
