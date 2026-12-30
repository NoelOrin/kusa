package launch

import (
	"strings"
	"testing"

	"github.com/NoelOrin/kusa/internal/mc/version"
)

func baseOptions() Options {
	return Options{
		JavaPath:         "/java/bin/java",
		Classpath:        "/libs/a.jar:/libs/b.jar",
		NativesDirectory: "/natives",
		MemoryMB:         2048,
		Manifest: version.Manifest{
			ID:        "1.20.4",
			MainClass: "net.minecraft.client.main.Main",
			Arguments: &version.Arguments{
				JVM: []version.Argument{
					{Value: "-Djava.library.path=${natives_directory}"},
					{Value: "-cp"},
					{Value: "${classpath}"},
				},
				Game: []version.Argument{
					{Value: "--username"},
					{Value: "${auth_player_name}"},
					{Value: "--version"},
					{Value: "${version_name}"},
				},
			},
		},
		Vars: Vars{
			AuthPlayerName: "Steve",
			VersionName:    "1.20.4",
		},
		Env: &version.Environment{OS: "darwin", Arch: "arm64"},
	}
}

func TestBuildProducesJavaCommand(t *testing.T) {
	cmd, err := Build(baseOptions())
	if err != nil {
		t.Fatal(err)
	}
	if cmd.Path != "/java/bin/java" {
		t.Fatalf("Path = %q", cmd.Path)
	}
	joined := strings.Join(cmd.Args, " ")

	if !strings.Contains(joined, "-Xmx2048M") {
		t.Fatalf("缺少内存参数: %s", joined)
	}
	if !strings.Contains(joined, "-Djava.library.path=/natives") {
		t.Fatalf("native 路径未替换: %s", joined)
	}
	if !strings.Contains(joined, "net.minecraft.client.main.Main") {
		t.Fatalf("缺少 mainClass: %s", joined)
	}
	if !strings.Contains(joined, "--username Steve") {
		t.Fatalf("玩家名未替换: %s", joined)
	}
}

func TestBuildOrdersJvmBeforeMainClassAndGameAfter(t *testing.T) {
	cmd, err := Build(baseOptions())
	if err != nil {
		t.Fatal(err)
	}

	mainIdx, gameIdx := -1, -1
	for i, a := range cmd.Args {
		if a == "net.minecraft.client.main.Main" {
			mainIdx = i
		}
		if a == "--username" {
			gameIdx = i
		}
	}
	if mainIdx < 0 || gameIdx < 0 {
		t.Fatalf("找不到关键参数: %v", cmd.Args)
	}
	if !(mainIdx < gameIdx) {
		t.Fatalf("game 参数必须在 mainClass 之后，main=%d game=%d", mainIdx, gameIdx)
	}
}

func TestBuildFiltersByPlatform(t *testing.T) {
	opts := baseOptions()
	opts.Manifest.Arguments.Game = append(opts.Manifest.Arguments.Game,
		version.Argument{
			Values: []string{"--demo"},
			Rules:  []version.Rule{{Action: "allow", OS: &version.OSRule{Name: "windows"}}},
		},
	)

	cmd, err := Build(opts)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.Join(cmd.Args, " "), "--demo") {
		t.Fatal("windows 专属参数不该出现在 darwin 上")
	}
}

func TestBuildIncludesMatchingPlatformRule(t *testing.T) {
	opts := baseOptions()
	opts.Env = &version.Environment{OS: "windows", Arch: "x64"}
	opts.Manifest.Arguments.Game = append(opts.Manifest.Arguments.Game,
		version.Argument{
			Values: []string{"--demo"},
			Rules:  []version.Rule{{Action: "allow", OS: &version.OSRule{Name: "windows"}}},
		},
	)

	cmd, err := Build(opts)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(cmd.Args, " "), "--demo") {
		t.Fatal("windows 上应包含该参数")
	}
}

func TestBuildRequiresJava(t *testing.T) {
	opts := baseOptions()
	opts.JavaPath = ""
	if _, err := Build(opts); err == nil {
		t.Fatal("缺 Java 应报错")
	}
}

func TestBuildRequiresMainClass(t *testing.T) {
	opts := baseOptions()
	opts.Manifest.MainClass = ""
	if _, err := Build(opts); err == nil {
		t.Fatal("缺 mainClass 应报错")
	}
}

func TestBuildRequiresClasspath(t *testing.T) {
	opts := baseOptions()
	opts.Classpath = ""
	if _, err := Build(opts); err == nil {
		t.Fatal("空 classpath 应报错")
	}
}

func TestBuildSupportsLegacyArguments(t *testing.T) {
	opts := baseOptions()
	opts.Manifest.Arguments = nil
	opts.Manifest.LegacyArguments = "--username ${auth_player_name} --version ${version_name}"

	cmd, err := Build(opts)
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(cmd.Args, " ")
	if !strings.Contains(joined, "--username Steve") {
		t.Fatalf("旧格式参数未展开: %s", joined)
	}
}

func TestBuildOmitsMemoryWhenZero(t *testing.T) {
	opts := baseOptions()
	opts.MemoryMB = 0

	cmd, err := Build(opts)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.Join(cmd.Args, " "), "-Xmx") {
		t.Fatal("MemoryMB 为 0 时不应加 -Xmx")
	}
}

func TestExpandKeepsUnknownPlaceholder(t *testing.T) {
	got := expand("--foo ${not_a_real_var}", Vars{})
	if !strings.Contains(got, "${not_a_real_var}") {
		t.Fatalf("未知占位符应保留原样，得到 %q", got)
	}
}

