# Builds Zenmark's signed MSIX bundle (specs/packaging/windows, phase 3), on Windows with the Windows SDK
# (makeappx, signtool), as the release workflow's windows job does:
#
#   dist/Zenmark-<v>.msixbundle     x64 and arm64 packages: Zenmark.exe, zenmd.exe (App Execution Alias), Open with .md
#   dist/Zenmark.appinstaller       the App Installer file (install and updates)
#   dist/SHA256SUMS-windows         their checksums
#
# Signing: with WINDOWS_CERT_PFX_BASE64 and WINDOWS_CERT_PASSWORD set (a code-signing certificate, .pfx, base64),
# zenmd.exe, Zenmark.exe and the bundle are signed and timestamped. -RequireSigned (tags) stops when they are
# missing: an unsigned build is never published. WINDOWS_PUBLISHER is the certificate's subject, exactly.
#
# Usage: pwsh build/windows/installer/package.ps1 [-RequireSigned]
param([switch]$RequireSigned)

$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
$root = (Resolve-Path "$PSScriptRoot/../../..").Path
Set-Location $root
$version = (Get-Content VERSION -Raw).Trim()
$dist = Join-Path $root 'dist'
$work = Join-Path $root 'bin/msix'
Remove-Item -Recurse -Force $work -ErrorAction SilentlyContinue
New-Item -ItemType Directory -Force -Path $dist, "$work/bundle" | Out-Null

function Invoke-Checked([string]$exe, [string[]]$argv) {
  & $exe @argv
  if ($LASTEXITCODE -ne 0) { throw "$exe failed ($LASTEXITCODE)" }
}

# The newest Windows SDK's tools for this machine.
function Find-SdkTool([string]$name) {
  $kits = 'C:\Program Files (x86)\Windows Kits\10\bin'
  $hostArch = if ($env:PROCESSOR_ARCHITECTURE -eq 'ARM64') { 'arm64' } else { 'x64' }
  $tool = Get-ChildItem -Path $kits -Filter $name -Recurse -ErrorAction SilentlyContinue |
    Where-Object { $_.Directory.Name -eq $hostArch } | Sort-Object FullName -Descending | Select-Object -First 1
  if (-not $tool) { throw "$name not found: install the Windows SDK" }
  $tool.FullName
}
$makeappx = Find-SdkTool 'makeappx.exe'
$signtool = Find-SdkTool 'signtool.exe'

# Signing inputs. The certificate goes to a temporary file that is removed at the end, whatever happens.
$publisher = $env:WINDOWS_PUBLISHER
$signing = [bool]($env:WINDOWS_CERT_PFX_BASE64 -and $env:WINDOWS_CERT_PASSWORD -and $publisher)
if (-not $signing) {
  if ($RequireSigned) { throw 'Missing signing inputs: WINDOWS_CERT_PFX_BASE64, WINDOWS_CERT_PASSWORD and WINDOWS_PUBLISHER (docs/wiki/DISTRIBUTION.md, Windows)' }
  Write-Warning 'Not signed: a test build only. Windows installs it only after its certificate is trusted.'
  if (-not $publisher) { $publisher = 'CN=Zenmark Test' }
}
$pfx = Join-Path ([IO.Path]::GetTempPath()) ("zen-" + [guid]::NewGuid() + ".pfx")
function Sign([string[]]$files) {
  if (-not $signing) { return }
  Invoke-Checked $signtool (@('sign', '/fd', 'SHA256', '/f', $pfx, '/p', $env:WINDOWS_CERT_PASSWORD,
      '/tr', 'http://timestamp.digicert.com', '/td', 'SHA256') + $files)
  Invoke-Checked $signtool (@('verify', '/pa') + $files)
}

try {
  if ($signing) { [IO.File]::WriteAllBytes($pfx, [Convert]::FromBase64String($env:WINDOWS_CERT_PFX_BASE64)) }
  $ldflags = "-X github.com/zenmark-org/zenmd/internal/cli.Version=$version"

  foreach ($a in @(@{ msix = 'x64'; go = 'amd64' }, @{ msix = 'arm64'; go = 'arm64' })) {
    $layout = Join-Path $work $a.msix
    New-Item -ItemType Directory -Force -Path $layout | Out-Null
    Invoke-Checked 'wails3' @('task', 'windows:build', "ARCH=$($a.go)", "OUTPUT=$layout/Zenmark.exe")
    $env:GOOS = 'windows'; $env:GOARCH = $a.go; $env:CGO_ENABLED = '0'
    try { Invoke-Checked 'go' @('build', '-trimpath', '-ldflags', "-s -w $ldflags", '-o', "$layout/zenmd.exe", './cmd/zenmd') }
    finally { Remove-Item Env:GOOS, Env:GOARCH, Env:CGO_ENABLED }
    Invoke-Checked 'go' @('run', './build/windows/installer/gen', 'manifest', '-arch', $a.msix, '-publisher', $publisher, '-out', $layout)
    Sign @("$layout/Zenmark.exe", "$layout/zenmd.exe")
    Invoke-Checked $makeappx @('pack', '/o', '/d', $layout, '/p', "$work/bundle/Zenmark-$version-$($a.msix).msix")
  }

  $bundle = Join-Path $dist "Zenmark-$version.msixbundle"
  Invoke-Checked $makeappx @('bundle', '/o', '/bv', "$version.0", '/d', "$work/bundle", '/p', $bundle)
  Sign @($bundle)
  Invoke-Checked 'go' @('run', './build/windows/installer/gen', 'appinstaller', '-publisher', $publisher, '-out', "$dist/Zenmark.appinstaller")

  $sums = Get-ChildItem $dist -Include 'Zenmark-*.msixbundle', 'Zenmark.appinstaller' -Recurse |
    ForEach-Object { "{0}  {1}" -f (Get-FileHash $_.FullName -Algorithm SHA256).Hash.ToLower(), $_.Name }
  # LF line endings, like SHA256SUMS of the command line.
  [IO.File]::WriteAllText("$dist/SHA256SUMS-windows", (($sums -join "`n") + "`n"))
  Get-Content "$dist/SHA256SUMS-windows"
}
finally {
  Remove-Item -Force $pfx -ErrorAction SilentlyContinue
}
