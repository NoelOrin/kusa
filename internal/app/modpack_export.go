package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/NoelOrin/kusa/internal/mc/modpack"
	"github.com/NoelOrin/kusa/internal/mc/version"
)

// writeModrinthModpack 解析实例目录与加载器依赖，交给 modpack 打包。
func (a *App) writeModrinthModpack(ctx context.Context, name, dest string, onProgress func(done, total int, rel string)) error {
	layout, err := a.instances.Layout(name)
	if err != nil {
		return err
	}
	deps, err := a.localModpackDependencies(name)
	if err != nil {
		return err
	}
	return modpack.Export(ctx, layout.GameDir, name, dest, deps, onProgress)
}

// localModpackDependencies 只读本地版本 JSON 提取游戏与加载器依赖，不在导出时联网。
func (a *App) localModpackDependencies(instanceName string) (map[string]string, error) {
	deps := map[string]string{}
	cur := instanceName
	seen := map[string]bool{}
	for i := 0; i < 16 && cur != "" && !seen[cur]; i++ {
		seen[cur] = true
		p := filepath.Join(a.Root, "versions", cur, cur+".json")
		data, err := os.ReadFile(p)
		if err != nil {
			if os.IsNotExist(err) {
				break
			}
			return nil, err
		}
		var m version.Manifest
		if err := json.Unmarshal(data, &m); err != nil {
			return nil, err
		}
		if gv := m.GameVersion; gv != "" {
			deps["minecraft"] = gv
		} else if m.InheritsFrom == "" && deps["minecraft"] == "" {
			deps["minecraft"] = cur
		}
		for _, lib := range m.Libraries {
			parts := strings.Split(lib.Name, ":")
			if len(parts) < 3 {
				continue
			}
			ver := parts[2]
			switch parts[0] + ":" + parts[1] {
			case "net.fabricmc:fabric-loader":
				deps["fabric-loader"] = ver
			case "net.minecraftforge:forge":
				deps["forge"] = ver
			case "net.neoforged:neoforge":
				deps["neoforge"] = ver
			case "org.quiltmc:quilt-loader":
				return nil, fmt.Errorf("app: 当前整合包导出暂不支持 Quilt 加载器")
			}
		}
		cur = m.InheritsFrom
	}
	if deps["minecraft"] == "" {
		deps["minecraft"] = instanceName
	}
	if v := deps["forge"]; v != "" {
		deps["forge"] = strings.TrimPrefix(v, deps["minecraft"]+"-")
	}
	return deps, nil
}
