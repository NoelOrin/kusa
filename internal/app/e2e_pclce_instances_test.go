package app

import (
	"strings"
	"testing"
	"time"

	mygo "github.com/egoist/mygo/ui"

	"github.com/NoelOrin/kusa/internal/ui"
	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

// typeIntoFieldAt 向屏幕位置 y 附近的下一个输入框输入文本（用于无占位符的输入框）。
func (x *e2eAudit) typeIntoBelow(labelText, text string) error {
	// 找到 label 文本的 y，然后找它下方最近的 textfield。
	var labelY float32 = -1
	for _, a := range x.tt.AccessAll() {
		if a.Role == mygo.RoleText && strings.Contains(a.Name, labelText) {
			labelY = a.Bounds.Y
		}
	}
	if labelY < 0 {
		return errNotFound("label " + labelText)
	}
	var best *mygo.AccessInfo
	for i := range x.tt.AccessAll() {
		a := x.tt.AccessAll()[i]
		if a.Role != mygo.RoleTextField {
			continue
		}
		if a.Bounds.Y >= labelY-4 && (best == nil || a.Bounds.Y < best.Bounds.Y) {
			cp := a
			best = &cp
		}
	}
	if best == nil {
		return errNotFound("textfield below " + labelText)
	}
	// 让字段滚进可视区域内再点击。
	if best.Bounds.Y < 110 || best.Bounds.Y+best.Bounds.H > 830 {
		x.scrollBy(best.Bounds.Y - 380)
		if err := x.typeIntoByValue(best.Value, text); err == nil {
			return nil
		}
	}
	x.tt.ClickAt(best.Bounds.X+best.Bounds.W/2, best.Bounds.Y+best.Bounds.H/2)
	x.tt.Frame()
	x.tt.Type(text)
	x.tt.Frame()
	return nil
}

func TestE2EAuditInstanceLifecycle(t *testing.T) {
	x := newE2EAudit(t)
	tr := x.tr
	x.logf("== instance lifecycle ==")
	if err := x.clickText(tr.T(i18n.SetupNoInstance)); err != nil {
		t.Fatalf("nav to instances: %v", err)
	}
	x.settle(2*time.Second, func() bool { return x.a.UI.Page == ui.PageInstances })
	x.logf("instances page: %v", x.a.UI.Page)

	// 填写实例名 & 版本，点击新建
	if err := x.typeInto(tr.T(i18n.InstancesNamePlaceholder), "e2einst"); err != nil {
		x.logf("type inst name: %v", err)
	}
	if err := x.typeInto(tr.T(i18n.DownloadVersionPlaceholder), "1.20.4"); err != nil {
		x.logf("type version: %v", err)
	}
	x.logf("draft: name=%q version=%q", x.a.UI.NewInstance.Name, x.a.UI.NewInstance.VersionID)
	if err := x.clickText(tr.T(i18n.ActionCreate)); err != nil {
		x.logf("click create: %v", err)
	}
	ok := x.settle(4*time.Second, func() bool { return len(x.a.UI.Instances) > 0 })
	x.logf("after create settle=%v instances=%d lastErr=%q", ok, len(x.a.UI.Instances), x.a.UI.LastError)
	if len(x.a.UI.Instances) > 0 {
		x.logf("instance[0]=%+v", x.a.UI.Instances[0])
	}
	x.snap("inst-01-after-create")

	// 进入实例设置
	if err := x.clickText(tr.T(i18n.ActionInstanceSettings)); err != nil {
		x.logf("click settings: %v", err)
	}
	x.settle(1*time.Second, func() bool { return x.a.UI.Page == ui.PageInstanceSettings })
	x.logf("instance settings page=%v", x.a.UI.Page)
	x.snap("inst-02-settings")

	// 改自定义信息并保存
	if err := x.typeInto(tr.T(i18n.SettingsCustomInfoPlaceholder), "我的生存"); err != nil {
		x.logf("type custom info: %v", err)
	}
	x.logf("draft customInfo=%q", x.a.UI.InstanceSettingsDraft.CustomInfo)
	if err := x.clickAny(tr.T(i18n.ActionSaveSettings)); err != nil {
		x.logf("click save: %v", err)
	}
	x.settle(2*time.Second, func() bool {
		return len(x.a.UI.Instances) > 0 && x.a.UI.Instances[0].CustomInfo == "我的生存"
	})
	x.logf("after save instances[0].CustomInfo=%q lastErr=%q", x.a.UI.Instances[0].CustomInfo, x.a.UI.LastError)

	// 重命名
	if err := x.typeIntoBelow(tr.T(i18n.InstancesName), "e2einst2"); err != nil {
		x.logf("type rename: %v", err)
	}
	x.logf("draft NewName=%q", x.a.UI.InstanceSettingsDraft.NewName)
	if err := x.clickAny(tr.T(i18n.InstanceRenameAction)); err != nil {
		x.logf("click rename: %v", err)
	}
	x.settle(2*time.Second, func() bool {
		for _, in := range x.a.UI.Instances {
			if in.Name == "e2einst2" {
				return true
			}
		}
		return false
	})
	x.logf("after rename: names=%v lastErr=%q", instNames(x.a.UI.Instances), x.a.UI.LastError)

	// 复制
	if err := x.typeInto(tr.T(i18n.InstanceCopyPlaceholder), "e2ecopy"); err != nil {
		x.logf("type copy: %v", err)
	}
	if err := x.clickAny(tr.T(i18n.InstanceCopyAction)); err != nil {
		x.logf("click copy: %v", err)
	}
	x.settle(3*time.Second, func() bool { return len(x.a.UI.Instances) >= 2 })
	x.logf("after copy: names=%v lastErr=%q", instNames(x.a.UI.Instances), x.a.UI.LastError)
	x.snap("inst-03-after-copy")

	// 删除（走确认弹窗 + 回收站）
	if err := x.clickAny(tr.T(i18n.InstanceDelete)); err != nil {
		x.logf("click delete: %v", err)
	}
	x.tt.Frame()
	modal := x.textsJoined()
	x.logf("delete confirm modal=%v", contains(modal, tr.T(i18n.ModalDeleteTitle)))
	x.snap("inst-04-delete-confirm")
	if contains(modal, tr.T(i18n.ModalDeleteTitle)) {
		if err := x.clickText(tr.T(i18n.ModalTrash)); err != nil {
			x.logf("click trash confirm: %v", err)
		}
		x.settle(3*time.Second, func() bool { return len(x.a.UI.Instances) < 2 })
		x.logf("after delete names=%v trashed=%v lastErr=%q", instNames(x.a.UI.Instances), x.os.trashed, x.a.UI.LastError)
	}
	x.snap("inst-05-after-delete")

	// 启动：查看无 Java 的报错（默认环境未装 Java）
	if err := x.clickAny(tr.T(i18n.ActionLaunch)); err != nil {
		x.logf("click launch: %v", err)
	}
	x.settle(3*time.Second, func() bool { return x.a.UI.LastError != "" })
	x.logf("launch -> lastErr=%q", x.a.UI.LastError)
	x.snap("inst-06-launch-result")
	x.dumpLog()
}

func instNames(ins []ui.InstanceView) []string {
	out := make([]string, 0, len(ins))
	for _, i := range ins {
		out = append(out, i.Name)
	}
	return out
}

// typeIntoByValue 找到 value 相同的输入框，滚动到可见后输入；tab 会被清空。
func (x *e2eAudit) typeIntoByValue(value, text string) error {
	for i := 0; i < 10; i++ {
		for _, a := range x.tt.AccessAll() {
			if a.Role == mygo.RoleTextField && a.Value == value && a.Bounds.Y > 100 && a.Bounds.Y < 830 {
				x.tt.ClickAt(a.Bounds.X+a.Bounds.W/2, a.Bounds.Y+a.Bounds.H/2)
				x.tt.Frame()
				x.tt.Type(text)
				x.tt.Frame()
				return nil
			}
		}
		x.scrollBy(200)
	}
	return errNotFound("textfield with value " + value)
}
