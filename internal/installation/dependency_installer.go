package installation

import "github.com/Tyravex/agent/internal/transport/protocol"

// Only fixed installer recipes are executable; manifests cannot supply shell code.
func dependencyInstallScript(install protocol.ServiceCatalogInstall) string {
	if install.Mode == "python" {
		return "cd \"$PROJECT_DIRECTORY\" && python -m venv .venv && if [ -f requirements.txt ]; then .venv/bin/python -m pip install --no-cache-dir -r requirements.txt; fi"
	}
	if install.PackageManager == "pnpm" {
		return "export COREPACK_HOME=/app/.corepack COREPACK_ENABLE_PROJECT_SPEC=0 COREPACK_DEFAULT_TO_LATEST=0 && cd \"$PROJECT_DIRECTORY\" && corepack prepare pnpm@10.10.0 --activate && corepack pnpm install --frozen-lockfile --store-dir /app/.pnpm-store && corepack pnpm run --if-present build"
	}
	return "export npm_config_cache=/app/project/.npm-cache npm_config_update_notifier=false && cd \"$PROJECT_DIRECTORY\" && if [ -f package-lock.json ]; then npm ci; else npm install; fi && npm run build --if-present"
}
