package installation

import "github.com/Tyravex/agent/internal/transport/protocol"

func minecraftProjectArguments(project protocol.ServiceGitProject) []string {
	args := minecraftJavaArguments(project.JavaMajor)
	if project.SoftwareArtifact != nil && project.SoftwareArtifact.Engine == "canvas" {
		args = append([]string{"--add-modules=jdk.incubator.vector"}, args...)
	}
	if project.SoftwareArtifact != nil && project.SoftwareArtifact.Engine == "spongevanilla" {
		// Use the upstream plain stdin console; do not construct JLine history readers.
		args = append([]string{"-Dterminal.jline=false", "-Dterminal.ansi=false", "--enable-native-access=io.netty.common"}, args...)
	}
	if project.SoftwareArtifact != nil && project.SoftwareArtifact.Engine == "spongeforge" {
		// Keep JLine disabled and reject native Guava collection deserialization.
		args = append([]string{"-Dterminal.jline=false", "-Dterminal.ansi=false", "-Djdk.serialFilter=!com.google.common.collect.**;*"}, args...)
	}
	if project.Kind == "minecraft-proxy" {
		return args[:len(args)-1]
	}
	if project.SoftwareArtifact != nil && project.SoftwareArtifact.ArgumentsFile() != "" {
		args = append(args[:len(args)-3], "@"+project.SoftwareArtifact.ArgumentsFile(), "nogui")
	}
	return args
}

const minecraftNativeDirectory = "/run/tyravex-native"

func minecraftRuntimeMounts(payload protocol.ServiceInstallPayloadV2) []string {
	if payload.Project.Kind != "minecraft" && payload.Project.Kind != "minecraft-proxy" {
		return nil
	}
	return []string{"--tmpfs", minecraftNativeDirectory + ":rw,exec,nosuid,nodev,size=64m,mode=0700,uid=1000,gid=1000"}
}

func minecraftJavaArguments(major int) []string {
	args := []string{"-Xms128M", "-XX:MaxRAMPercentage=75.0", "-Djna.tmpdir=" + minecraftNativeDirectory, "-Dio.netty.native.workdir=" + minecraftNativeDirectory}
	if major >= 24 {
		args = append(args, "--enable-native-access=ALL-UNNAMED")
	}
	return append(args, "-jar", "server.jar", "nogui")
}
