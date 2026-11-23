package protocol

import (
	"encoding/json"
	"strings"
	"testing"
)

func validInstallV2JSON() string {
	return `{"commandId":"command-1","operation":"service.install","serviceId":"service-1","parameters":{"formatVersion":2,"serviceId":"service-1","jobId":"job-1","nodeId":"node-1","egg":{"id":"egg-1","key":"discord","version":"1.0.0"},"runtime":{"image":"node:22-bookworm-slim"},"resources":{"memoryMb":512,"cpuPercent":100,"diskMb":1024},"catalog":{"workingDirectory":"/app","install":{"mode":"nodejs","packageManager":"npm"},"startup":{"mode":"node-file","entrypoint":"src/index.js"},"profileId":null,"runtimeVersion":null},"project":{"repositoryUrl":"https://github.com/example/discord-bot.git","reference":"Master","commit":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","subdirectory":"bot"},"diskPolicy":"MONITORED_STOP","variables":[{"key":"TOKEN","required":true}]}}`
}
func TestDecodeInstallV2PinnedGitProject(t *testing.T) {
	command, err := DecodeServiceInstallCommandV2([]byte(validInstallV2JSON()))
	if err != nil {
		t.Fatal(err)
	}
	if command.Parameters.Project.Subdirectory != "bot" || command.Parameters.Catalog.Startup.Mode != "node-file" {
		t.Fatal("project selection was lost")
	}
}
func TestDecodeInstallV2RejectsUntrustedFieldsAndPaths(t *testing.T) {
	for _, test := range []struct{ from, to string }{
		{`"subdirectory":"bot"`, `"subdirectory":"../bot"`}, {`"formatVersion":2`, `"formatVersion":2,"formatVersion":2`}, {`"resources":{`, `"resources":{"ports":[8080],`}, {`"cpuPercent":100`, `"cpuPercent":101`}, {`"https://github.com/example/discord-bot.git"`, `"https://user:token@github.com/ZabKoz/CaseWise.git"`}, {`"commit":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"`, `"commit":"Master"`}, {`"diskPolicy":"MONITORED_STOP"`, `"diskPolicy":"HARD_QUOTA"`}, {`"key":"TOKEN","required":true`, `"key":"TOKEN","required":true,"value":"secret"`},
	} {
		if _, err := DecodeServiceInstallCommandV2([]byte(strings.Replace(validInstallV2JSON(), test.from, test.to, 1))); err == nil {
			t.Fatalf("accepted invalid change %s", test.from)
		}
	}
	var raw map[string]any
	_ = json.Unmarshal([]byte(validInstallV2JSON()), &raw)
	raw["serviceId"] = "other"
	data, _ := json.Marshal(raw)
	if _, err := DecodeServiceInstallCommandV2(data); err == nil {
		t.Fatal("mismatched identity accepted")
	}
}

func TestConfiguredStartDecoderPreservesOperationBoundaries(t *testing.T) {
	for _, operation := range []string{"service.start", "service.restart"} {
		data := []byte(strings.Replace(validInstallV2JSON(), "service.install", operation, 1))
		command, err := DecodeServiceStartCommandV2(data)
		if err != nil || command.Operation != operation {
			t.Fatalf("configured start rejected: %v", err)
		}
		if _, err := DecodeServiceInstallCommandV2(data); err == nil {
			t.Fatal("start accepted as installation")
		}
	}
	for _, operation := range []string{"service.install", "service.stop", "server.start"} {
		data := []byte(strings.Replace(validInstallV2JSON(), "service.install", operation, 1))
		if _, err := DecodeServiceStartCommandV2(data); err == nil {
			t.Fatal("invalid configured start operation accepted")
		}
	}
}
