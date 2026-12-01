#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
cd "$SCRIPT_DIR"

echo "Building HermesBrowserBridge (release)..."
swift build -c release

BIN_PATH="$(swift build -c release --show-bin-path)/HermesBrowserBridge"
APP_DIR="$SCRIPT_DIR/../HermesBrowserBridge.app"

rm -rf "$APP_DIR"
mkdir -p "$APP_DIR/Contents/MacOS" "$APP_DIR/Contents/Resources"

cp "$BIN_PATH" "$APP_DIR/Contents/MacOS/HermesBrowserBridge"
chmod +x "$APP_DIR/Contents/MacOS/HermesBrowserBridge"

# Generate monochrome H AppIcon.icns
ICONSET_DIR="$(mktemp -d)/AppIcon.iconset"
mkdir -p "$ICONSET_DIR"
python3 - "$ICONSET_DIR" <<'PY'
import os, struct, sys, zlib

out_dir = sys.argv[1]

def make_png(size, path):
    rows = []
    margin = size * 0.10
    radius = size * 0.22
    inner_left = margin + radius
    inner_right = size - margin - radius
    inner_top = margin + radius
    inner_bottom = size - margin - radius

    for y in range(size):
        row = bytearray([0])
        for x in range(size):
            px, py = x + 0.5, y + 0.5
            # Rounded rect SDF
            dx = max(inner_left - px, 0, px - inner_right)
            dy = max(inner_top - py, 0, py - inner_bottom)
            in_box = (dx * dx + dy * dy <= radius * radius) and (margin <= px <= size - margin) and (margin <= py <= size - margin)
            if in_box:
                nx = px / size
                ny = py / size
                in_h = (
                    (0.28 <= nx <= 0.40 and 0.24 <= ny <= 0.76) or
                    (0.60 <= nx <= 0.72 and 0.24 <= ny <= 0.76) or
                    (0.28 <= nx <= 0.72 and 0.44 <= ny <= 0.56)
                )
                if in_h:
                    row.extend((255, 255, 255, 255))
                else:
                    row.extend((24, 24, 27, 255))
            else:
                row.extend((0, 0, 0, 0))
        rows.append(bytes(row))
    raw = b"".join(rows)
    def chunk(tag, data):
        return struct.pack(">I", len(data)) + tag + data + struct.pack(">I", zlib.crc32(tag + data) & 0xffffffff)
    ihdr = struct.pack(">IIBBBBB", size, size, 8, 6, 0, 0, 0)
    png = b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", ihdr) + chunk(b"IDAT", zlib.compress(raw)) + chunk(b"IEND", b"")
    with open(path, "wb") as f:
        f.write(png)

for s in (16, 32, 128, 256, 512):
    make_png(s, os.path.join(out_dir, f"icon_{s}x{s}.png"))
    make_png(s * 2, os.path.join(out_dir, f"icon_{s}x{s}@2x.png"))
PY
iconutil -c icns "$ICONSET_DIR" -o "$APP_DIR/Contents/Resources/AppIcon.icns"
rm -rf "$(dirname "$ICONSET_DIR")"

cat > "$APP_DIR/Contents/Info.plist" <<'EOF'
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>CFBundleDevelopmentRegion</key>
    <string>en</string>
    <key>CFBundleExecutable</key>
    <string>HermesBrowserBridge</string>
    <key>CFBundleIconFile</key>
    <string>AppIcon</string>
    <key>CFBundleIdentifier</key>
    <string>com.hermes.browserbridge</string>
    <key>CFBundleInfoDictionaryVersion</key>
    <string>6.0</string>
    <key>CFBundleName</key>
    <string>Hermes Browser Bridge</string>
    <key>CFBundlePackageType</key>
    <string>APPL</string>
    <key>CFBundleShortVersionString</key>
    <string>1.0.0</string>
    <key>CFBundleVersion</key>
    <string>1</string>
    <key>LSMinimumSystemVersion</key>
    <string>13.0</string>
    <key>LSUIElement</key>
    <true/>
    <key>NSHighResolutionCapable</key>
    <true/>
</dict>
</plist>
EOF

codesign --force --deep --sign - "$APP_DIR" 2>/dev/null || true
echo "Built: $APP_DIR"
