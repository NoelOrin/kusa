# dmgbuild 配置：kusa 安装盘的窗口布局与品牌背景。
# 路径由发布工作流通过 -D 传入；默认值可在仓库根目录直接运行。
defines = globals().get("defines", {})

app = defines.get("app", "dist/kusa.app")
background = defines.get("background", "docs/public/brand/dmg-background.png")
volume_icon = defines.get("icon", app + "/Contents/Resources/AppIcon.icns")

files = [app]
symlinks = {"Applications": "/Applications"}
background = background
icon = volume_icon
window_rect = ((200, 200), (660, 420))
icon_size = 112
text_size = 14
icon_locations = {
    "kusa.app": (170, 215),
    "Applications": (490, 215),
}
show_status_bar = False
show_tab_view = False
show_toolbar = False
show_pathbar = False
show_sidebar = False
default_view = "icon-view"
arrange_by = None
label_pos = "bottom"
format = "ULMO"
filesystem = "HFS+"
