package ui

import (
	"context"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestInstallWizardDefaultsRequestAndAddons(t *testing.T) {
	s := testState(PageDownloadInstall)
	s.Download = DownloadDraft{Isolated: true}
	s.MinecraftVersions = []VersionOptionView{
		{ID: "1.20.4", Type: "release", ReleaseTime: "2024-04-23T10:00:00Z"},
		{ID: "24w03a", Type: "snapshot", ReleaseTime: "2024-01-17T10:00:00Z"},
	}
	s.selectInstallVersion(VersionOptionView{ID: "1.20.4", Type: "release"})
	if !s.downloadConfiguring || s.Download.VersionID != "1.20.4" || s.Download.InstanceName != "1.20.4" {
		t.Fatalf("after selecting version: %+v configuring=%v", s.Download, s.downloadConfiguring)
	}
	s.chooseInstallLoaderVersion("fabric", LoaderVersionView{Version: "0.15.11+local"})
	if s.Download.LoaderID != "fabric" || s.Download.LoaderVersion != "0.15.11+local" {
		t.Fatalf("loader selection = %+v", s.Download)
	}
	if s.Download.InstanceName != "1.20.4-Fabric_0.15.11" {
		t.Fatalf("default name = %q", s.Download.InstanceName)
	}
	req := s.installRequest()
	if len(req.Addons) != 1 || req.Addons[0].Kind != "fabric-api" || req.Addons[0].Disabled || req.Addons[0].FileID != "" {
		t.Fatalf("fabric addon request = %+v", req.Addons)
	}
	s.clearInstallAddon("fabric-api")
	req = s.installRequest()
	if len(req.Addons) != 1 || !req.Addons[0].Disabled {
		t.Fatalf("cleared addon request = %+v", req.Addons)
	}
	s.chooseInstallAddon("fabric-api", InstallAddonFileView{ID: "file-1", Name: "Fabric API 0.100"})
	req = s.installRequest()
	if len(req.Addons) != 1 || req.Addons[0].FileID != "file-1" || req.Addons[0].Disabled {
		t.Fatalf("chosen addon request = %+v", req.Addons)
	}
	s.chooseInstallLoaderVersion("optifine", LoaderVersionView{Version: "1.20.4-OptiFine_HD_U_I6", RequiredForgeVersion: "47.2.0"})
	if s.Download.OptiFineVersion == "" || s.Download.OptiFineRequiresForge != "47.2.0" {
		t.Fatalf("optifine selection = %+v", s.Download)
	}
	if s.Download.InstanceName != "1.20.4-Fabric_0.15.11-OptiFine_HD_U_I6" {
		t.Fatalf("name with optifine = %q", s.Download.InstanceName)
	}
	req = s.installRequest()
	if len(req.Addons) != 2 {
		t.Fatalf("fabric+optifine addons = %+v", req.Addons)
	}
	s.clearInstallLoader("fabric")
	if s.Download.LoaderID != "" || len(s.Download.AddonFiles) != 0 || len(s.Download.AddonOff) != 0 {
		t.Fatalf("after clearing main loader: %+v", s.Download)
	}
	if s.Download.InstanceName != "1.20.4-OptiFine_HD_U_I6" {
		t.Fatalf("name after clearing fabric = %q", s.Download.InstanceName)
	}
}

func TestInstallWizardSubmitReturnsToSelection(t *testing.T) {
	s := testState(PageDownloadInstall)
	s.Download = DownloadDraft{Isolated: true}
	var got InstallRequest
	s.Commands.InstallVersion = func(ctx context.Context, req InstallRequest) error {
		got = req
		return nil
	}
	s.selectInstallVersion(VersionOptionView{ID: "1.20.4", Type: "release"})
	s.chooseInstallLoaderVersion("fabric", LoaderVersionView{Version: "0.15.11"})
	s.installVersion()
	waitUI(t, s, func() bool { return got.VersionID != "" })
	if got.InstanceName != "1.20.4-Fabric_0.15.11" || got.LoaderID != "fabric" || !got.Isolated || len(got.Addons) != 1 {
		t.Fatalf("install request = %+v", got)
	}
	if s.downloadConfiguring || s.Download.VersionID != "" || s.Download.InstanceName != "" {
		t.Fatalf("draft should reset after submit: %+v configuring=%v", s.Download, s.downloadConfiguring)
	}
}

func TestInstallAndCreateCarryCustomInstanceLocation(t *testing.T) {
	s := testState(PageDownloadInstall)
	s.Download = DownloadDraft{Isolated: true}
	s.selectInstallVersion(VersionOptionView{ID: "1.20.4", Type: "release"})
	s.Download.InstanceLocation = "/Volumes/Data/mc/instances"
	if got := s.installRequest().InstanceLocation; got != "/Volumes/Data/mc/instances" {
		t.Fatalf("install request location = %q", got)
	}

	n := testState(PageInstances)
	n.NewInstance = InstanceDraft{Name: "scattered", VersionID: "1.20.4", Location: "/Volumes/Data/mc/instances"}
	var name, version, location string
	defaultCalled := false
	n.Commands.CreateInstance = func(ctx context.Context, n, v string) error {
		defaultCalled = true
		return nil
	}
	n.Commands.CreateInstanceAt = func(ctx context.Context, n, v, loc string) error {
		name, version, location = n, v, loc
		return nil
	}
	n.createInstance()
	waitUI(t, n, func() bool { return name != "" })
	if defaultCalled || name != "scattered" || version != "1.20.4" || location != "/Volumes/Data/mc/instances" {
		t.Fatalf("CreateInstanceAt args = %q/%q/%q defaultCalled=%v", name, version, location, defaultCalled)
	}
}

func TestInstallVertionsCategoriesAndLatest(t *testing.T) {
	s := testState(PageDownloadInstall)
	s.MinecraftVersions = []VersionOptionView{
		{ID: "1.20.4", Type: "release", ReleaseTime: "2024-04-23T10:00:00Z"},
		{ID: "1.20.5", Type: "release", ReleaseTime: "2024-05-01T10:00:00Z"},
		{ID: "24w03a", Type: "snapshot", ReleaseTime: "2025-01-17T10:00:00Z"},
		{ID: "b1.7.3", Type: "old_beta", ReleaseTime: "2011-07-07T10:00:00Z"},
		{ID: "24w14potato", Type: "snapshot", ReleaseTime: "2024-04-01T10:00:00Z"},
	}
	byCategory := s.installVersionsByCategory()
	if len(byCategory["release"]) != 2 || byCategory["release"][0].ID != "1.20.5" {
		t.Fatalf("release category = %+v", byCategory["release"])
	}
	if len(byCategory["old"]) != 1 || len(byCategory["aprilfools"]) != 1 || len(byCategory["snapshot"]) != 1 {
		t.Fatalf("categories = %+v", byCategory)
	}
	latest := s.latestVersions(byCategory)
	if len(latest) != 2 || latest[0].v.ID != "1.20.5" || latest[1].v.ID != "24w03a" {
		t.Fatalf("latest versions = %+v", latest)
	}
}

func TestCompDetailFiltersFilesByVersionAndLoader(t *testing.T) {
	s := testState(PageDownloadMod)
	s.CompDetailSource, s.CompDetailID = "modrinth", "proj"
	s.CompFilesSource, s.CompFilesProject = "modrinth", "proj"
	s.CompFiles = []CompFileView{
		{ID: "a", GameVersions: []string{"1.20.4"}, Loaders: []string{"fabric"}},
		{ID: "b", GameVersions: []string{"1.20.4"}, Loaders: []string{"forge"}},
		{ID: "c", GameVersions: []string{"1.21.1"}, Loaders: []string{"fabric"}},
	}
	s.CompDetailVersionFilter = "1.20.4"
	if got := s.compDetailFilteredFiles(); len(got) != 2 {
		t.Fatalf("version filter files = %+v", got)
	}
	s.CompDetailLoaderFilter = "fabric"
	if got := s.compDetailFilteredFiles(); len(got) != 1 || got[0].ID != "a" {
		t.Fatalf("version+loader filter files = %+v", got)
	}
	if versions := s.compDetailVersions(); len(versions) != 2 {
		t.Fatalf("versions = %v", versions)
	}
	if loaders := s.compDetailLoaders(); len(loaders) != 2 {
		t.Fatalf("loaders = %v", loaders)
	}
}

func TestMoveCompFavoriteUpdatesGroup(t *testing.T) {
	s := testState(PageDownloadFavorites)
	s.CompFavorites = []CompProjectView{{Source: "modrinth", ID: "p1", Group: ""}}
	s.CompFavoriteMoveTargets = []string{"shaders"}
	var moved []string
	s.Commands.SetCompFavoriteGroup = func(ctx context.Context, source, projectID, group string) error {
		moved = []string{source, projectID, group}
		return nil
	}
	s.moveCompFavorite(0)
	if len(moved) != 3 || moved[2] != "shaders" || s.CompFavorites[0].Group != "shaders" {
		t.Fatalf("move favorite = %v group=%q", moved, s.CompFavorites[0].Group)
	}
}

func TestDownloadViewsRenderWithData(t *testing.T) {
	for _, page := range []Page{PageDownloadInstall, PageDownloadClient, PageDownloadForge, PageDownloadFabric, PageDownloadMod, PageDownloadFavorites, PageDownloadModpack} {
		s := testState(page)
		s.Download = DownloadDraft{Isolated: true}
		s.MinecraftVersions = []VersionOptionView{
			{ID: "1.20.4", Type: "release", ReleaseTime: "2024-04-23T10:00:00Z"},
			{ID: "24w03a", Type: "snapshot", ReleaseTime: "2024-01-17T10:00:00Z"},
		}
		if page == PageDownloadInstall {
			s.selectInstallVersion(s.MinecraftVersions[0])
			s.chooseInstallLoaderVersion("fabric", LoaderVersionView{Version: "0.15.11"})
			s.LoaderVersions = []LoaderVersionView{{Version: "0.15.11", ReleaseType: "stable"}}
			s.installLoaderOpen = "fabric"
		}
		if page == PageDownloadMod || page == PageDownloadFavorites {
			s.CompResultsPage = page
			s.CompResults = []CompProjectView{{Source: "modrinth", ID: "proj", ProjectType: "mod", Title: "Sodium", Summary: "FPS", Categories: []string{"optimization"}, Downloads: 10, UpdatedAt: 1700000000}}
			if page == PageDownloadMod {
				s.CompDetailSource, s.CompDetailID = "modrinth", "proj"
				s.CompDetail = s.CompResults[0]
				s.CompFilesSource, s.CompFilesProject = "modrinth", "proj"
				s.CompFiles = []CompFileView{{Source: "modrinth", ID: "f1", Name: "sodium.jar", Version: "0.5", Size: 100, PublishedAt: 1700000000}}
			} else {
				s.CompFavorites = []CompProjectView{{Source: "modrinth", ID: "p1", ProjectType: "mod", Title: "Iris", Group: ""}}
				s.CompFavoriteMoveTargets = []string{""}
				s.compFavoritesLoaded = true
				s.compFavoriteGroupsLoaded = true
			}
		}
		tt := ui.NewTester(s.View, 1000, 760)
		img := tt.Image()
		if img == nil || img.Bounds().Dx() != 1000 {
			t.Fatalf("page %v render failed", page)
		}
	}
}
