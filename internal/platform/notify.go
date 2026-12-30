package platform

import (
	"context"
	"strings"
	"time"
)

// windowsToast 通过 PowerShell 调用 WinRT ToastNotificationManager 发送系统通知。
func windowsToast(ctx context.Context, title, body string) error {
	if err := guardOS("windows"); err != nil {
		return err
	}
	script := strings.Join([]string{
		"[Windows.UI.Notifications.ToastNotificationManager, Windows.UI.Notifications, ContentType = WindowsRuntime] | Out-Null",
		"[Windows.Data.Xml.Dom.XmlDocument, Windows.Data.Xml.Dom, ContentType = WindowsRuntime] | Out-Null",
		"$title = [System.Security.SecurityElement]::Escape(" + psQuote(title) + ")",
		"$body = [System.Security.SecurityElement]::Escape(" + psQuote(body) + ")",
		"$xml = New-Object Windows.Data.Xml.Dom.XmlDocument",
		"$xml.LoadXml('<toast><visual><binding template=\"ToastText02\"><text id=\"1\">' + $title + '</text><text id=\"2\">' + $body + '</text></binding></visual></toast>')",
		"[Windows.UI.Notifications.ToastNotificationManager]::CreateToastNotifier('kusa').Show((New-Object Windows.UI.Notifications.ToastNotification($xml)))",
	}, "\n")
	if _, err := runCommandOutput(ctx, 10*time.Second, "powershell", "-NoProfile", "-STA", "-Command", script); err != nil {
		return err
	}
	return nil
}

// darwinNotify 通过 AppleScript display notification 发送系统通知。
func darwinNotify(ctx context.Context, title, body string) error {
	if err := guardOS("darwin"); err != nil {
		return err
	}
	script := "display notification " + asQuote(body) + " with title " + asQuote(title)
	if _, err := runCommandOutput(ctx, 10*time.Second, "osascript", "-e", script); err != nil {
		return err
	}
	return nil
}
