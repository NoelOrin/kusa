package version

import (
	"fmt"
	"path/filepath"
	"strings"
)

// MavenToPath 把 Maven 坐标转成仓库相对路径。
//
// 坐标为 group:artifact:version[:classifier]，group 里的点换成路径分隔符：
//
//	"org.ow2.asm:asm:9.6" -> "org/ow2/asm/asm/9.6/asm-9.6.jar"
func MavenToPath(maven string) (string, error) {
	parts := strings.Split(maven, ":")
	if len(parts) < 3 || len(parts) > 4 {
		return "", fmt.Errorf("version: 非法 Maven 坐标 %q", maven)
	}
	group, artifact, ver := parts[0], parts[1], parts[2]
	if group == "" || artifact == "" || ver == "" {
		return "", fmt.Errorf("version: 非法 Maven 坐标 %q", maven)
	}

	file := artifact + "-" + ver
	if len(parts) == 4 {
		if parts[3] == "" {
			return "", fmt.Errorf("version: 非法 Maven 坐标 %q", maven)
		}
		file += "-" + parts[3]
	}
	file += ".jar"

	return filepath.Join(strings.ReplaceAll(group, ".", "/"), artifact, ver, file), nil
}

// LibraryPath 返回 Maven 坐标在游戏根目录下的库文件路径。
func LibraryPath(root, maven string) (string, error) {
	rel, err := MavenToPath(maven)
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "libraries", rel), nil
}
