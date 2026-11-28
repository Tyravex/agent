package installation

import (
	"strings"
	"testing"
)

func TestMinecraftNativeSettingsPreserveOlderJavaVersions(t *testing.T) {
	for _, major := range []int{8, 17, 21, 25} {
		args := strings.Join(minecraftJavaArguments(major), " ")
		for _, property := range []string{"-Djna.tmpdir=/run/tyravex-native", "-Dio.netty.native.workdir=/run/tyravex-native", "-jar server.jar nogui"} {
			if !strings.Contains(args, property) {
				t.Fatal("native settings missing", major, args)
			}
		}
		if strings.Contains(args, "--enable-native-access=") != (major >= 24) {
			t.Fatal("incompatible Java option", major, args)
		}
	}
	payload := testPayload(t)
	if len(minecraftRuntimeMounts(payload)) != 0 {
		t.Fatal("non-Minecraft service received executable tmpfs")
	}
	payload.Project.Kind = "minecraft"
	mount := strings.Join(minecraftRuntimeMounts(payload), " ")
	if !strings.Contains(mount, "/run/tyravex-native:rw,exec,nosuid,nodev,size=64m,mode=0700,uid=1000,gid=1000") {
		t.Fatal("unbounded or incorrectly owned native directory", mount)
	}
}
