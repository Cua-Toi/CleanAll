# Dựng một hồ sơ người dùng giả để thử dọn. Cách dùng: scripts\sandbox.ps1; $env:CLEANALL_SANDBOX=<đường dẫn in ra>; bin\CleanAll.exe
param([string]$Root = "$PSScriptRoot\..\.cache\sandbox-$(Get-Date -Format HHmmss)")
$Root = [IO.Path]::GetFullPath($Root)
if (Test-Path $Root) { throw "Đã có $Root, hãy chọn chỗ khác." }
$h = "$Root\Users\thu"; $l = "$h\AppData\Local"; $r = "$h\AppData\Roaming"
Add-Type -Namespace CleanAll -Name Tuoi -MemberDefinition @'
[DllImport("kernel32.dll", CharSet = CharSet.Unicode, SetLastError = true)] static extern IntPtr CreateFileW(string p, uint a, uint s, IntPtr x, uint d, uint f, IntPtr t);
[DllImport("kernel32.dll", SetLastError = true)] static extern bool SetFileInformationByHandle(IntPtr h, int c, long[] b, uint n);
[DllImport("kernel32.dll")] static extern bool CloseHandle(IntPtr h);
// Đặt cả bốn mốc thời gian, gồm ChangeTime mà .NET không cho sửa.
public static void Dat(string p, long ft) {
  IntPtr h = CreateFileW(p, 0x100, 7, IntPtr.Zero, 3, 0x02000000, IntPtr.Zero);
  if (!SetFileInformationByHandle(h, 0, new long[] { ft, ft, ft, ft, 0 }, 40)) throw new System.ComponentModel.Win32Exception();
  CloseHandle(h);
}
'@
function Put($path, $kb, $days) {
  New-Item -ItemType Directory -Force (Split-Path $path) | Out-Null
  $f = [IO.File]::Create($path); $f.SetLength($kb * 1KB); $f.Close()
  [CleanAll.Tuoi]::Dat($path, (Get-Date).AddDays(-$days).ToFileTimeUtc())
}
1..40 | % { Put "$l\Temp\cu-$_\du-lieu.bin" (300 * $_) 12 }
Put "$l\Temp\dang-lam\ban-nhap.docx" 900 0
Put "$l\Temp\claude\phien\backup.db" 5000 90
Put "$l\Google\Chrome\User Data\Default\Cache\Cache_Data\f_01" 90000 2
Put "$l\Google\Chrome\User Data\Default\Login Data" 40 2
Put "$l\Google\Chrome\User Data\Profile 8\Code Cache\js\a" 30000 2
Put "$r\ZaloData\Cache\Cache_Data\x" 22000 3
Put "$r\ZaloData\Database\_production\tin-nhan.db" 48000 3
Put "$r\Cursor\CachedData\a\b.code" 31000 9
Put "$r\Cursor\User\globalStorage\state.vscdb" 20000 1
1..300 | % { Put ("$l\go-build\{0:x2}\{1:x8}-d" -f ($_ % 16), $_) 200 4 }
Put "$l\npm-cache\_cacache\content-v2\sha512\aa\bb\1" 66000 20
Put "$l\CrashDumps\app.exe.1.dmp" 41000 6
Put "$l\t3code-updater\installer.exe" 120000 9
Put "$l\D3DSCache\a\x.val" 8000 30
Put "$l\Programs\Zalo\Zalo-26.9.10\Zalo.exe" 55000 60
Put "$l\Programs\Zalo\Zalo-26.12.10\Zalo.exe" 72000 20
Put "$l\Programs\Zalo\Zalo-26.12.20\Zalo.exe" 71000 5
Put "$Root\Windows\Temp\setup.log" 7000 9
$t = "$h\Desktop\du-an-rust\target"
Put "$t\CACHEDIR.TAG" 1 30; Put "$t\.rustc_info.json" 1 30
'.fingerprint\a', 'build\b', 'deps\libx.rlib', 'incremental\c' | % { Put "$t\debug\$_" 40000 15 }
# Hai ổ khác: D có dự án cũ, dự án đang làm, bản build Rust; E có thư viện Steam và một bộ phim để xem ở trang Xem ổ đĩa.
$d = "$Root\Drives\D"; $e = "$Root\Drives\E"
foreach ($p in @(@("web-cu", 60, $true), @("web-dang-lam", 0, $true), @("web-khong-khoa", 60, $false))) {
  $w = "$d\code\$($p[0])"
  Put "$w\package.json" 2 $p[1]; Put "$w\src\main.js" 5 $p[1]; if ($p[2]) { Put "$w\package-lock.json" 90 $p[1] }
  1..30 | % { Put "$w\node_modules\goi-$_\index.js" 900 $p[1] }
}
Put "$d\code\cong-cu\target\CACHEDIR.TAG" 1 30; Put "$d\code\cong-cu\target\.rustc_info.json" 1 30
'.fingerprint\a', 'deps\liby.rlib', 'incremental\c' | % { Put "$d\code\cong-cu\target\debug\$_" 25000 15 }
Put "$e\SteamLibrary\steamapps\shadercache\570\fozpipelinesv6\a.foz" 64000 50
Put "$e\SteamLibrary\steamapps\shadercache\730\fozpipelinesv6\a.foz" 30000 1
570, 730 | % { [IO.File]::WriteAllText("$e\SteamLibrary\steamapps\appmanifest_$_.acf", "`"AppState`" {`n`t`"name`"`t`t`"$(@{570="Dota 2"; 730="Counter-Strike 2"}[$_])`"`n}") }
Put "$e\SteamLibrary\steamapps\common\Dota\game.vpk" 200000 50
Put "$e\Phim\phim-gia-dinh.mkv" 400000 200
Put "$t\debug\du-an.exe" 9000 15; Put "$t\testdata\mau.bin" 5000 40
# Cho trang Quét sâu: bộ cài nhiều phần, bản phát hành cũ, file trùng, bố cục target mới của Cargo.
function Fill($path, $kb, $days, $seed) {
  New-Item -ItemType Directory -Force (Split-Path $path) | Out-Null
  $b = [byte[]]::new($kb * 1KB); [Random]::new($seed).NextBytes($b); [IO.File]::WriteAllBytes($path, $b)
  [CleanAll.Tuoi]::Dat($path, (Get-Date).AddDays(-$days).ToFileTimeUtc())
}
Fill "$h\Downloads\TroChoiSetup.exe" 6000 90 1; 1..3 | % { Fill "$h\Downloads\TroChoiSetup-$_.bin" 9000 90 (10 + $_) }
'1.0.9', '1.0.10' | % { Fill "$d\code\web-cu\dist\App-Setup-$_.exe" 7000 60 $_.Length }
Fill "$h\Pictures\anh.raw" 5000 200 20; Fill "$h\Downloads\anh (1).raw" 5000 100 20; Fill "$d\luu\anh.raw" 5000 100 20
$m = "$d\code\cargo-moi\target"; Put "$m\CACHEDIR.TAG" 1 1; Put "$m\.rustc_info.json" 1 1; Put "$m\debug\.cargo-lock" 0 1
Put "$m\debug\build\goi\0123456789abcdef\out\lib.rlib" 30000 1; Put "$m\debug\cong-cu.exe" 9000 1
# Bản sao lưu: trong thư mục bắt đầu bằng dấu chấm, vừa tạo; cả thư mục, có bộ cài bên trong; hai bản cùng loại.
Fill "$h\.app-backups\app-home-20261227.tgz" 8000 1 30; Fill "$d\Backup\May cu\tai-lieu.dat" 9000 50 31; Fill "$d\Backup\May cu\OfficeSetup.exe" 6000 50 32
Fill "$d\Backup\shop-20260101.sql.gz" 6000 60 33; Fill "$d\Backup\shop-20260201.sql.gz" 6000 30 34
# Android: một máy ảo cũ kèm ảnh hệ điều hành của nó, và một ảnh không ai dùng.
$sdk = "$l\Android\Sdk\system-images"; $avd = "$h\.android\avd"
foreach ($i in 'android-30\google_apis\x86_64', 'android-33\google_apis\x86_64') { Put "$sdk\$i\system.img" 9000 40; Put "$sdk\$i\source.properties" 1 40 }
Put "$avd\Pixel_5.avd\userdata-qemu.img" 14000 40
function Text($path, $text) { [IO.File]::WriteAllText($path, $text); [CleanAll.Tuoi]::Dat($path, (Get-Date).AddDays(-40).ToFileTimeUtc()) }
Text "$avd\Pixel_5.ini" "path=$avd\Pixel_5.avd`ntarget=android-30`n"; Text "$avd\Pixel_5.avd\config.ini" "avd.ini.displayname=Pixel 5`nimage.sysdir.1=system-images\android-30\google_apis\x86_64\`n"
Get-ChildItem $Root -Recurse -Directory -Force | Sort-Object { $_.FullName.Length } -Descending | % {
  $n = (Get-ChildItem $_.FullName -Force | % LastWriteTime | Measure-Object -Maximum).Maximum
  if ($n) { [CleanAll.Tuoi]::Dat($_.FullName, $n.ToFileTimeUtc()) }
}
$Root
