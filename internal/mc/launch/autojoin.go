package launch

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/NoelOrin/kusa/internal/serveraddr"
)

// autoJoinStyle 是自动进入服务器使用的启动参数风格。
type autoJoinStyle int

const (
	autoJoinUnsupported autoJoinStyle = iota
	autoJoinLegacy
	autoJoinQuickPlay
)

// Minecraft 版本号：正式版可带 pre/rc 后缀，快照形如 23w14a。
var (
	releaseVersionPattern  = regexp.MustCompile(`^(\d+)\.(\d+)(?:\.(\d+))?(?:-(?:pre|rc)\d+)?$`)
	snapshotVersionPattern = regexp.MustCompile(`^(\d{2})w(\d{1,2})([a-z])$`)
)

// autoJoinArgs 生成启动后自动进入服务器的游戏参数。
//
// 1.20（23w14a）起 --quickPlayMultiplayer 取代了 --server/--port，二者在
// 23w14a 前后互斥，因此按游戏版本选择；1.6.1 之前没有命令行进服参数。
func autoJoinArgs(addr, gameVersion string) ([]string, error) {
	host, port, err := serveraddr.Parse(addr)
	if err != nil {
		return nil, fmt.Errorf("launch: 自动进入服务器地址 %q 非法: %w", addr, err)
	}
	switch autoJoinStyleFor(gameVersion) {
	case autoJoinQuickPlay:
		return []string{"--quickPlayMultiplayer", serveraddr.Format(host, port)}, nil
	case autoJoinLegacy:
		return []string{"--server", host, "--port", strconv.Itoa(int(port))}, nil
	default:
		return nil, fmt.Errorf("launch: 版本 %q 不支持自动进入服务器（需要 1.6.1 及以上且可识别的版本）", gameVersion)
	}
}

// autoJoinStyleFor 按 Minecraft 版本判断应使用的自动进服参数。
func autoJoinStyleFor(gameVersion string) autoJoinStyle {
	v := strings.ToLower(strings.TrimSpace(gameVersion))
	if v == "" {
		return autoJoinUnsupported
	}
	if m := snapshotVersionPattern.FindStringSubmatch(v); m != nil {
		year, _ := strconv.Atoi(m[1])
		week, _ := strconv.Atoi(m[2])
		letter := m[3][0]
		if snapshotAtLeast(year, week, letter, 23, 14, 'a') {
			return autoJoinQuickPlay
		}
		if snapshotAtLeast(year, week, letter, 13, 16, 'a') {
			return autoJoinLegacy
		}
		return autoJoinUnsupported
	}
	m := releaseVersionPattern.FindStringSubmatch(v)
	if m == nil {
		return autoJoinUnsupported
	}
	major, _ := strconv.Atoi(m[1])
	minor, _ := strconv.Atoi(m[2])
	patch := 0
	if m[3] != "" {
		patch, _ = strconv.Atoi(m[3])
	}
	if major > 1 || (major == 1 && minor >= 20) {
		return autoJoinQuickPlay
	}
	if major > 1 || (major == 1 && (minor > 6 || (minor == 6 && patch >= 1))) {
		return autoJoinLegacy
	}
	return autoJoinUnsupported
}

// snapshotAtLeast 比较快照版本是否不低于给定快照。
func snapshotAtLeast(year, week int, letter byte, wantYear, wantWeek int, wantLetter byte) bool {
	if year != wantYear {
		return year > wantYear
	}
	if week != wantWeek {
		return week > wantWeek
	}
	return letter >= wantLetter
}
