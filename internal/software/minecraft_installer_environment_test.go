package software

import (
	"strings"
	"testing"
)

func TestMinecraftInstallerEnvironmentKeepsChildJavaCachesInsideStage(t *testing.T) {
	t.Setenv("JAVA_TOOL_OPTIONS", "-javaagent:/foreign.jar")
	t.Setenv("MAVEN_OPTS", "-Dmaven.repo.local=/foreign")
	stage := "/data/project/.tyravex-software/fresh stage"
	env, err := minecraftInstallerEnvironment(stage)
	if err != nil {
		t.Fatal(err)
	}
	if len(env) != 8 {
		t.Fatalf("unexpected environment size %d", len(env))
	}
	joined := strings.Join(env, "\n")
	for _, want := range []string{"HOME=" + stage, "TMPDIR=" + stage, `"-Djava.io.tmpdir=` + stage + `"`, `"-Duser.home=` + stage + `"`, `"-Dmaven.repo.local=` + stage + `/.m2/repository"`, `"-Djansi.passthrough=true"`, "GIT_TERMINAL_PROMPT=0"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing bounded property %s", want)
		}
	}
	for _, bad := range []string{"/home/ubuntu", "/foreign", "MAVEN_OPTS=", "-javaagent:"} {
		if strings.Contains(joined, bad) {
			t.Fatal("untrusted operator option propagated")
		}
	}
}
func TestMinecraftInstallerEnvironmentRejectsAmbiguousJvmOptionPaths(t *testing.T) {
	for _, stage := range []string{"", `/data/" -javaagent:other`, "/data/quote'", "/data/line\nnext", "/data/line\rnext", "/data/nul\x00next"} {
		if _, err := minecraftInstallerEnvironment(stage); err == nil || err.Error() != "SOFTWARE_STAGE_INVALID" {
			t.Fatal("ambiguous JVM option path accepted")
		}
	}
}
