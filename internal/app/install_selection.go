package app

import (
	"context"
	"fmt"
	"os"
	"slices"
	"sort"
	"strings"

	"github.com/NoelOrin/kusa/internal/log"
	"github.com/NoelOrin/kusa/internal/mc/comp"
	"github.com/NoelOrin/kusa/internal/mc/install"
	"github.com/NoelOrin/kusa/internal/mc/instance"
	"github.com/NoelOrin/kusa/internal/mc/loader"
	"github.com/NoelOrin/kusa/internal/net"
	"github.com/NoelOrin/kusa/internal/ui"
)

// installAddonSpec 描述一个安装附加组件在资源站的来源与兼容规则。
type installAddonSpec struct {
	kind      string
	source    comp.Source
	projectID string
}

// installAddonSpecs 定义可选附加组件的来源项目。
var installAddonSpecs = map[string]installAddonSpec{
	"fabric-api":        {kind: "fabric-api", source: comp.Modrinth, projectID: "fabric-api"},
	"legacy-fabric-api": {kind: "legacy-fabric-api", source: comp.Modrinth, projectID: "legacy-fabric-api"},
	"optifabric":        {kind: "optifabric", source: comp.CurseForge, projectID: "322385"},
}

// applicableAddonKinds 返回当前加载器选择适用的附加组件。
func applicableAddonKinds(sel install.Selection) []string {
	var out []string
	switch sel.MainLoader {
	case loader.Fabric:
		out = append(out, "fabric-api")
		if sel.OptiFine != "" {
			out = append(out, "optifabric")
		}
	case loader.LegacyFabric:
		out = append(out, "legacy-fabric-api")
	}
	return out
}

// setAddonSelection 把附加组件是否已选写回兼容评估用的 Selection。
func setAddonSelection(sel *install.Selection, kind, value string) {
	switch kind {
	case "fabric-api":
		sel.FabricAPI = value
	case "legacy-fabric-api":
		sel.LegacyFabricAPI = value
	case "optifabric":
		sel.OptiFabric = value
	}
}

// baseInstallSelection 把界面请求转成兼容评估用的 Selection（不访问网络）。
func baseInstallSelection(req ui.InstallRequest) install.Selection {
	sel := install.Selection{
		MainLoader:                  loader.Kind(strings.TrimSpace(req.LoaderID)),
		LoaderVersion:               strings.TrimSpace(req.LoaderVersion),
		GameVersion:                 strings.TrimSpace(req.VersionID),
		OptiFine:                    strings.TrimSpace(req.OptiFineVersion),
		LiteLoader:                  strings.TrimSpace(req.LiteLoaderVersion),
		OptiFineForgeRequirement:    strings.TrimSpace(req.OptiFineRequiredForge),
		OptiFineNeoForgeRequirement: strings.TrimSpace(req.OptiFineRequiredNeoForge),
	}
	if sel.MainLoader == "" {
		sel.MainLoader = loader.Vanilla
	}
	applicable := applicableAddonKinds(sel)
	for _, choice := range req.Addons {
		if choice.Disabled || !slices.Contains(applicable, choice.Kind) {
			continue
		}
		value := strings.TrimSpace(choice.FileID)
		if value == "" {
			value = "auto"
		}
		setAddonSelection(&sel, choice.Kind, value)
	}
	return sel
}

// cmdCheckInstall 用纯规则评估安装配置，供界面实时显示冲突与警告。
func (a *App) cmdCheckInstall(req ui.InstallRequest) ui.InstallCheckView {
	sel := baseInstallSelection(req)
	compat := install.Evaluate(sel)
	view := ui.InstallCheckView{Warnings: make([]string, 0, len(compat.Warnings))}
	if err := validateAddonChoices(req, sel); err != nil {
		view.Conflict = err.Error()
	}
	if compat.Conflict != nil {
		view.Conflict = compat.Conflict.Error()
	}
	for _, warning := range compat.Warnings {
		view.Warnings = append(view.Warnings, warning.Code)
	}
	return view
}

