# dmgbuild settings for the NitroGo disk image (see the macos job in
# .github/workflows/build.yml):
#
#   dmgbuild -s build/darwin/dmg/settings.py -D app=out/NitroGo.app \
#            -D background=build/darwin/dmg/background.png "NitroGo" NitroGo.dmg
#
# The window shows NitroGo.app, an arrow and a link to Applications: drag
# one onto the other to install. background@2x.png is picked up for Retina
# screens. The background is a medium blue because, with a background
# picture, Finder writes the icon names in black in light mode and in white
# in dark mode: both must stay readable.

import os.path

app = defines["app"]  # noqa: F821 (provided by dmgbuild)
app_name = os.path.basename(app)

format = "ULFO"  # LZFSE compression: smaller, opens on macOS 10.11 and later
filesystem = "HFS+"
size = None  # computed from the contents

files = [app]
symlinks = {"Applications": "/Applications"}
hide_extensions = [app_name]

icon = os.path.join(app, "Contents", "Resources", "icons.icns")  # volume icon
# dmgbuild runs this file without __file__: the path comes from the command
# line, relative to the repository root by default.
background = defines.get("background", "build/darwin/dmg/background.png")  # noqa: F821

window_rect = ((200, 160), (640, 400))
default_view = "icon-view"
show_status_bar = False
show_tab_view = False
show_toolbar = False
show_pathbar = False
show_sidebar = False
include_icon_view_settings = True
icon_size = 128
text_size = 13
arrange_by = None
icon_locations = {
    app_name: (160, 190),
    "Applications": (480, 190),
}
