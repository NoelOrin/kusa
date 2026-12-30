package platform

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// windowsDesktopPath 通过 PowerShell 查询当前用户的桌面目录。
func windowsDesktopPath(ctx context.Context) (string, error) {
	if err := guardOS("windows"); err != nil {
		return "", err
	}
	out, err := runCommandOutput(ctx, 5*time.Second, "powershell", "-NoProfile",
		"-Command", "[Environment]::GetFolderPath('DesktopDirectory')")
	if err != nil {
		return "", err
	}
	path := strings.TrimSpace(out)
	if path == "" {
		return "", fmt.Errorf("platform: 无法确定 Windows 桌面目录")
	}
	return path, nil
}

// windowsDesktopShortcut 用 WScript.Shell COM 创建 .lnk 快捷方式。
func windowsDesktopShortcut(ctx context.Context, spec ShortcutSpec) error {
	if err := guardOS("windows"); err != nil {
		return err
	}
	if spec.Name == "" || spec.Target == "" {
		return fmt.Errorf("platform: 快捷方式缺少名称或目标")
	}
	desktop, err := windowsDesktopPath(ctx)
	if err != nil {
		return err
	}
	linkPath := filepath.Join(desktop, spec.Name+".lnk")
	workDir := filepath.Dir(spec.Target)
	lines := []string{
		"$shell = New-Object -ComObject WScript.Shell",
		"$link = $shell.CreateShortcut(" + psQuote(linkPath) + ")",
		"$link.TargetPath = " + psQuote(spec.Target),
		"$link.WorkingDirectory = " + psQuote(workDir),
	}
	if len(spec.Args) > 0 {
		lines = append(lines, "$link.Arguments = "+psQuote(strings.Join(spec.Args, " ")))
	}
	if spec.Description != "" {
		lines = append(lines, "$link.Description = "+psQuote(spec.Description))
	}
	if spec.Icon != "" {
		lines = append(lines, "$link.IconLocation = "+psQuote(spec.Icon))
	}
	lines = append(lines, "$link.Save()")
	_, err = runCommandOutput(ctx, 10*time.Second, "powershell", "-NoProfile", "-STA",
		"-Command", strings.Join(lines, "\n"))
	return err
}

// darwinDesktopShortcut 为 .app 应用包在桌面创建 Finder 别名（符号链接）。
func darwinDesktopShortcut(ctx context.Context, spec ShortcutSpec) error {
	if err := guardOS("darwin"); err != nil {
		return err
	}
	if spec.Name == "" || spec.Target == "" {
		return fmt.Errorf("platform: 快捷方式缺少名称或目标")
	}
	bundle := findAppBundle(spec.Target)
	if bundle == "" {
		return ErrUnsupported
	}
	if info, err := os.Stat(bundle); err != nil || !info.IsDir() {
		return fmt.Errorf("platform: 找不到 macOS 应用包 %q", bundle)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("platform: 获取用户目录: %w", err)
	}
	linkPath := filepath.Join(home, "Desktop", spec.Name+".app")
	if info, err := os.Lstat(linkPath); err == nil {
		if info.Mode()&os.ModeSymlink == 0 {
			return fmt.Errorf("platform: 桌面已存在同名项目 %q", linkPath)
		}
		if err := os.Remove(linkPath); err != nil {
			return fmt.Errorf("platform: 删除旧快捷方式: %w", err)
		}
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("platform: 检查桌面快捷方式: %w", err)
	}
	if err := os.Symlink(bundle, linkPath); err != nil {
		return fmt.Errorf("platform: 创建桌面快捷方式: %w", err)
	}
	return nil
}

// darwinMoveToTrash 调用 Finder 将文件移入废纸篓。
func darwinMoveToTrash(ctx context.Context, path string) error {
	if err := guardOS("darwin"); err != nil {
		return err
	}
	if path == "" {
		return fmt.Errorf("platform: 回收站路径为空")
	}
	if _, err := os.Stat(path); err != nil {
		return fmt.Errorf("platform: 检查待移入废纸篓的路径 %q: %w", path, err)
	}
	script := "tell application \"Finder\" to delete (POSIX file " + asQuote(path) + " as alias)"
	_, err := runCommandOutput(ctx, 15*time.Second, "osascript", "-e", script)
	return err
}

