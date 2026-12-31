#!/bin/bash
# Dựng một hồ sơ người dùng giả để thử dọn trên macOS. Cách dùng: scripts/sandbox-mac.sh rồi chạy dòng lệnh nó in ra.
# ctime không ai đặt lùi được, nên ứng dụng được cho "sống" ở 100 ngày sau (chỉ có tác dụng trong hồ sơ giả);
# thứ gì phải được coi là mới thì đặt ngày sửa vào chính lúc đó.
set -euo pipefail
root="${1:-$(cd "$(dirname "$0")/.." && pwd)/.cache/sandbox-$(date +%H%M%S)}"
[ ! -e "$root" ] || { echo "Đã có $root, hãy chọn chỗ khác." >&2; exit 1; }
h="$root/Users/thu"; lib="$h/Library"; fresh="$(date -v+100d +%Y%m%d%H%M)"
put() { mkdir -p "$(dirname "$1")"; dd if=/dev/zero of="$1" bs=1024 count="$2" 2>/dev/null; if [ "${3:-}" = moi ]; then touch -t "$fresh" "$1"; fi; }
for i in $(seq 1 40); do put "$root/T/cu-$i/du-lieu.bin" $((300 * i)); done
put "$root/T/dang-lam/ban-nhap.pages" 900 moi
put "$root/T/com.apple.launchd/x" 50
put "$lib/Caches/Google/Chrome/Default/Cache/Cache_Data/f_01" 90000
put "$lib/Application Support/Google/Chrome/Default/Login Data" 40
put "$lib/Application Support/ZaloData/Cache/Cache_Data/x" 22000
put "$lib/Application Support/ZaloData/Database/tin-nhan.db" 48000
put "$lib/Application Support/Cursor/CachedData/a/b.code" 31000
put "$lib/Caches/Homebrew/downloads/abc--ffmpeg.tar.gz" 66000
put "$lib/Developer/Xcode/DerivedData/App-abc/Build/x.o" 84000
put "$lib/Developer/Xcode/iOS DeviceSupport/iPhone16,1 18.0/Symbols/x" 70000
put "$lib/Logs/App/app.log" 9000
put "$lib/Logs/DiagnosticReports/App-2026.ips" 400
put "$h/.npm/_cacache/content-v2/sha512/aa/1" 60000
put "$h/.Trash/bao-cao-cu.docx" 24000
put "$h/Documents/quan-trong.docx" 500
usb="$root/Drives/USB"
for p in web-cu web-dang-lam web-khong-khoa; do
  age=; [ $p = web-dang-lam ] && age=moi
  put "$usb/code/$p/package.json" 2 $age; put "$usb/code/$p/src/main.js" 5 $age
  [ $p = web-khong-khoa ] || put "$usb/code/$p/package-lock.json" 90 $age
  for i in $(seq 1 20); do put "$usb/code/$p/node_modules/goi-$i/index.js" 900 $age; done
done
put "$usb/.Trashes/$(id -u)/phim-cu.mov" 52000
put "$usb/Phim/phim-gia-dinh.mov" 300000
# Cho nhóm Bản sao lưu
put "$h/.app-backups/app-home-20261227.tgz" 8000 moi; put "$usb/Backup/May cu/tai-lieu.dat" 9000; put "$usb/Backup/May cu/OfficeSetup.pkg.bak" 6000
# Cho nhóm Docker và máy ảo điện thoại của trang Quét sâu
put "$lib/Logs/CoreSimulator/CoreSimulator.log" 30000 moi
sdk="$lib/Android/sdk/system-images"
for i in android-30 android-33; do put "$sdk/$i/google_apis/arm64-v8a/system.img" 9000; put "$sdk/$i/google_apis/arm64-v8a/source.properties" 1; done
avd="$h/.android/avd"; put "$avd/Pixel_5.avd/userdata-qemu.img" 14000
printf 'path=%s\ntarget=android-30\n' "$avd/Pixel_5.avd" > "$avd/Pixel_5.ini"
printf 'avd.ini.displayname=Pixel 5\nimage.sysdir.1=system-images/android-30/google_apis/arm64-v8a/\n' > "$avd/Pixel_5.avd/config.ini"
echo "CLEANALL_SHIFT_DAYS=100 CLEANALL_SANDBOX='$root' bin/CleanAll.app/Contents/MacOS/CleanAll"
