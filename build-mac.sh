#!/bin/bash
# Kiểm tra rồi đóng gói CleanAll cho macOS: bin/CleanAll.app, bin/CleanAll-<phiên bản>-macos.zip và .dmg. Chạy trên máy Mac.
#   --fast             bỏ qua kiểm tra
#   VERSION=1.2.3      mặc định lấy trong internal/service
#   CLEANALL_HOME=...  địa chỉ kho mã; bỏ trống thì ứng dụng ẩn liên kết tải bản mới
#   SIGN_ID=...        "Developer ID Application: ..."; bỏ trống thì ký tạm, macOS sẽ hỏi khi mở lần đầu
#   NOTARY_PROFILE=... tên hồ sơ đã lưu bằng `xcrun notarytool store-credentials`
set -euo pipefail
cd "$(dirname "$0")"
version="${VERSION:-$(sed -nE 's/.*Version *= *"([0-9.]+)".*/\1/p' internal/service/*.go | head -1)}"
[[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo "Phiên bản phải có dạng 1.2.3: $version" >&2; exit 1; }
# Go 1.27 bỏ macOS 12, nên luôn dựng bằng Go 1.26; máy có bản khác thì Go tự tải đúng bản này về cache.
[[ "$(go env GOVERSION)" == go1.26* ]] || export GOTOOLCHAIN=go1.26.12
export MACOSX_DEPLOYMENT_TARGET=12.0 CGO_ENABLED=1
export CGO_CFLAGS="-mmacosx-version-min=12.0" CGO_LDFLAGS="-mmacosx-version-min=12.0"
work="$PWD/.cache/mac"; rm -rf "$work"; mkdir -p "$work" bin

[ -d frontend/node_modules ] || (cd frontend && npm ci --no-audit --no-fund)
(cd frontend && npm run -s build)

if [ "${1:-}" != "--fast" ]; then
  # Các kiểm tra độc lập nên chạy cùng lúc; lỗi ở đâu thì in nguyên văn ở đó.
  pids=(); names=("go vet ./..." "go test ./..." "npm run -s check --prefix frontend" "npm run -s test --prefix frontend")
  for i in "${!names[@]}"; do ${names[$i]} >"$work/check-$i.log" 2>&1 & pids+=($!); done
  bad=0
  for i in "${!names[@]}"; do wait "${pids[$i]}" || { bad=1; echo "--- ${names[$i]} lỗi"; cat "$work/check-$i.log"; }; done
  [ $bad = 0 ] || { echo "Kiểm tra không đạt, chưa đóng gói." >&2; exit 1; }
fi

flags="-s -w -X cleanall/internal/service.Version=$version -X cleanall/internal/service.Home=${CLEANALL_HOME:-}"
for arch in arm64 amd64; do GOARCH=$arch go build -tags production -trimpath -ldflags "$flags" -o "$work/$arch" .; done

app="$work/dmg/CleanAll.app"; mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources" "$work/CleanAll.iconset"
lipo -create -output "$app/Contents/MacOS/CleanAll" "$work/arm64" "$work/amd64"
for s in 16 32 128 256 512; do
  sips -z $s $s build/icon-mac.png --out "$work/CleanAll.iconset/icon_${s}x${s}.png" >/dev/null
  sips -z $((s * 2)) $((s * 2)) build/icon-mac.png --out "$work/CleanAll.iconset/icon_${s}x${s}@2x.png" >/dev/null
done
iconutil -c icns -o "$app/Contents/Resources/CleanAll.icns" "$work/CleanAll.iconset"
sed "s/@VERSION@/$version/g" build/Info.plist >"$app/Contents/Info.plist"
plutil -lint -s "$app/Contents/Info.plist"
cp LICENSE THIRD_PARTY.md "$app/Contents/Resources/"

if [ -n "${SIGN_ID:-}" ]; then codesign --force --options runtime --timestamp --sign "$SIGN_ID" "$app"; else codesign --force --sign - "$app"; fi
codesign --verify --strict "$app"

name="bin/CleanAll-$version-macos"; rm -rf bin/CleanAll.app "$name.zip" "$name.dmg"
pack() { ditto -c -k --keepParent "$app" "$name.zip"; }
pack
if [ -n "${NOTARY_PROFILE:-}" ]; then
  xcrun notarytool submit "$name.zip" --keychain-profile "$NOTARY_PROFILE" --wait
  xcrun stapler staple "$app"; rm "$name.zip"; pack
fi
ln -s /Applications "$work/dmg/Applications"
hdiutil create -quiet -volname CleanAll -srcfolder "$work/dmg" -format UDZO -ov "$name.dmg"
if [ -n "${SIGN_ID:-}" ]; then codesign --timestamp --sign "$SIGN_ID" "$name.dmg"; fi
if [ -n "${NOTARY_PROFILE:-}" ]; then
  xcrun notarytool submit "$name.dmg" --keychain-profile "$NOTARY_PROFILE" --wait
  xcrun stapler staple "$name.dmg"
fi
ditto "$app" bin/CleanAll.app
rm -rf "$work"
ls -lh "$name.zip" "$name.dmg"
