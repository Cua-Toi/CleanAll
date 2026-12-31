# Kiểm tra rồi đóng gói CleanAll thành bin\CleanAll.exe.
#   -Fast     bỏ qua kiểm tra
#   -Version  số phiên bản, mặc định lấy trong internal\service\app.go
#   -HomeUrl  địa chỉ kho mã; bỏ trống thì ứng dụng ẩn liên kết tải bản mới
param([switch]$Fast, [string]$Version, [string]$HomeUrl = $env:CLEANALL_HOME)
$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot
$env:GOCACHE = "$PSScriptRoot\.cache\go-build"
$env:CGO_ENABLED = '0'
if (-not $Version) { $Version = (Select-String -Path internal\service\*.go -Pattern 'Version\s*=\s*"([\d.]+)"').Matches[0].Groups[1].Value }
if ($Version -notmatch '^\d+\.\d+\.\d+$') { throw "Phiên bản phải có dạng 1.2.3: $Version" }
function Step($name, [scriptblock]$do) { & $do; if ($LASTEXITCODE) { throw "$name lỗi ($LASTEXITCODE)" } }

Push-Location frontend
try {
  if (-not (Test-Path node_modules)) { Step 'npm ci' { npm ci --no-audit --no-fund --cache "$PSScriptRoot\.cache\npm" } }
  Step 'vite' { npm run -s build }
} finally { Pop-Location }

"#define VER_NUM $($Version -replace '\.', ','),0`n#define VER_STR `"$Version`"" | Set-Content -Encoding ascii build\version.h
Push-Location build
try { Step 'windres' { windres app.rc -O coff -o ..\rsrc_windows_amd64.syso } } finally { Pop-Location }
if (-not $Fast) {
  # Các kiểm tra độc lập nên chạy cùng lúc; lỗi ở đâu thì in nguyên văn ở đó.
  $checks = @{ 'go vet' = 'go vet ./...'; 'go test' = 'go test ./...'; 'svelte-check' = 'npm run -s check --prefix frontend'; 'vitest' = 'npm run -s test --prefix frontend' }
  $bad = $checks.GetEnumerator() | ForEach-Object -Parallel {
    Set-Location $using:PSScriptRoot
    $out = & cmd /c "$($_.Value) 2>&1"
    if ($LASTEXITCODE) { "--- $($_.Key) lỗi"; $out }
  }
  if ($bad) { $bad; throw 'Kiểm tra không đạt, chưa đóng gói.' }
}
Step 'go build' { go build -tags production -trimpath -ldflags "-s -w -H windowsgui -X cleanall/internal/service.Version=$Version -X cleanall/internal/service.Home=$HomeUrl" -o bin\CleanAll.exe . }
Get-Item bin\CleanAll.exe | Select-Object FullName, @{ n = 'MB'; e = { [math]::Round($_.Length / 1MB, 1) } }
