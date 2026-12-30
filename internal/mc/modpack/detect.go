package modpack

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

// maxManifestSize 是单个清单条目的读取上限。
const maxManifestSize = 16 << 20

// normalizeEntry 把 zip 条目名规范为使用正斜杠且去掉 ./ 前缀的形式。
func normalizeEntry(name string) string {
	n := strings.ReplaceAll(name, "\\", "/")
	for strings.HasPrefix(n, "./") {
		n = n[2:]
	}
	return n
}

// cleanNames 规范化并保留非空条目名。
func cleanNames(names []string) []string {
	out := make([]string, 0, len(names))
	for _, name := range names {
		n := normalizeEntry(name)
		if n == "" {
			continue
		}
		out = append(out, n)
	}
	return out
}

// archiveBase 返回清单所在的单层包装目录前缀（以 / 结尾）；根目录清单返回空串。
func archiveBase(names []string) string {
	markers := map[string]bool{
		"mcbbs.packmeta":      true,
		"mmc-pack.json":       true,
		"modrinth.index.json": true,
		"manifest.json":       true,
		"modpack.json":        true,
	}
	for _, n := range names {
		if markers[n] {
			return ""
		}
	}
	top := ""
	for _, n := range names {
		if strings.Contains(n, "/") && n == top {
			continue
		}
		i := strings.IndexByte(n, '/')
		if i < 0 {
			return ""
		}
		part := n[:i]
		if top == "" {
			top = part
		} else if top != part {
			return ""
		}
	}
	if top == "" {
		return ""
	}
	switch top {
	case "versions", "mods", "config", "overrides", "libraries", "minecraft", ".minecraft", "patches":
		return ""
	}
	return top + "/"
}

// isVersionJSONPath 判断相对路径是否为 versions/<ver>/<ver>.json（忽略大小写）。
func isVersionJSONPath(rel string) (string, bool) {
	r := strings.TrimPrefix(rel, ".minecraft/")
	parts := strings.Split(r, "/")
	if len(parts) != 3 || !strings.EqualFold(parts[0], "versions") {
		return "", false
	}
	if !strings.EqualFold(parts[2], parts[1]+".json") {
		return "", false
	}
	return parts[1], true
}

// Sniff 仅根据 zip 条目名集合判断整合包格式；无法识别时返回空 Format。
//
// manifest.json 在无内容时先判为 CurseForge，Inspect 会读取内容区分 MCBBS。
func Sniff(names []string) Format {
	cleaned := cleanNames(names)
	if len(cleaned) == 0 {
		return ""
	}
	base := archiveBase(cleaned)
	rel := make([]string, 0, len(cleaned))
	set := make(map[string]bool, len(cleaned))
	for _, n := range cleaned {
		if base != "" {
			if !strings.HasPrefix(n, base) {
				continue
			}
			n = strings.TrimPrefix(n, base)
		}
		rel = append(rel, n)
		set[n] = true
	}
	switch {
	case set["mcbbs.packmeta"]:
		return FormatMCBBS
	case set["mmc-pack.json"]:
		return FormatMultiMC
	case set["modrinth.index.json"]:
		return FormatModrinth
	case set["manifest.json"]:
		return FormatCurseForge
	case set["modpack.json"]:
		return FormatHMCL
	}
	for _, n := range rel {
		if _, ok := isVersionJSONPath(n); ok {
			return FormatArchive
		}
	}
	return ""
}

// packArchive 是打开后的压缩包视图：entries 以去掉包装目录后的相对路径索引。
type packArchive struct {
	base    string
	entries map[string]*zip.File
	files   []*zip.File
}

// newPackArchive 构建压缩包视图并自动忽略包装目录之外的文件。
func newPackArchive(zr *zip.ReadCloser) *packArchive {
	names := make([]string, 0, len(zr.File))
	for _, f := range zr.File {
		n := normalizeEntry(f.Name)
		if n != "" {
			names = append(names, n)
		}
	}
	base := archiveBase(names)
	a := &packArchive{base: base, entries: make(map[string]*zip.File), files: zr.File}
	for _, f := range zr.File {
		n := normalizeEntry(f.Name)
		if n == "" {
			continue
		}
		if base != "" {
			if !strings.HasPrefix(n, base) {
				continue
			}
			n = strings.TrimPrefix(n, base)
		}
		a.entries[n] = f
	}
	return a
}

