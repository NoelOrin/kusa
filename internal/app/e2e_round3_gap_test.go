package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/NoelOrin/kusa/internal/nbt"
	"github.com/NoelOrin/kusa/internal/ui"
	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

// TestE2ERound3InstanceContentUI 走查实例设置页的新卡片：资源包 / 光影包 / 投影 / 截图 / 版本与维护。
func TestE2ERound3InstanceContentUI(t *testing.T) {
	x := newE2EAudit(t)
	tr := x.tr
	ctx := context.Background()
	if err := x.a.cmdCreateInstance(ctx, "r3inst", "1.20.4"); err != nil {
		t.Fatalf("cmdCreateInstance: %v", err)
	}
	layout, err := x.a.instances.Layout("r3inst")
	if err != nil {
		t.Fatal(err)
	}
	// 准备各目录内容：资源包 zip、光影目录、投影 zip、截图 png。
	for _, sub := range []string{"resourcepacks", "shaderpacks", "schematics", "screenshots"} {
		if err := os.MkdirAll(filepath.Join(layout.GameDir, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write := func(rel string, data []byte) {
		if err := os.WriteFile(filepath.Join(layout.GameDir, rel), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join("resourcepacks", "fresh.zip"), []byte("zip"))
	write(filepath.Join("schematics", "house.litematic"), []byte("schem"))
	shot := testSkinPNG(t)
	write(filepath.Join("screenshots", "r3-shot.png"), shot)
	if err := os.MkdirAll(filepath.Join(layout.GameDir, "shaderpacks", "bsl"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(filepath.Join("shaderpacks", "bsl", "shaders.txt"), []byte("x"))

	x.a.UI.Select(ui.PageInstanceSettings)
	x.a.UI.SelectedInstance = "r3inst"
	x.settle(3*time.Second, func() bool {
		return x.a.UI.LastError == "" && strings.Contains(x.textsJoined(), tr.T(i18n.InstanceResourcePacks))
	})
	x.logf("instance settings opened: lastErr=%q", x.a.UI.LastError)
	x.snap("r3-instance-settings-top")

	topText := x.textsJoined()
	for _, key := range []i18n.Key{i18n.InstanceResourcePacks, i18n.InstanceShaderPacks, i18n.InstanceSchematics, i18n.InstanceScreenshots, i18n.InstanceMaintenance} {
		if !strings.Contains(topText, tr.T(key)) {
			t.Errorf("实例设置页缺少卡片标题 %q", tr.T(key))
		}
	}
	// 滚动到底部并截图
	for i := 0; i < 10; i++ {
		x.scrollBy(600)
	}
	x.settle(300*time.Millisecond, nil)
	bottom := x.textsJoined()
	for _, want := range []string{"fresh.zip", "house.litematic", "bsl", "r3-shot.png"} {
		if !strings.Contains(bottom, want) {
			t.Errorf("实例设置页缺少条目 %q", want)
		}
	}
	if x.a.UI.LastError != "" {
		t.Errorf("实例设置页出现错误: %q", x.a.UI.LastError)
	}
	x.snap("r3-instance-settings-bottom")

	// 点击截图条目查看预览
	if err := x.clickText("r3-shot.png"); err != nil {
		t.Logf("click screenshot: %v", err)
	}
	x.settle(2*time.Second, func() bool { return x.a.UI.LastError == "" })
	x.logf("after click screenshot: lastErr=%q", x.a.UI.LastError)
	if x.a.UI.LastError != "" {
		t.Errorf("截图预览报错: %q", x.a.UI.LastError)
	}
	for i := 0; i < 2; i++ {
		x.scrollBy(300)
	}
	x.settle(300*time.Millisecond, nil)
	x.snap("r3-instance-settings-shot-preview")
}

// TestE2ERound3OfflineSkinUI 走查账号页：离线账号查看皮肤不再报错、上传本地皮肤后显示 3D 预览。
func TestE2ERound3OfflineSkinUI(t *testing.T) {
	x := newE2EAudit(t)
	tr := x.tr
	if err := x.clickText(tr.T(i18n.HomeAccountManage)); err != nil {
		t.Logf("click account manage: %v", err)
	}
	x.settle(500*time.Millisecond, func() bool { return x.a.UI.Page == ui.PageAccounts })

	if err := x.typeInto(tr.T(i18n.AccountUsernamePlaceholder), "r3skin"); err != nil {
		t.Logf("type username: %v", err)
	}
	if err := x.clickText(tr.T(i18n.AccountLogin)); err != nil {
		t.Logf("click login: %v", err)
	}
	x.settle(3*time.Second, func() bool { return len(x.a.UI.Accounts) > 0 })
	if len(x.a.UI.Accounts) == 0 {
		t.Fatalf("离线登录失败: lastErr=%q", x.a.UI.LastError)
	}
	// 离线账号现在应显示「查看皮肤」，点击不报错
	if err := x.clickAny(tr.T(i18n.AccountSkinView)); err != nil {
		t.Logf("click 查看皮肤: %v", err)
	}
	x.settle(1*time.Second, func() bool { return x.a.UI.AccountSkin.PlayerName != "" || x.a.UI.LastError != "" })
	x.logf("offline view skin: lastErr=%q skin=%+v", x.a.UI.LastError, x.a.UI.AccountSkin)
	if x.a.UI.LastError != "" {
		t.Errorf("离线账号查看皮肤不应报错: %q", x.a.UI.LastError)
	}
	page := x.textsJoined()
	if !strings.Contains(page, tr.T(i18n.AccountSkinNone)) {
		t.Errorf("未设置皮肤时应提示 %q", tr.T(i18n.AccountSkinNone))
	}
	x.snap("r3-offline-skin-none")

	// 上传本地皮肤
	pngPath := filepath.Join(t.TempDir(), "offline-skin.png")
	if err := os.WriteFile(pngPath, testSkinPNG(t), 0o644); err != nil {
		t.Fatal(err)
	}
	x.os.nextFile = pngPath
	if err := x.clickText(tr.T(i18n.AccountSkinUpload)); err != nil {
		t.Logf("click upload: %v", err)
	}
	x.settle(2*time.Second, func() bool {
		return x.a.UI.AccountSkin.TextureURL != "" || x.a.UI.LastError != ""
	})
	x.logf("after offline upload: lastErr=%q skin=%+v", x.a.UI.LastError, x.a.UI.AccountSkin)
	if x.a.UI.LastError != "" {
		t.Errorf("离线皮肤上传报错: %q", x.a.UI.LastError)
	}
	if x.a.UI.AccountSkin.TextureURL == "" {
		t.Errorf("上传后皮肤视图未带本地纹理路径: %+v", x.a.UI.AccountSkin)
	}
	x.settle(500*time.Millisecond, nil)
	page = x.textsJoined()
	if !strings.Contains(page, tr.T(i18n.AccountSkinPreview)) {
		t.Errorf("皮肤卡应显示 3D 预览")
	}
	x.snap("r3-offline-skin-uploaded")
}

// TestE2ERound3YggdrasilPresetUI 走查 Yggdrasil 表单预设：选择预设后自动填充验证服务器地址。
func TestE2ERound3YggdrasilPresetUI(t *testing.T) {
	x := newE2EAudit(t)
	tr := x.tr
	x.a.UI.Select(ui.PageAccounts)
	x.a.UI.AccountDraft.Method = "yggdrasil"
	x.settle(500*time.Millisecond, func() bool { return strings.Contains(x.textsJoined(), tr.T(i18n.AccountServerPreset)) })
	page := x.textsJoined()
	if !strings.Contains(page, tr.T(i18n.AccountServerPreset)) {
		t.Errorf("Yggdrasil 表单缺少 %q", tr.T(i18n.AccountServerPreset))
	}
	x.a.UI.AccountDraft.ServerPreset = "littleskin"
	x.tt.Frame()
	x.tt.Frame()
	x.a.UI.AccountDraft.ServerPreset = "littleskin"
	x.settle(200*time.Millisecond, nil)
	if got := x.a.UI.AccountDraft.Server; got != "https://littleskin.cn/api/yggdrasil" {
		t.Errorf("预设应填入 LittleSkin 地址, got %q", got)
	}
	x.logf("yggdrasil preset server=%q lastErr=%q", x.a.UI.AccountDraft.Server, x.a.UI.LastError)
	x.snap("r3-yggdrasil-preset")
}

// TestE2ERound3FontAndSavesUI 走查设置页「界面字体」卡片与存档页新版操作（搜索/数据包/重命名/复制）。
func TestE2ERound3FontAndSavesUI(t *testing.T) {
	x := newE2EAudit(t)
	tr := x.tr
	ctx := context.Background()

	// A) 设置 → 个性化 → 界面字体卡片
	x.a.UI.Select(ui.PageSetupUI)
	x.settle(1*time.Second, func() bool { return strings.Contains(x.textsJoined(), tr.T(i18n.SettingsFont)) })
	page := x.textsJoined()
	if !strings.Contains(page, tr.T(i18n.SettingsFont)) || !strings.Contains(page, tr.T(i18n.SettingsFontFamily)) {
		t.Errorf("个性化页缺少界面字体卡片：hasFont=%v hasFamily=%v", strings.Contains(page, tr.T(i18n.SettingsFont)), strings.Contains(page, tr.T(i18n.SettingsFontFamily)))
	}
	x.logf("settings font card: lastErr=%q", x.a.UI.LastError)
	x.snap("r3-settings-font")

	// B) 存档页：准备实例与一个存档（含数据包）
	if err := x.a.cmdCreateInstance(ctx, "r3save", "1.20.4"); err != nil {
		t.Fatalf("cmdCreateInstance: %v", err)
	}
	layout, err := x.a.instances.Layout("r3save")
	if err != nil {
		t.Fatal(err)
	}
	saveDir := filepath.Join(layout.SavesDir, "MyWorld")
	if err := os.MkdirAll(filepath.Join(saveDir, "datapacks"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := nbt.WriteGzip(filepath.Join(saveDir, "level.dat"), map[string]any{
		"Data": map[string]any{"LevelName": "我的世界", "DataVersion": int32(3700)},
	}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(saveDir, "datapacks", "vanilla.zip"), []byte("zip"), 0o644); err != nil {
		t.Fatal(err)
	}
	x.a.UI.SelectedInstance = "r3save"
	x.a.UI.Select(ui.PageSaves)
	x.settle(3*time.Second, func() bool { return strings.Contains(x.textsJoined(), "MyWorld") || x.a.UI.LastError != "" })
	x.logf("saves page: lastErr=%q", x.a.UI.LastError)
	page = x.textsJoined()
	for _, want := range []string{tr.T(i18n.SaveDatapacks), tr.T(i18n.SaveRenameAction), tr.T(i18n.SaveCopyAction)} {
		if !strings.Contains(page, want) {
			t.Errorf("存档页缺少 %q", want)
		}
	}
	hasSearch := false
	for _, a := range x.tt.AccessAll() {
		if a.Placeholder == tr.T(i18n.SavesSearchPlaceholder) {
			hasSearch = true
			break
		}
	}
	if !hasSearch {
		t.Errorf("存档页缺少搜索框（占位 %q）", tr.T(i18n.SavesSearchPlaceholder))
	}
	x.snap("r3-saves-page")

	// 展开数据包区
	if err := x.clickText(tr.T(i18n.SaveDatapacks)); err != nil {
		t.Logf("click 数据包: %v", err)
	}
	x.settle(2*time.Second, func() bool { return strings.Contains(x.textsJoined(), "vanilla.zip") || x.a.UI.LastError != "" })
	if !strings.Contains(x.textsJoined(), "vanilla.zip") {
		t.Errorf("数据包展开区未列出 vanilla.zip")
	}
	x.logf("after 数据包 expand: lastErr=%q", x.a.UI.LastError)
	x.snap("r3-saves-datapacks")

	// 点击重命名 → 内联编辑器
	if err := x.clickText(tr.T(i18n.SaveRenameAction)); err != nil {
		t.Logf("click 重命名: %v", err)
	}
	x.settle(500*time.Millisecond, nil)
	x.snap("r3-saves-rename-editor")
	x.logf("rename editor page texts has cancel=%v", strings.Contains(x.textsJoined(), tr.T(i18n.ActionCancel)))
	if x.a.UI.LastError != "" {
		t.Errorf("存档页出现错误: %q", x.a.UI.LastError)
	}
}