func TestBuildAppendsWindowAndFullscreenAfterGameArgs(t *testing.T) {
	opts := baseOptions()
	opts.WindowWidth = 1280
	opts.WindowHeight = 720
	opts.Fullscreen = true
	cmd, err := Build(opts)
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(cmd.Args, " ")
	if !strings.Contains(joined, "--width 1280 --height 720 --fullscreen") {
		t.Fatalf("缺少窗口参数: %s", joined)
	}
}

func TestBuildOmitsWindowArgsWhenZero(t *testing.T) {
	cmd, err := Build(baseOptions())
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(cmd.Args, " ")
	for _, arg := range []string{"--width", "--height", "--fullscreen"} {
		if strings.Contains(joined, arg) {
			t.Fatalf("零值不应产生 %s: %s", arg, joined)
		}
	}
}

func TestBuildUsesMergedGlobalAndInstanceSettings(t *testing.T) {
	defaults := Defaults{
		ExtraJVM: []string{"-Dglobal=true"}, ExtraGame: []string{"--global"},
		WindowWidth: 854, WindowHeight: 480,
	}
	fullscreen := true
	merged := Merge(defaults, Overrides{
		ExtraGame: []string{"--instance"}, Fullscreen: &fullscreen,
	})
	opts := baseOptions()
	opts.MemoryMB = 4096
	opts.ExtraJVM = merged.ExtraJVM
	opts.ExtraGame = merged.ExtraGame
	opts.WindowWidth = merged.WindowWidth
	opts.WindowHeight = merged.WindowHeight
	opts.Fullscreen = merged.Fullscreen
	cmd, err := Build(opts)
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(cmd.Args, " ")
	for _, want := range []string{"-Xmx4096M", "-Dglobal=true", "--width 854 --height 480 --fullscreen", "--instance"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("合并结果缺少 %q: %s", want, joined)
		}
	}
	if strings.Contains(joined, "--global") {
		t.Fatalf("实例额外游戏参数应覆盖全局: %s", joined)
	}
}

func TestBuildAddsQuickPlayForModernVersion(t *testing.T) {
	opts := baseOptions()
	opts.Manifest.GameVersion = "1.20.4"
	opts.AutoJoinServer = "mc.example.com:25566"
	cmd, err := Build(opts)
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(cmd.Args, " ")
	if !strings.Contains(joined, "--quickPlayMultiplayer mc.example.com:25566") {
		t.Fatalf("现代版本应使用 quickPlayMultiplayer: %s", joined)
	}
	if strings.Contains(joined, "--server") || strings.Contains(joined, "--port") {
		t.Fatalf("现代版本不应再传 --server/--port: %s", joined)
	}
}

func TestBuildAddsLegacyServerArgsForOldVersion(t *testing.T) {
	opts := baseOptions()
	opts.Manifest.GameVersion = "1.19.4"
	opts.AutoJoinServer = "mc.example.com"
	cmd, err := Build(opts)
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(cmd.Args, " ")
	if !strings.Contains(joined, "--server mc.example.com --port 25565") {
		t.Fatalf("旧版本应使用 --server/--port: %s", joined)
	}
	if strings.Contains(joined, "--quickPlayMultiplayer") {
		t.Fatalf("旧版本不应传 quickPlayMultiplayer: %s", joined)
	}
}

func TestBuildAutoJoinFallsBackToManifestID(t *testing.T) {
	opts := baseOptions()
	opts.Manifest.GameVersion = ""
	opts.Manifest.ID = "1.20.4"
	opts.AutoJoinServer = "mc.example.com"
	cmd, err := Build(opts)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(cmd.Args, " "), "--quickPlayMultiplayer mc.example.com:25565") {
		t.Fatalf("缺少 GameVersion 时应回退清单 ID: %v", cmd.Args)
	}
}

func TestBuildKeepsExtraGameLastAfterAutoJoin(t *testing.T) {
	opts := baseOptions()
	opts.Manifest.GameVersion = "1.20.4"
	opts.AutoJoinServer = "mc.example.com:25566"
	opts.ExtraGame = []string{"--quickPlayMultiplayer", "override.example.com:25565"}
	cmd, err := Build(opts)
	if err != nil {
		t.Fatal(err)
	}
	n := len(cmd.Args)
	if n < 2 || cmd.Args[n-2] != "--quickPlayMultiplayer" || cmd.Args[n-1] != "override.example.com:25565" {
		t.Fatalf("ExtraGame 应保持最后追加: %v", cmd.Args)
	}
	joinIdx := -1
	for i, a := range cmd.Args {
		if a == "mc.example.com:25566" {
			joinIdx = i
		}
	}
	if joinIdx < 0 || joinIdx >= n-2 {
		t.Fatalf("自动进服参数应在 ExtraGame 之前: %v", cmd.Args)
	}
}

func TestBuildRejectsUnsupportedVersionForAutoJoin(t *testing.T) {
	opts := baseOptions()
	opts.Manifest.GameVersion = "1.5.2"
	opts.AutoJoinServer = "mc.example.com"
	if _, err := Build(opts); err == nil || !strings.Contains(err.Error(), "自动进入服务器") {
		t.Fatalf("不支持的版本应返回明确错误，得到 %v", err)
	}
}

func TestBuildOmitsAutoJoinWhenEmpty(t *testing.T) {
	cmd, err := Build(baseOptions())
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(cmd.Args, " ")
	if strings.Contains(joined, "--quickPlayMultiplayer") || strings.Contains(joined, "--server") {
		t.Fatalf("未配置自动进服不应生成参数: %s", joined)
	}
}
