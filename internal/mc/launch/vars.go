// Package launch 把合并后的版本清单拼成可执行的 Java 命令。
//
// 拼装分三步：规则过滤、变量替换、classpath 生成。先过滤再展开——
// 未生效的参数不该被提前求值，否则日志里会出现误导性的占位符替换结果。
package launch

import "strings"

// Vars 是清单里 ${xxx} 占位符的取值表。
//
// 字段按 Mojang 的参数表命名，缺一个游戏就会因为空参数启动失败。
type Vars struct {
	AuthPlayerName   string
	AuthUUID         string
	AuthAccessToken  string
	AuthXUID         string
	AuthUserType     string
	VersionName      string
	VersionType      string
	GameDirectory    string
	AssetsRoot       string
	AssetsIndexName  string
	GameAssets       string
	Classpath        string
	ClasspathSep     string
	NativesDirectory string
	LibraryDirectory string
	LauncherName     string
	LauncherVersion  string
	ResolutionWidth  string
	ResolutionHeight string
	UserProperties   string
	ClientID         string
	AuthSession      string
}

// replacements 返回占位符到取值的映射。顺序固定，便于测试与排查。
func (v Vars) replacements() []struct{ key, value string } {
	return []struct{ key, value string }{
		{"auth_player_name", v.AuthPlayerName},
		{"auth_uuid", v.AuthUUID},
		{"auth_access_token", v.AuthAccessToken},
		{"auth_xuid", v.AuthXUID},
		{"user_type", v.AuthUserType},
		{"version_name", v.VersionName},
		{"version_type", v.VersionType},
		{"game_directory", v.GameDirectory},
		{"assets_root", v.AssetsRoot},
		{"assets_index_name", v.AssetsIndexName},
		{"game_assets", v.GameAssets},
		{"classpath", v.Classpath},
		{"classpath_separator", v.ClasspathSep},
		{"natives_directory", v.NativesDirectory},
		{"library_directory", v.LibraryDirectory},
		{"launcher_name", v.LauncherName},
		{"launcher_version", v.LauncherVersion},
		{"resolution_width", v.ResolutionWidth},
		{"resolution_height", v.ResolutionHeight},
		{"user_properties", v.UserProperties},
		{"clientid", v.ClientID},
		{"auth_session", v.AuthSession},
	}
}

// expand 把 ${name} 换成对应值；未知占位符保留原样。
//
// 保留原样而不是替换成空串：参数名拼错时应立刻可见，而不是静默丢参数。
func expand(s string, v Vars) string {
	if !strings.Contains(s, "${") {
		return s
	}

	from := make([]string, 0, len(v.replacements())*2)
	for _, r := range v.replacements() {
		from = append(from, "${"+r.key+"}", r.value)
	}
	return strings.NewReplacer(from...).Replace(s)
}
