package app

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/NoelOrin/kusa/internal/platform"
)

// updateInstallSpec 根据平台把已下载校验的更新包转换为安装进程调用。
// macOS 的 .dmg 不能直接执行：通过 hdiutil 挂载、替换当前 .app 并在旧进程退出后重启；
// 非 bundle 运行环境退回用 open 打开安装包。其他平台直接启动安装包。
func updateInstallSpec(goos, executable string, pid int, installerPath string) (platform.ProcessSpec, error) {
	if strings.TrimSpace(installerPath) == "" {
		return platform.ProcessSpec{}, fmt.Errorf("app: 更新包路径不能为空")
	}
	if goos == "darwin" && strings.EqualFold(filepath.Ext(installerPath), ".dmg") {
		appBundle := enclosingAppBundle(executable)
		if appBundle == "" {
			return platform.ProcessSpec{Path: "/usr/bin/open", Args: []string{installerPath}}, nil
		}
		script := darwinUpdateScript
		return platform.ProcessSpec{
			Path: "/bin/sh",
			Args: []string{"-c", script, "kusa-update", installerPath, appBundle, strconv.Itoa(pid)},
		}, nil
	}
	return platform.ProcessSpec{Path: installerPath}, nil
}

// enclosingAppBundle 从可执行文件路径向上查找所属 .app 应用包。
func enclosingAppBundle(executable string) string {
	dir := filepath.Dir(strings.TrimSpace(executable))
	for dir != "" && dir != "/" && dir != "." {
		if strings.HasSuffix(strings.ToLower(dir), ".app") {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return ""
}

const darwinUpdateScript = `set -eu
dmg="$1"
app="$2"
pid="$3"
mount="$(mktemp -d "${TMPDIR:-/tmp}/kusa-update.XXXXXX")"
detach() { hdiutil detach "$mount" -quiet >/dev/null 2>&1 || true; }
trap detach EXIT
hdiutil attach -nobrowse -readonly -mountpoint "$mount" "$dmg" >/dev/null
src="$(find "$mount" -maxdepth 1 -name "*.app" -print -quit)"
if [ -z "$src" ]; then echo "安装包内未找到 .app" >&2; exit 1; fi
staged="${app}.update.$$"
rm -rf "$staged"
ditto "$src" "$staged"
hdiutil detach "$mount" -quiet >/dev/null 2>&1 || true
trap - EXIT
while kill -0 "$pid" 2>/dev/null; do sleep 0.5; done
rm -rf "$app"
mv "$staged" "$app"
open "$app"`
