package buildinfo

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"
)

func TestReleaseWorkflowInjectsExecutableIdentity(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("test source location unavailable")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
	data, err := os.ReadFile(filepath.Join(root, ".github", "workflows", "release.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var workflow struct {
		Jobs map[string]struct {
			Steps []struct {
				Name string `yaml:"name"`
				Run  string `yaml:"run"`
			} `yaml:"steps"`
		} `yaml:"jobs"`
	}
	if err = yaml.Unmarshal(data, &workflow); err != nil {
		t.Fatal(err)
	}
	var build string
	for _, step := range workflow.Jobs["build"].Steps {
		if step.Name == "Build binary" {
			build = step.Run
		}
	}
	pattern := regexp.MustCompile(`-X (github\.com/Tyravex/agent/[A-Za-z0-9_/.]+)=\$(VERSION|COMMIT|BUILD_DATE)`)
	matches := pattern.FindAllStringSubmatch(build, -1)
	if len(matches) != 3 {
		t.Fatal("release build must declare all three identity flags")
	}
	values := map[string]string{
		"VERSION":    "0.0.0-release-test",
		"COMMIT":     strings.Repeat("a", 40),
		"BUILD_DATE": "2026-12-16T00:00:00Z",
	}
	var flags []string
	for _, match := range matches {
		flags = append(flags, "-X", match[1]+"="+values[match[2]])
	}
	binary := filepath.Join(t.TempDir(), "agent-identity-test")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, "go", "build", "-trimpath", "-ldflags", strings.Join(flags, " "), "-o", binary, "./cmd/tyravex-agent")
	command.Dir = root
	command.Env = append(os.Environ(), "GOOS="+runtime.GOOS, "GOARCH="+runtime.GOARCH, "CGO_ENABLED=0")
	if output, buildErr := command.CombinedOutput(); buildErr != nil {
		t.Fatalf("release fixture build failed: %v\n%s", buildErr, output)
	}
	// The version command exits before configuration, transport or service startup.
	output, err := exec.CommandContext(ctx, binary, "version", "--json").Output()
	if err != nil {
		t.Fatal(err)
	}
	var info Info
	if err = json.Unmarshal(output, &info); err != nil {
		t.Fatal(err)
	}
	if info.Version != values["VERSION"] || info.Commit != values["COMMIT"] || info.BuildDate != values["BUILD_DATE"] {
		t.Fatalf("workflow flags did not set the executable identity: %+v", info)
	}
	if info.OS != runtime.GOOS || info.Arch != runtime.GOARCH {
		t.Fatalf("incorrect native release platform: %+v", info)
	}
}
