# Builds Fasty for Windows: tests, executable, and (optionally) the installer and portable zip.
#   .\build.ps1                       test + build dist\fasty.exe
#   .\build.ps1 -Installer -Zip       also build dist\installer\Fasty-Setup-<ver>-x64.exe and the zip
#   .\build.ps1 -SelfTest             also run the in-app self-test (opens a window for ~30 s)
param(
  [string]$Version = "1.6.0",
  [switch]$Installer,
  [switch]$Zip,
  [switch]$SelfTest
)
$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot
$env:CGO_ENABLED = "0"   # pure Go: no C compiler or Windows SDK needed

Write-Host "== go vet / go test"
go vet ./...
go test ./...

Write-Host "== resources (icon + manifest)"
# rsrc turns assets\fasty.ico and assets\fasty.manifest into a .syso that `go build` links in.
$rsrc = (Get-Command rsrc -ErrorAction SilentlyContinue).Source
if (-not $rsrc) { go install github.com/akavel/rsrc@latest; $rsrc = Join-Path (go env GOPATH) "bin\rsrc.exe" }
& $rsrc -manifest assets\fasty.manifest -ico assets\fasty.ico -arch amd64 -o rsrc_windows_amd64.syso

Write-Host "== build dist\fasty.exe"
New-Item -ItemType Directory -Force dist | Out-Null
go build -trimpath -ldflags "-s -w -H windowsgui" -o dist\fasty.exe .
"{0:N1} MB" -f ((Get-Item dist\fasty.exe).Length / 1MB)


Write-Host "== speech engine (whisper.cpp, MIT, pinned)"
# Voice search runs the open Whisper model on this PC. The engine is the official whisper.cpp Windows
# build; the download is checked against a pinned SHA-256 and only the files Fasty uses are kept.
$wTag = "b5907"
$wSha = "ecca07b277d943e9b9f4712856a144b857271a6b333104e511e1988e80db582b"
$wDir = "dist\whisper"
if (-not (Test-Path "$wDir\whisper-server.exe")) {
  New-Item -ItemType Directory -Force dist\cache | Out-Null
  $wZip = "dist\cache\whisper-bin-x64-$wTag.zip"
  if (-not (Test-Path $wZip)) { Invoke-WebRequest -UseBasicParsing "https://github.com/ggml-org/whisper.cpp/releases/download/$wTag/whisper-bin-x64.zip" -OutFile $wZip }
  if ((Get-FileHash $wZip -Algorithm SHA256).Hash.ToLower() -ne $wSha) { Remove-Item $wZip; throw "whisper.cpp download does not match its pinned checksum" }
  Expand-Archive $wZip "dist\cache\whisper-$wTag" -Force
  New-Item -ItemType Directory -Force $wDir | Out-Null
  $src = Get-ChildItem "dist\cache\whisper-$wTag" -Recurse -Filter whisper-server.exe | Select-Object -First 1
  Get-ChildItem $src.DirectoryName -Filter *.dll | Where-Object { $_.Name -match '^(whisper|ggml)' } | Copy-Item -Destination $wDir
  Copy-Item $src.FullName $wDir
  $lic = (Invoke-WebRequest -UseBasicParsing "https://raw.githubusercontent.com/ggml-org/whisper.cpp/$wTag/LICENSE").Content
  if ($lic -notmatch "MIT License") { throw "unexpected whisper.cpp license text" }
  Set-Content "$wDir\LICENSE-whisper.cpp.txt" $lic -Encoding utf8
}

# The default English model ships inside the installer so voice search works at once, offline.
$mFile = "ggml-base.en-q5_1.bin"
$mSha = "4baf70dd0d7c4247ba2b81fafd9c01005ac77c2f9ef064e00dcf195d0e2fdd2f"
$mPath = "$wDir\models\$mFile"
if (-not (Test-Path $mPath)) {
  New-Item -ItemType Directory -Force "$wDir\models" | Out-Null
  $mCache = "dist\cache\$mFile"
  if (-not (Test-Path $mCache)) { Invoke-WebRequest -UseBasicParsing "https://huggingface.co/ggerganov/whisper.cpp/resolve/main/$mFile" -OutFile $mCache }
  if ((Get-FileHash $mCache -Algorithm SHA256).Hash.ToLower() -ne $mSha) { Remove-Item $mCache; throw "speech model does not match its pinned checksum" }
  Copy-Item $mCache $mPath
}
"{0} files in dist\whisper" -f (Get-ChildItem $wDir -Recurse -File).Count
if ($SelfTest) {
  Write-Host "== self-test"
  $p = Start-Process dist\fasty.exe -ArgumentList "--selftest" -PassThru
  if (-not $p.WaitForExit(180000)) { $p.Kill(); throw "self-test timed out" }
  if ($p.ExitCode -ne 0) { throw "self-test failed (exit $($p.ExitCode)); see fasty.log in %TEMP%\fasty-selftest-*" }
  Write-Host "self-test passed"
}

if ($Installer) {
  Write-Host "== installer"
  $iscc = (Get-Command ISCC.exe -ErrorAction SilentlyContinue).Source
  if (-not $iscc) { $iscc = @("$env:LOCALAPPDATA\Programs\Inno Setup 6\ISCC.exe", "${env:ProgramFiles(x86)}\Inno Setup 6\ISCC.exe") | Where-Object { Test-Path $_ } | Select-Object -First 1 }
  if (-not $iscc) { throw "Inno Setup 6 not found. Install it with: winget install JRSoftware.InnoSetup" }
  & $iscc /Q "/DAppVersion=$Version" installer\fasty.iss
}

if ($Zip) {
  Write-Host "== portable zip"
  $stage = "dist\zip\Fasty-$Version-x64"
  Remove-Item $stage -Recurse -Force -ErrorAction SilentlyContinue
  New-Item -ItemType Directory -Force $stage | Out-Null
  Copy-Item dist\fasty.exe, assets\fasty.ico $stage
  Copy-Item dist\whisper "$stage\whisper" -Recurse
  Copy-Item ..\LICENSE "$stage\LICENSE.txt"
  Compress-Archive -Path "$stage\*" -DestinationPath "dist\Fasty-$Version-x64-portable.zip" -Force
}
Write-Host "done"