// validateAddonChoices 拒绝选择了不适用附加组件的请求。
func validateAddonChoices(req ui.InstallRequest, sel install.Selection) error {
	applicable := applicableAddonKinds(sel)
	for _, choice := range req.Addons {
		if _, known := installAddonSpecs[choice.Kind]; !known {
			return fmt.Errorf("app: 未知附加组件 %q", choice.Kind)
		}
		if choice.Disabled || slices.Contains(applicable, choice.Kind) {
			continue
		}
		switch choice.Kind {
		case "fabric-api":
			return fmt.Errorf("app: 附加组件 Fabric API 需要先选择 Fabric")
		case "legacy-fabric-api":
			return fmt.Errorf("app: 附加组件 Legacy Fabric API 需要先选择 Legacy Fabric")
		case "optifabric":
			if sel.MainLoader != loader.Fabric {
				return fmt.Errorf("app: 附加组件 OptiFabric 需要先选择 Fabric")
			}
			return fmt.Errorf("app: 附加组件 OptiFabric 需要先选择 OptiFine")
		}
	}
	return nil
}

// resolveInstallSelection 解析附加组件文件并用实际条目重新校验加载器组合。
func (a *App) resolveInstallSelection(ctx context.Context, req ui.InstallRequest) (install.Selection, []comp.File, error) {
	sel := baseInstallSelection(req)
	if err := validateAddonChoices(req, sel); err != nil {
		return install.Selection{}, nil, err
	}
	if req.OptiFineVersion != "" {
		if err := ctx.Err(); err != nil {
			return install.Selection{}, nil, err
		}
		if a.loaders == nil {
			return install.Selection{}, nil, fmt.Errorf("app: 尚未启动")
		}
		entries, err := a.loaders.Versions(ctx, loader.OptiFine, req.VersionID)
		if err != nil {
			return install.Selection{}, nil, fmt.Errorf("app: 解析 OptiFine 版本失败: %w", err)
		}
		var target *loader.Entry
		for i := range entries {
			if entries[i].Version == req.OptiFineVersion || entries[i].FileName == req.OptiFineVersion {
				target = &entries[i]
				break
			}
		}
		if target == nil {
			return install.Selection{}, nil, fmt.Errorf("app: OptiFine 未找到版本 %s", req.OptiFineVersion)
		}
		sel.OptiFineForgeRequirement = target.RequiredForgeVersion
		sel.OptiFineNeoForgeRequirement = target.RequiredNeoForgeVersion
	}

	choices := make(map[string]ui.InstallAddonChoice, len(req.Addons))
	for _, choice := range req.Addons {
		choices[choice.Kind] = choice
	}
	var files []comp.File
	for _, kind := range applicableAddonKinds(sel) {
		setAddonSelection(&sel, kind, "")
		choice, ok := choices[kind]
		if !ok {
			choice = ui.InstallAddonChoice{Kind: kind}
		}
		if choice.Disabled {
			continue
		}
		file, selected, err := a.resolveAddonFile(ctx, kind, req.VersionID, choice)
		if err != nil {
			return install.Selection{}, nil, err
		}
		if selected {
			setAddonSelection(&sel, kind, file.ID)
			files = append(files, file)
		}
	}
	if compat := install.Evaluate(sel); compat.Conflict != nil {
		return install.Selection{}, nil, fmt.Errorf("app: %w", compat.Conflict)
	}
	return sel, files, nil
}

