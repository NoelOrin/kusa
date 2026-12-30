package app

import (
	"os"
	"strings"

	"github.com/NoelOrin/kusa/internal/config"
	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

// systemLocale 读取环境变量中的系统区域设置。
func systemLocale() string {
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			return v
		}
	}
	return ""
}

// effectiveLanguage 返回界面实际使用的语言（支持跟随系统）。
func effectiveLanguage(cfg config.Launcher) string {
	if !cfg.UI.LanguageAuto {
		return cfg.Language
	}
	loc := strings.ToLower(systemLocale())
	if strings.HasPrefix(loc, "zh") {
		return i18n.LangChinese
	}
	if loc == "" || strings.HasPrefix(loc, "c") || strings.HasPrefix(loc, "posix") {
		return cfg.Language
	}
	return i18n.LangEnglish
}

// effectiveRegion 返回用于日期/数字格式的区域设置。
func effectiveRegion(cfg config.Launcher, language string) string {
	switch v := strings.TrimSpace(cfg.UI.RegionFormat); v {
	case "":
		loc := strings.ToLower(systemLocale())
		if strings.HasPrefix(loc, "zh") {
			return i18n.LangChinese
		}
		if loc == "" || strings.HasPrefix(loc, "c") || strings.HasPrefix(loc, "posix") {
			return language
		}
		return i18n.LangEnglish
	case "language":
		return language
	default:
		return v
	}
}
