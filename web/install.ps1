$ErrorActionPreference = "Stop"

$Repo = "sahil-ramagiri/toss"
$Version = if ($env:TOSS_VERSION) { $env:TOSS_VERSION } else { "" }
$InstallDir = if ($env:TOSS_INSTALL_DIR) { $env:TOSS_INSTALL_DIR } else { Join-Path $env:LOCALAPPDATA "toss\bin" }

function Get-TossArch {
  try {
    $arch = [System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture.ToString().ToLowerInvariant()
    switch ($arch) {
      "x64"   { return "amd64" }
      "arm64" { return "arm64" }
    }
  } catch {}

  switch ($env:PROCESSOR_ARCHITECTURE.ToUpperInvariant()) {
    "AMD64" { return "amd64" }
    "ARM64" { return "arm64" }
    default { throw "Unsupported Windows architecture: $env:PROCESSOR_ARCHITECTURE" }
  }
}

$Arch = Get-TossArch
$Archive = "toss_windows_${Arch}.zip"
if ($Version) {
  $BaseUrl = "https://github.com/$Repo/releases/download/$Version"
} else {
  $BaseUrl = "https://github.com/$Repo/releases/latest/download"
}

$TmpDir = Join-Path ([System.IO.Path]::GetTempPath()) ("toss-install-" + [System.Guid]::NewGuid().ToString("N"))
New-Item -ItemType Directory -Force -Path $TmpDir | Out-Null

try {
  $ArchivePath = Join-Path $TmpDir $Archive
  $ChecksumsPath = Join-Path $TmpDir "checksums.txt"

  Write-Host "Downloading $Archive..."
  Invoke-WebRequest -Uri "$BaseUrl/$Archive" -OutFile $ArchivePath -UseBasicParsing

  try {
    Invoke-WebRequest -Uri "$BaseUrl/checksums.txt" -OutFile $ChecksumsPath -UseBasicParsing
    $Line = Get-Content $ChecksumsPath | Where-Object { $_ -match "\s+$([regex]::Escape($Archive))$" } | Select-Object -First 1
    if ($Line) {
      $Expected = ($Line -split "\s+")[0].ToLowerInvariant()
      $Actual = (Get-FileHash -Path $ArchivePath -Algorithm SHA256).Hash.ToLowerInvariant()
      if ($Actual -ne $Expected) {
        throw "Checksum mismatch for $Archive (expected $Expected, got $Actual)"
      }
    }
  } catch {
    if ($_.Exception.Message -like "Checksum mismatch*") { throw }
  }

  $ExtractDir = Join-Path $TmpDir "out"
  Expand-Archive -Path $ArchivePath -DestinationPath $ExtractDir -Force

  New-Item -ItemType Directory -Force -Path $InstallDir | Out-Null
  $TargetExe = Join-Path $InstallDir "toss.exe"
  Copy-Item -Path (Join-Path $ExtractDir "toss.exe") -Destination $TargetExe -Force

  $UserPath = [Environment]::GetEnvironmentVariable("Path", "User")
  $PathEntries = @()
  if ($UserPath) {
    $PathEntries = $UserPath -split ";" | Where-Object { $_ -ne "" }
  }
  if ($PathEntries -notcontains $InstallDir) {
    $NewUserPath = if ($UserPath) { "$UserPath;$InstallDir" } else { $InstallDir }
    [Environment]::SetEnvironmentVariable("Path", $NewUserPath, "User")
    $env:Path = "$env:Path;$InstallDir"
    Write-Host "Added $InstallDir to your user PATH."
  }

  Write-Host "Installed toss to $TargetExe"
  Write-Host ""
  Write-Host "Try it (open a new terminal if 'toss' is not found yet):"
  Write-Host "  toss --mode=pipe --share=stdout,stderr -- python"
} finally {
  Remove-Item -Recurse -Force -Path $TmpDir -ErrorAction SilentlyContinue
}
