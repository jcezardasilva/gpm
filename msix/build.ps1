<#
Builds the Microsoft Store package: bin\GPM-<version>.msix.

    msix\build.ps1 -Version 1.0.0         # the one to upload; needs msix\store.json filled in
    msix\build.ps1 -Version 1.0.0 -Dev    # test identity; add -Install to register it on this PC

makeappx and makepri come from the Windows SDK, or from the folder in -Tools.
The package is not signed: the Store does it, and -Install needs Windows'
developer mode instead.
#>
param(
    [Parameter(Mandatory)][ValidatePattern('^\d+\.\d+\.\d+$')][string]$Version,
    [switch]$Dev,
    [switch]$Install,
    [string]$Tools
)
$ErrorActionPreference = 'Stop'
$root = Split-Path $PSScriptRoot
if ($Install -and -not $Dev) { throw '-Install needs -Dev' }

function Invoke-Native([string]$exe, [string[]]$arguments) {
    & $exe @arguments | Out-Host
    if ($LASTEXITCODE) { throw "$exe failed ($LASTEXITCODE)" }
}

if (-not $Tools) {
    $Tools = Get-ChildItem "${env:ProgramFiles(x86)}\Windows Kits\10\bin\*\x64\makeappx.exe" -ErrorAction SilentlyContinue |
        Sort-Object { [version]$_.Directory.Parent.Name } | Select-Object -Last 1 -ExpandProperty DirectoryName
    if (-not $Tools) { throw 'Windows SDK not found. Install it or pass the folder of makeappx.exe in -Tools' }
}

$id = if ($Dev) {
    [pscustomobject]@{ name = 'GPM.Dev'; publisher = 'CN=GPM Dev'; publisherDisplayName = 'GPM Dev'; displayName = 'GPM (teste)' }
} else {
    Get-Content "$PSScriptRoot\store.json" -Raw -Encoding UTF8 | ConvertFrom-Json
}
foreach ($k in 'name', 'publisher', 'publisherDisplayName', 'displayName') {
    if (-not $id.$k) { throw "msix\store.json: fill in '$k' (Partner Center > Product identity)" }
}

# The Store refuses versions that start with 0 and keeps the 4th number for itself.
if (([version]$Version).Major -eq 0) { throw 'The Store does not accept versions that start with 0' }
$packageVersion = "$Version.0"

# -Install runs the app from this folder, so it has its own.
$out = "$root\bin\msix" + $(if ($Dev) { '-dev' })
if ($Install) { Get-AppxPackage $id.name | Remove-AppxPackage }
if (Test-Path $out) { Remove-Item $out -Recurse -Force }
New-Item -ItemType Directory "$out\Assets" -Force | Out-Null

Push-Location $root
try {
    Invoke-Native go @('build', '-trimpath', '-ldflags', "-H windowsgui -s -w -X main.version=$Version", '-o', "$out\gpm.exe", '.')
    Invoke-Native go @('build', '-trimpath', '-ldflags', "-s -w -X main.version=$Version", '-o', "$out\gpm-mcp.exe", './cmd/gpm-mcp')
} finally { Pop-Location }
Copy-Item "$PSScriptRoot\Assets\*.png" "$out\Assets"

$xml = Get-Content "$PSScriptRoot\AppxManifest.xml" -Raw -Encoding UTF8
$values = @{
    NAME = $id.name; PUBLISHER = $id.publisher; PUBLISHER_DISPLAY_NAME = $id.publisherDisplayName
    DISPLAY_NAME = $id.displayName; VERSION = $packageVersion
}
foreach ($k in $values.Keys) { $xml = $xml.Replace("{{$k}}", [Security.SecurityElement]::Escape($values[$k])) }
[IO.File]::WriteAllText("$out\AppxManifest.xml", $xml)

# resources.pri lets Windows pick the icon of the right size.
$config = "$root\bin\priconfig.xml"
Invoke-Native "$Tools\makepri.exe" @('createconfig', '/cf', $config, '/dq', 'pt-BR', '/o')
# A single file: separate ones per scale are only for bundles.
$pri = [xml](Get-Content $config -Raw)
$pri.resources.RemoveChild($pri.resources.packaging) | Out-Null
$pri.Save($config)
Invoke-Native "$Tools\makepri.exe" @('new', '/pr', $out, '/cf', $config, '/mn', "$out\AppxManifest.xml", '/of', "$out\resources.pri", '/o')
Remove-Item $config

$msix = "$root\bin\GPM-$Version$(if ($Dev) { '-dev' }).msix"
Invoke-Native "$Tools\makeappx.exe" @('pack', '/o', '/h', 'SHA256', '/d', $out, '/p', $msix)
Write-Host "Package: $msix ($packageVersion)"

if ($Install) {
    Add-AppxPackage -Register "$out\AppxManifest.xml"
    Get-AppxPackage $id.name | Select-Object Name, Version, PackageFamilyName | Format-List | Out-Host
}
