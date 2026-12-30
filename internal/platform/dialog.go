package platform

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const dialogTimeout = 10 * time.Minute

// powershellDialog 执行 WinForms 原生文件对话框，返回所选路径。
func powershellDialog(ctx context.Context, kind string, spec FileDialogSpec) (string, error) {
	if err := guardOS("windows"); err != nil {
		return "", err
	}
	var builder strings.Builder
	builder.WriteString("Add-Type -AssemblyName System.Windows.Forms\n")
	switch kind {
	case "file":
		builder.WriteString("$dlg = New-Object System.Windows.Forms.OpenFileDialog\n")
	case "dir":
		builder.WriteString("$dlg = New-Object System.Windows.Forms.FolderBrowserDialog\n")
	case "save":
		builder.WriteString("$dlg = New-Object System.Windows.Forms.SaveFileDialog\n")
	default:
		return "", fmt.Errorf("platform: 未知对话框类型 %q", kind)
	}
	if spec.Title != "" {
		if kind == "dir" {
			builder.WriteString("$dlg.Description = " + psQuote(spec.Title) + "\n")
		} else {
			builder.WriteString("$dlg.Title = " + psQuote(spec.Title) + "\n")
		}
	}
	if spec.DefaultPath != "" {
		dir := spec.DefaultPath
		if kind != "dir" {
			if info, err := os.Stat(dir); err == nil && !info.IsDir() {
				dir = filepath.Dir(dir)
			}
		}
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			if kind == "dir" {
				builder.WriteString("$dlg.SelectedPath = " + psQuote(dir) + "\n")
			} else {
				builder.WriteString("$dlg.InitialDirectory = " + psQuote(dir) + "\n")
			}
		}
		if kind == "save" {
			builder.WriteString("$dlg.FileName = " + psQuote(filepath.Base(spec.DefaultPath)) + "\n")
		}
	}
	if kind != "dir" {
		builder.WriteString("$dlg.Filter = " + psQuote(windowsDialogFilter(spec.Filter)) + "\n")
	}
	builder.WriteString("if ($dlg.ShowDialog() -ne [System.Windows.Forms.DialogResult]::OK) { exit 2 }\n")
	if kind == "dir" {
		builder.WriteString("[Console]::Out.Write($dlg.SelectedPath)\n")
	} else {
		builder.WriteString("[Console]::Out.Write($dlg.FileName)\n")
	}
	out, err := runCommandOutput(ctx, dialogTimeout, "powershell", "-NoProfile", "-STA", "-Command", builder.String())
	if err != nil {
		if strings.Contains(err.Error(), "exit status 2") {
			return "", ErrDialogCanceled
		}
		return "", err
	}
	path := strings.TrimSpace(out)
	if path == "" {
		return "", ErrDialogCanceled
	}
	return path, nil
}

// osascriptDialog 执行 AppleScript 原生文件对话框，返回 POSIX 路径。
func osascriptDialog(ctx context.Context, kind string, spec FileDialogSpec) (string, error) {
	if err := guardOS("darwin"); err != nil {
		return "", err
	}
	var builder strings.Builder
	var chooser string
	switch kind {
	case "file":
		chooser = "choose file"
	case "dir":
		chooser = "choose folder"
	case "save":
		chooser = "choose file name"
	default:
		return "", fmt.Errorf("platform: 未知对话框类型 %q", kind)
	}
	builder.WriteString("set chosen to " + chooser)
	if spec.Title != "" {
		builder.WriteString(" with prompt " + asQuote(spec.Title))
	}
	if kind == "file" {
		if exts := parseFileDialogFilter(spec.Filter); len(exts) > 0 {
			quoted := make([]string, 0, len(exts))
			for _, ext := range exts {
				quoted = append(quoted, asQuote(ext))
			}
			builder.WriteString(" of type {" + strings.Join(quoted, ", ") + "}")
		}
	}
	if spec.DefaultPath != "" {
		if kind == "save" {
			builder.WriteString(" default name " + asQuote(filepath.Base(spec.DefaultPath)))
		} else {
			dir := spec.DefaultPath
			if info, err := os.Stat(dir); err == nil && !info.IsDir() {
				dir = filepath.Dir(dir)
			}
			if info, err := os.Stat(dir); err == nil && info.IsDir() {
				builder.WriteString(" default location (POSIX file " + asQuote(dir) + " as alias)")
			}
		}
	}
	builder.WriteString("\nPOSIX path of chosen\n")
	out, err := runCommandOutput(ctx, dialogTimeout, "osascript", "-e", builder.String())
	if err != nil {
		if errors.Is(err, context.Canceled) || strings.Contains(err.Error(), "User canceled") {
			return "", ErrDialogCanceled
		}
		return "", err
	}
	path := strings.TrimSpace(out)
	if path == "" {
		return "", ErrDialogCanceled
	}
	return path, nil
}