// overrideRule 描述一个覆盖目录前缀到实例相对路径前缀的映射。
type overrideRule struct {
	// Prefix 是压缩包内相对前缀，空串匹配全部条目。
	Prefix string
	// DestPrefix 是实例目录内目标前缀。
	DestPrefix string
}

// collectOverrides 按规则收集覆盖文件映射，返回的 Source 为压缩包原始条目名。
func (a *packArchive) collectOverrides(rules ...overrideRule) []Override {
	var out []Override
	for _, f := range a.files {
		if f.FileInfo().IsDir() {
			continue
		}
		orig := normalizeEntry(f.Name)
		rel := orig
		if a.base != "" {
			if !strings.HasPrefix(rel, a.base) {
				continue
			}
			rel = strings.TrimPrefix(rel, a.base)
		}
		for _, rule := range rules {
			if rule.Prefix != "" && !strings.HasPrefix(rel, rule.Prefix) {
				continue
			}
			dest := rule.DestPrefix + strings.TrimPrefix(rel, rule.Prefix)
			if dest == "" || dest == stateFileName {
				break
			}
			out = append(out, Override{Source: orig, Dest: dest})
			break
		}
	}
	return out
}

// Inspect 打开压缩包并解析出归一化清单；格式未知返回 ErrUnsupportedFormat。
func Inspect(archivePath string) (Manifest, error) {
	zr, err := zip.OpenReader(archivePath)
	if err != nil {
		return Manifest{}, fmt.Errorf("%w: 打开压缩包失败: %v", ErrInvalidPack, err)
	}
	defer zr.Close()
	if len(zr.File) == 0 {
		return Manifest{}, fmt.Errorf("%w: 压缩包为空", ErrInvalidPack)
	}
	a := newPackArchive(zr)

	var (
		m    Manifest
		err2 error
	)
	switch {
	case a.entries["mcbbs.packmeta"] != nil:
		m, err2 = parseMCBBS(a, true)
	case a.entries["mmc-pack.json"] != nil:
		m, err2 = parseMultiMC(a)
	case a.entries["modrinth.index.json"] != nil:
		m, err2 = parseModrinth(a)
	case a.entries["manifest.json"] != nil:
		data, err := readEntryBytes(a.entries["manifest.json"], maxManifestSize)
		if err != nil {
			return Manifest{}, fmt.Errorf("%w: 读取 manifest.json 失败: %v", ErrInvalidPack, err)
		}
		var probe struct {
			Addons json.RawMessage `json:"addons"`
		}
		isMCBBS := json.Unmarshal(data, &probe) == nil && len(probe.Addons) > 0 && string(probe.Addons) != "null"
		if isMCBBS {
			m, err2 = parseMCBBS(a, false)
		} else {
			m, err2 = parseCurseForge(a, data)
		}
	case a.entries["modpack.json"] != nil:
		m, err2 = parseHMCL(a)
	default:
		if hasVersionJSON(a) {
			m, err2 = parseArchive(a)
		} else {
			return Manifest{}, fmt.Errorf("%w", ErrUnsupportedFormat)
		}
	}
	if err2 != nil {
		return Manifest{}, err2
	}
	return m, nil
}

// hasVersionJSON 判断归档是否包含 versions/<ver>/<ver>.json。
func hasVersionJSON(a *packArchive) bool {
	for rel := range a.entries {
		if _, ok := isVersionJSONPath(rel); ok {
			return true
		}
	}
	return false
}

// readEntryBytes 读取 zip 条目内容并限制最大字节数。
func readEntryBytes(f *zip.File, limit int64) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, errors.New("条目超过大小上限")
	}
	return data, nil
}

// decodeEntry 解析 zip 中的 JSON 条目。
func decodeEntry(f *zip.File, v any) error {
	data, err := readEntryBytes(f, maxManifestSize)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, v); err != nil {
		return err
	}
	return nil
}
