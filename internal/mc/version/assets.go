package version

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
)

// AssetObject 是资源索引中的单个对象。
type AssetObject struct {
	Hash string `json:"hash"`
	Size int64  `json:"size"`
}

// AssetIndexData 是 assets/indexes/<id>.json 的有效内容。
type AssetIndexData struct {
	ID             string                 `json:"id"`
	Objects        map[string]AssetObject `json:"objects"`
	Virtual        bool                   `json:"virtual,omitempty"`
	MapToResources bool                   `json:"map_to_resources,omitempty"`
}

// Asset 是一条资源对象的落盘与下载地址映射。
//
// 虚拟映射（legacy）的 URL 为空，由安装层从对象路径建立链接，避免重复下载。
type Asset struct {
	Name, Hash, Path, URL string
	Size                  int64
}

// ParseAssetIndex 解析资源索引并校验 objects 与 hash 字段。
func ParseAssetIndex(data []byte) (AssetIndexData, error) {
	var index AssetIndexData
	if err := json.Unmarshal(data, &index); err != nil {
		return AssetIndexData{}, fmt.Errorf("version: 解析资源索引失败: %w: %w", ErrInvalidManifest, err)
	}
	if index.Objects == nil {
		return AssetIndexData{}, fmt.Errorf("version: 资源索引缺少 objects: %w", ErrInvalidManifest)
	}
	for name, obj := range index.Objects {
		if len(obj.Hash) < 2 {
			return AssetIndexData{}, fmt.Errorf("version: 资源 %q 缺少有效 hash: %w", name, ErrInvalidManifest)
		}
	}
	return index, nil
}

// ResolveAssets 把资源索引展开为有序的落盘路径与下载地址列表。
func ResolveAssets(index AssetIndexData, baseURL, root string) []Asset {
	base := strings.TrimRight(baseURL, "/")
	assets := make([]Asset, 0, len(index.Objects)*2)
	for _, name := range sortedKeys(index.Objects) {
		obj := index.Objects[name]
		path := AssetPath(root, obj.Hash)
		if index.MapToResources {
			path = filepath.Join(root, "resources", filepath.FromSlash(name))
		}
		assets = append(assets, Asset{
			Name: name,
			Hash: obj.Hash,
			Path: path,
			URL:  base + "/" + obj.Hash[:2] + "/" + obj.Hash,
			Size: obj.Size,
		})
		if index.ID == "legacy" || index.Virtual {
			assets = append(assets, Asset{
				Name: name,
				Hash: obj.Hash,
				Path: filepath.Join(root, "assets", "virtual", "legacy", filepath.FromSlash(name)),
				Size: obj.Size,
			})
		}
	}
	return assets
}

// AssetPath 返回资源对象按 hash 前两位分片的落盘路径。
func AssetPath(root, hash string) string {
	return filepath.Join(root, "assets", "objects", hash[:2], hash)
}
