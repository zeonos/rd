#!/usr/bin/env bash
# Packs the built Linux app (client/flutter/build/linux) as dist/rd-viewer_<version>_amd64.deb.
#   scripts/package-linux-deb.sh [build number]
#
# Our own package instead of upstream's build.py: that one installs a system
# service that makes the machine reachable, and a viewer must not do that.
set -euo pipefail
cd "$(dirname "$0")/.."
build="${1:-0}"
version="$(sed -n 's/^version = "\(.*\)"/\1/p' client/Cargo.toml | head -1)+rd${build}"
bundle=client/flutter/build/linux/x64/release/bundle
[[ -x "$bundle/rustdesk" ]] || { echo "Build the app first: no $bundle/rustdesk" >&2; exit 1; }

root="$(mktemp -d)"
trap 'rm -rf "$root"' EXIT
chmod 755 "$root"
icons="$root/usr/share/icons/hicolor"
mkdir -p "$root/DEBIAN" "$root/usr/bin" "$root/usr/share/rd" "$root/usr/share/applications" \
  "$root/usr/share/doc/rd-viewer" "$icons/256x256/apps" "$icons/scalable/apps"
cp -r "$bundle/." "$root/usr/share/rd/"
ln -s ../share/rd/rustdesk "$root/usr/bin/rd"
cp "client/res/128x128@2x.png" "$icons/256x256/apps/rd-viewer.png"
cp client/res/scalable.svg "$icons/scalable/apps/rd-viewer.svg"

# StartupWMClass is the binary's name, which stays upstream's.
cat > "$root/usr/share/applications/rd-viewer.desktop" <<'DESKTOP'
[Desktop Entry]
Name=RD
GenericName=Remote Desktop
Comment=Connect to your RD devices
Exec=rd %u
Icon=rd-viewer
Terminal=false
Type=Application
StartupNotify=true
Categories=Network;RemoteAccess;GTK;
StartupWMClass=rustdesk
MimeType=x-scheme-handler/rd;
DESKTOP

cat > "$root/usr/share/doc/rd-viewer/copyright" <<'COPYRIGHT'
RD is based on RustDesk (https://github.com/rustdesk/rustdesk), AGPL-3.0.
Source of this build: https://github.com/zeonos/rd
COPYRIGHT

cat > "$root/DEBIAN/control" <<CONTROL
Package: rd-viewer
Version: $version
Section: net
Priority: optional
Architecture: amd64
Maintainer: RD project <noreply@github.com>
Homepage: https://github.com/zeonos/rd
Installed-Size: $(du -sk "$root/usr" | cut -f1)
Depends: libgtk-3-0t64 | libgtk-3-0, libxcb-randr0, libxdo3 | libxdo4, libxfixes3, libxcb-shape0, libxcb-xfixes0, libasound2t64 | libasound2, libsystemd0, curl, libva2, libva-drm2, libva-x11-2, libgstreamer-plugins-base1.0-0, gstreamer1.0-pipewire, libayatana-appindicator3-1
Description: RD remote control viewer
 Connects to the devices on your RD server. This computer itself is not
 registered with the server and cannot be reached.
CONTROL

mkdir -p dist
dpkg-deb --root-owner-group -b "$root" "dist/rd-viewer_${version}_amd64.deb"
