package version

import (
	"strings"
	"time"
)

// Category 是下载页版本列表的展示分组。
type Category string

const (
	// CategoryRelease 是正式版。
	CategoryRelease Category = "release"
	// CategorySnapshot 是快照版。
	CategorySnapshot Category = "snapshot"
	// CategoryOld 是远古版（旧测试版与旧正式版）。
	CategoryOld Category = "old"
	// CategoryAprilFools 是愚人节版。
	CategoryAprilFools Category = "aprilfools"
)

// aprilFoolsIDs 是 Mojang 清单里没有标记为 special 的愚人节版本。
var aprilFoolsIDs = map[string]bool{
	"2point0_blue": true, "2point0_red": true, "2point0_purple": true,
	"2.0_blue": true, "2.0_red": true, "2.0_purple": true, "2.0": true,
	"20w14infinite": true, "20w14∞": true, "3d shareware v1.34": true,
	"1.rv-pre1": true, "15w14a": true, "22w13oneblockatatime": true,
	"23w13a_or_b": true, "24w14potato": true, "25w14craftmine": true, "26w14a": true,
}

// Classify 按 Mojang 清单条目推断展示分组，规则对齐 PCL CE McVersionClassifier。
func Classify(v Summary) Category {
	id := strings.ToLower(v.ID)
	switch v.Type {
	case "release":
		return CategoryRelease
	case "special":
		return CategoryAprilFools
	case "snapshot", "pending":
		// 正式版发布后，清单里同一版本会是快照类型；旧版本也没有 release 类型。
		if strings.HasPrefix(id, "1.") && id != "1.2" &&
			!strings.Contains(id, "combat") && !strings.Contains(id, "rc") &&
			!strings.Contains(id, "experimental") && !strings.Contains(id, "pre") {
			return CategoryRelease
		}
		if isAprilFools(id, v.ReleaseTime) {
			return CategoryAprilFools
		}
		return CategorySnapshot
	default:
		return CategoryOld
	}
}

// isAprilFools 按已知愚人节版本 id 与四一发布时间识别快照中的愚人节版。
func isAprilFools(id, releaseTime string) bool {
	if aprilFoolsIDs[id] {
		return true
	}
	t, err := time.Parse(time.RFC3339, releaseTime)
	if err != nil {
		return false
	}
	local := t.UTC().Add(2 * time.Hour)
	return local.Month() == time.April && local.Day() == 1
}
