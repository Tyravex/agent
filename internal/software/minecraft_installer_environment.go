package software

import (
	"errors"
	"strings"
)

// HOME alone does not override Java's passwd-derived user.home. BuildTools
// starts child JVMs, so pass fixed properties through their inherited JVM option
// channel as well. Compiler archives exceed the helper's small /tmp tmpfs;
// keep their temporary files in this private, volume-backed installation stage.
// Never inherit operator or service-supplied JVM options.
func minecraftInstallerEnvironment(stage string) ([]string, error) {
	if stage == "" || strings.ContainsAny(stage, "\"'\r\n\x00") {
		return nil, errors.New("SOFTWARE_STAGE_INVALID")
	}
	properties := []string{"-Duser.home=" + stage, "-Dmaven.repo.local=" + stage + "/.m2/repository", "-Djava.io.tmpdir=" + stage, "-Djansi.passthrough=true", "-Dstyle.color=never"}
	for i, value := range properties {
		properties[i] = "\"" + value + "\""
	}
	return []string{"PATH=/opt/java/openjdk/bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin", "JAVA_HOME=/opt/java/openjdk", "HOME=" + stage, "TMPDIR=" + stage, "LANG=C.UTF-8", "GIT_CONFIG_NOSYSTEM=1", "GIT_TERMINAL_PROMPT=0", "JAVA_TOOL_OPTIONS=" + strings.Join(properties, " ")}, nil
}
