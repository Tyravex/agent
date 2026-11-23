package installation

import (
	"github.com/Tyravex/agent/internal/transport/protocol"
	"strings"
	"testing"
)

func TestPNPMUsesPinnedManagerAndFrozenLockfile(t *testing.T) {
	script := dependencyInstallScript(protocol.ServiceCatalogInstall{Mode: "nodejs", PackageManager: "pnpm"})
	for _, required := range []string{"pnpm@10.10.0", "COREPACK_ENABLE_PROJECT_SPEC=0", "--frozen-lockfile", "--store-dir /app/.pnpm-store", "cd \"$PROJECT_DIRECTORY\"", "run --if-present build"} {
		if !strings.Contains(script, required) {
			t.Fatalf("missing installer constraint %s", required)
		}
	}
	if strings.Contains(script, "&& npm ") {
		t.Fatal("pnpm profile fell back to npm")
	}
	catalog := protocol.ServiceInstallCatalog{WorkingDirectory: "/app", Install: protocol.ServiceCatalogInstall{Mode: "nodejs", PackageManager: "pnpm"}, Startup: protocol.ServiceCatalogStartup{Mode: "node-file"}}
	entry := "dist/main.js"
	catalog.Startup.Entrypoint = &entry
	if err := protocol.ValidateServiceInstallCatalog(catalog); err != nil {
		t.Fatal(err)
	}
	catalog.Install.PackageManager = "shell"
	if err := protocol.ValidateServiceInstallCatalog(catalog); err == nil {
		t.Fatal("accepted unimplemented installer")
	}
}

func TestNPMCacheUsesPersistentDiskBudget(t *testing.T) {
	script := dependencyInstallScript(protocol.ServiceCatalogInstall{Mode: "nodejs", PackageManager: "npm"})
	if !strings.Contains(script, "npm_config_cache=/app/project/.npm-cache") {
		t.Fatal("npm cache must not exhaust the 64 MiB temporary filesystem")
	}
	for _, required := range []string{"npm ci", "npm install", "npm run build --if-present"} {
		if !strings.Contains(script, required) {
			t.Fatal("missing npm installer behavior")
		}
	}
}
