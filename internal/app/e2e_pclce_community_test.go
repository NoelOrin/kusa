package app

import (
	"testing"
	"time"

	"github.com/NoelOrin/kusa/internal/ui"
	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

// TestE2EAuditCommunityFlow 实测：社区资源搜索（Modrinth 真实网络）→ 详情 → 收藏。
func TestE2EAuditCommunityFlow(t *testing.T) {
	x := newE2EAudit(t)
	tr := x.tr
	x.a.UI.Select(ui.PageDownloadMod)
	x.settle(500*time.Millisecond, func() bool { return false })
	x.snap("comp-01-before-search")

	if err := x.typeInto(tr.T(i18n.CompSearchPlaceholder), "sodium"); err != nil {
		x.logf("type search: %v", err)
	}
	if err := x.clickText(tr.T(i18n.CompSearchAction)); err != nil {
		x.logf("click search: %v", err)
	}
	ok := x.settle(25*time.Second, func() bool {
		return len(x.a.UI.CompResults) > 0 || x.a.UI.LastError != "" || x.a.UI.CompSearching == false && x.a.UI.CompResultsPage == ui.PageDownloadMod
	})
	x.logf("search settle=%v results=%d total=%d err=%q lastErr=%q", ok, len(x.a.UI.CompResults), x.a.UI.CompTotal, x.a.UI.VersionsErr, x.a.UI.LastError)
	if len(x.a.UI.CompResults) == 0 {
		x.snap("comp-02-no-results")
		x.dumpLog()
		return
	}
	first := x.a.UI.CompResults[0]
	x.logf("first result: %+v", first)
	x.snap("comp-02-results")

	// 点击第一条结果进入详情
	if err := x.clickText(first.Title); err != nil {
		x.logf("click result: %v", err)
	}
	detailOK := x.settle(20*time.Second, func() bool {
		return x.a.UI.CompDetail.Title != "" && !x.a.UI.CompDetailLoading && !x.a.UI.CompFilesLoading
	})
	x.logf("detail settle=%v title=%q id=%q files=%d filesErr=%q", detailOK, x.a.UI.CompDetail.Title, x.a.UI.CompDetail.ID, len(x.a.UI.CompFiles), x.a.UI.LastError)
	x.snap("comp-03-detail")

	// 收藏：详情页右上角心形图标按钮（无文本，按坐标点击）
	favBefore := x.a.UI.CompDetail.Favorite
	x.logf("favorite before=%v source=%s id=%s", favBefore, x.a.UI.CompDetailSource, x.a.UI.CompDetailID)
	x.tt.ClickAt(1222, 187)
	x.tt.Frame()
	x.tt.Advance(300 * time.Millisecond)
	x.tt.Frame()
	x.settle(5*time.Second, func() bool { return x.a.UI.CompDetail.Favorite != favBefore })
	x.logf("favorite after=%v lastErr=%q", x.a.UI.CompDetail.Favorite, x.a.UI.LastError)

	// 收藏夹页是否出现该项目
	x.a.UI.Select(ui.PageDownloadFavorites)
	x.settle(2*time.Second, func() bool { return len(x.a.UI.CompFavorites) > 0 })
	x.logf("favorites count=%d", len(x.a.UI.CompFavorites))
	for _, f := range x.a.UI.CompFavorites {
		x.logf("fav: %s %s %s group=%q", f.Source, f.ID, f.Title, f.Group)
	}
	x.snap("comp-04-favorites")

	// 返回模组页详情，点「安装到当前实例」（未选实例时）
	x.a.UI.Select(ui.PageDownloadMod)
	x.settle(1*time.Second, func() bool { return x.a.UI.CompDetail.ID != "" || x.a.UI.CompDetailSource != "" })
	x.logf("back to mod page: detail=%q", x.a.UI.CompDetail.Title)
	if x.a.UI.CompDetail.ID == "" {
		if err := x.clickText(first.Title); err != nil {
			x.logf("re-open detail: %v", err)
		}
		x.settle(10*time.Second, func() bool { return !x.a.UI.CompDetailLoading && !x.a.UI.CompFilesLoading && len(x.a.UI.CompFiles) > 0 })
	}
	x.logf("re-opened: title=%q files=%d", x.a.UI.CompDetail.Title, len(x.a.UI.CompFiles))
	if err := x.clickText(tr.T(i18n.CompDetailInstall)); err != nil {
		x.logf("click install-to-instance: %v", err)
	}
	x.settle(3*time.Second, func() bool { return x.a.UI.LastError != "" })
	x.logf("install-to-instance w/o instance -> lastErr=%q", x.a.UI.LastError)
	x.snap("comp-05-install-no-instance")
	x.dumpLog()
}
