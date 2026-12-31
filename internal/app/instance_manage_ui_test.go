package app

import (
	"context"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	mygo "github.com/egoist/mygo/ui"

	"github.com/NoelOrin/kusa/internal/ui"
)

// TestInstancesPageMultiGroupRender 用无头 Tester 真实渲染多实例管理页，
// 验证收藏夹、自定义分类、常规自动分组、隐藏分组与搜索过滤在界面上的呈现。
func TestInstancesPageMultiGroupRender(t *testing.T) {
	a, _ := newTestApp(t)
	if err := a.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for _, name := range []string{"生存一号", "工业服", "快照测试", "纯净版"} {
		if err := a.cmdCreateInstance(ctx, name, "1.20.4"); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.cmdCreateInstanceCategory(ctx, "生存"); err != nil {
		t.Fatal(err)
	}
	if err := a.cmdSetInstanceCategory(ctx, "生存一号", "生存"); err != nil {
		t.Fatal(err)
	}
	if err := a.cmdToggleInstanceFavorite(ctx, "工业服"); err != nil {
		t.Fatal(err)
	}
	if err := a.cmdSetInstanceHidden(ctx, "快照测试", true); err != nil {
		t.Fatal(err)
	}
	a.UI.SelectedInstance = "生存一号"
	a.UI.Select(ui.PageInstances)

	tt := mygo.NewTester(a.UI.View, 1280, 1100)
	render := func() []string {
		tt.Frame()
		tt.Advance(300 * time.Millisecond)
		tt.Frame()
		return tt.Texts()
	}

	texts := render()
	for _, want := range []string{"我的星标", "生存 (1)", "其他实例 (1)", "工业服", "纯净版"} {
		if !slices.Contains(texts, want) {
			t.Fatalf("普通分组视图缺少 %q，当前文本: %v", want, texts)
		}
	}
	if slices.Contains(texts, "快照测试") || slices.Contains(texts, "隐藏列表 (1)") {
		t.Fatalf("普通分组视图不应显示隐藏的实例: %v", texts)
	}

	imgPath := filepath.Join(t.TempDir(), "multi-instance.png")
	f, err := os.Create(imgPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, tt.Image()); err != nil {
		f.Close()
		t.Fatal(err)
	}
	f.Close()
	t.Log("screenshot:", imgPath)

	// 隐藏分组视图
	a.UI.InstanceShowHidden = true
	texts = render()
	if !slices.Contains(texts, "隐藏列表 (1)") || !slices.Contains(texts, "快照测试") {
		t.Fatalf("隐藏分组视图未显示隐藏实例: %v", texts)
	}
	if slices.Contains(texts, "我的星标") {
		t.Fatalf("隐藏分组视图不应混入收藏夹: %v", texts)
	}

	// 搜索过滤：命中的收藏实例保留，未命中的自定义分组（含计数标题）消失
	a.UI.InstanceShowHidden = false
	a.UI.InstanceSearch = "工业"
	texts = render()
	if !slices.Contains(texts, "我的星标") || !slices.Contains(texts, "工业服") {
		t.Fatalf("搜索收藏实例应命中: %v", texts)
	}
	if slices.Contains(texts, "生存 (1)") || slices.Contains(texts, "其他实例 (1)") {
		t.Fatalf("搜索时不应显示空的自定义分组或未命中分组: %v", texts)
	}
}