// darwinContainerPaths 返回 macOS 官方 Minecraft 目录与存在的沙盒容器目录。
func darwinContainerPaths(_ context.Context) ([]string, error) {
	if err := guardOS("darwin"); err != nil {
		return nil, err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("platform: 获取用户目录: %w", err)
	}
	support := filepath.Join(home, "Library", "Application Support", "minecraft")
	paths := []string{support}
	containers := filepath.Join(home, "Library", "Containers")
	if entries, err := os.ReadDir(containers); err == nil {
		for _, entry := range entries {
			if entry.IsDir() && strings.Contains(strings.ToLower(entry.Name()), "minecraft") {
				paths = append(paths, filepath.Join(containers, entry.Name()))
			}
		}
	}
	sort.Strings(paths)
	return paths, nil
}

// parseCodesignInfo 解析 codesign -d -vv 输出中的 TeamIdentifier 与 Authority。
func parseCodesignInfo(text string) SignatureInfo {
	var info SignatureInfo
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if team, ok := strings.CutPrefix(line, "TeamIdentifier="); ok {
			info.TeamID = strings.TrimSpace(team)
		} else if authority, ok := strings.CutPrefix(line, "Authority="); ok && info.Authority == "" {
			info.Authority = strings.TrimSpace(authority)
		}
	}
	return info
}

// darwinSignatureInfo 读取 macOS 代码签名信息并验证签名有效性。
func darwinSignatureInfo(ctx context.Context, path string) (SignatureInfo, error) {
	if err := guardOS("darwin"); err != nil {
		return SignatureInfo{}, err
	}
	if path == "" {
		return SignatureInfo{}, fmt.Errorf("platform: 签名检查路径为空")
	}
	cmdCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cmdCtx, "codesign", "-d", "-vv", path)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return SignatureInfo{}, fmt.Errorf("platform: 读取代码签名 %q: %w: %s", path, err, strings.TrimSpace(string(out)))
	}
	info := parseCodesignInfo(string(out))
	verify := exec.CommandContext(cmdCtx, "codesign", "--verify", path)
	var stderr bytes.Buffer
	verify.Stderr = &stderr
	info.Valid = verify.Run() == nil
	return info, nil
}

// windowsRegistryJavaInstalls 从注册表读取 Java 安装。
func windowsRegistryJavaInstalls(_ context.Context) ([]string, error) {
	if err := guardOS("windows"); err != nil {
		return nil, err
	}
	type javaRoot struct {
		subkey string
		value  string
	}
	roots := []javaRoot{
		{"SOFTWARE\\JavaSoft\\Java Development Kit", "JavaHome"},
		{"SOFTWARE\\JavaSoft\\Java Runtime Environment", "JavaHome"},
		{"SOFTWARE\\WOW6432Node\\JavaSoft\\Java Development Kit", "JavaHome"},
		{"SOFTWARE\\WOW6432Node\\JavaSoft\\Java Runtime Environment", "JavaHome"},
		{"SOFTWARE\\Azul Systems\\Zulu", "InstallationPath"},
		{"SOFTWARE\\BellSoft\\Liberica", "InstallationPath"},
	}
	seen := make(map[string]bool)
	var paths []string
	for _, root := range roots {
		subkeys, err := winRegSubkeys("HKLM", root.subkey)
		if err != nil {
			continue
		}
		for _, sub := range subkeys {
			home, err := winRegQueryString("HKLM", root.subkey+"\\"+sub, root.value)
			if err != nil || home == "" || strings.ContainsAny(home, "<>\"|?*") {
				continue
			}
			exe := filepath.Join(home, "bin", "java.exe")
			if info, err := os.Stat(exe); err == nil && !info.IsDir() && !seen[exe] {
				seen[exe] = true
				paths = append(paths, exe)
			}
		}
	}
	sort.Strings(paths)
	return paths, nil
}
