# name: Clean up temp files
# description: Empties temp folders, the Windows Update download cache and the recycle bin, and shows the space freed
# run_as: system
# timeout: 1800
# param: DAYS=2 Only delete temp files older than this many days
$ErrorActionPreference = 'SilentlyContinue'
$days = [int]$DAYS
$cutoff = (Get-Date).AddDays(-$days)
$drive = $env:SystemDrive.TrimEnd(':')
$before = (Get-PSDrive $drive).Free

$folders = @("$env:SystemRoot\Temp") + @(Get-ChildItem "$env:SystemDrive\Users" -Directory -Force |
    ForEach-Object { Join-Path $_.FullName 'AppData\Local\Temp' } | Where-Object { Test-Path $_ })
foreach ($f in $folders) {
    $n = 0
    Get-ChildItem -LiteralPath $f -Recurse -Force -File | Where-Object { $_.LastWriteTime -lt $cutoff } |
        ForEach-Object { Remove-Item -LiteralPath $_.FullName -Force; if (-not (Test-Path -LiteralPath $_.FullName)) { $n++ } }
    Get-ChildItem -LiteralPath $f -Recurse -Force -Directory | Sort-Object { $_.FullName.Length } -Descending |
        Where-Object { -not (Get-ChildItem -LiteralPath $_.FullName -Force) } | Remove-Item -Force
    "{0}: {1} files deleted" -f $f, $n
}

# Windows Update download cache (re-downloaded if needed)
Stop-Service wuauserv, bits -Force
Remove-Item "$env:SystemRoot\SoftwareDistribution\Download\*" -Recurse -Force
Start-Service wuauserv, bits
"Windows Update download cache emptied"

Clear-RecycleBin -Force -ErrorAction SilentlyContinue
"Recycle bin emptied"

$after = (Get-PSDrive $drive).Free
"Freed {0:N2} GB on {1}: ({2:N1} GB free now)" -f (($after - $before) / 1GB), $drive, ($after / 1GB)