// resolveAddonFile 解析附加组件文件：指定 FileID 时严格校验，自动模式找不到兼容版本时跳过。
func (a *App) resolveAddonFile(ctx context.Context, kind, gameVersion string, choice ui.InstallAddonChoice) (comp.File, bool, error) {
	spec, ok := installAddonSpecs[kind]
	if !ok {
		return comp.File{}, false, fmt.Errorf("app: 未知附加组件 %q", kind)
	}
	if a.comp == nil {
		if choice.FileID != "" {
			return comp.File{}, false, fmt.Errorf("app: 尚未启动")
		}
		return comp.File{}, false, nil
	}
	if err := ctx.Err(); err != nil {
		return comp.File{}, false, err
	}
	if !install.AutoSelectAddon(kind, gameVersion) {
		if choice.FileID != "" {
			return comp.File{}, false, fmt.Errorf("app: 附加组件 %s 不支持 Minecraft %s，请按提示手动安装替代组件", kind, gameVersion)
		}
		return comp.File{}, false, nil
	}
	if choice.FileID != "" {
		file, err := a.comp.File(ctx, spec.source, spec.projectID, choice.FileID)
		if err != nil {
			return comp.File{}, false, fmt.Errorf("app: 解析附加组件 %s 失败: %w", kind, err)
		}
		if !slices.Contains(file.GameVersions, gameVersion) {
			return comp.File{}, false, fmt.Errorf("app: 附加组件 %s 文件 %s 不支持 Minecraft %s", kind, file.Name, gameVersion)
		}
		return file, true, nil
	}
	file, err := a.comp.LatestCompatibleFile(ctx, spec.source, spec.projectID, gameVersion)
	if err != nil {
		if ctx.Err() != nil {
			return comp.File{}, false, ctx.Err()
		}
		if a.Log != nil {
			a.Log.Warn("自动选择附加组件失败，跳过", "kind", kind, "version", gameVersion, log.KeyErr, err)
		}
		return comp.File{}, false, nil
	}
	return file, true, nil
}

// cmdListInstallAddonFiles 返回附加组件在指定游戏版本下的可选文件。
func (a *App) cmdListInstallAddonFiles(ctx context.Context, kind, gameVersion string) ([]ui.InstallAddonFileView, error) {
	spec, ok := installAddonSpecs[kind]
	if !ok {
		return nil, fmt.Errorf("app: 未知附加组件 %q", kind)
	}
	if a.comp == nil {
		return nil, fmt.Errorf("app: 尚未启动")
	}
	if strings.TrimSpace(gameVersion) == "" {
		return nil, fmt.Errorf("app: 获取附加组件文件需要游戏版本")
	}
	files, err := a.comp.Files(ctx, spec.source, spec.projectID, comp.FileFilter{GameVersion: gameVersion})
	if err != nil {
		return nil, err
	}
	sort.SliceStable(files, func(i, j int) bool { return files[i].PublishedAt.After(files[j].PublishedAt) })
	views := make([]ui.InstallAddonFileView, 0, len(files))
	for _, file := range files {
		releaseType := ""
		switch file.ReleaseType {
		case comp.Release:
			releaseType = "release"
		case comp.Beta:
			releaseType = "beta"
		case comp.Alpha:
			releaseType = "alpha"
		}
		name := file.Version
		if name == "" {
			name = file.Name
		}
		views = append(views, ui.InstallAddonFileView{ID: file.ID, Name: name, Version: file.Version, ReleaseType: releaseType})
	}
	return views, nil
}

// installAddons 把解析好的附加组件文件下载到实例 mods 目录。
func (a *App) installAddons(ctx context.Context, task int64, instanceDir string, inst instance.Instance, files []comp.File) error {
	if len(files) == 0 {
		return nil
	}
	if a.comp == nil {
		return fmt.Errorf("app: 尚未启动")
	}
	layout := instance.LayoutFor(a.Root, instanceDir, inst.Isolated)
	if err := os.MkdirAll(layout.ModsDir, 0o755); err != nil {
		return fmt.Errorf("app: 创建实例 mod 目录失败: %w", err)
	}
	_, err := a.comp.Download(ctx, comp.InstallPlan{Files: files}, layout.ModsDir, func(p net.Progress) {
		a.tasks.Update(task, "附加组件", p.BytesDone, p.BytesTotal, float64(p.Speed))
	})
	if err != nil {
		return fmt.Errorf("app: 下载附加组件失败: %w", err)
	}
	return nil
}
