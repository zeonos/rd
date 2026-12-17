# name: Repair Windows files
# description: Runs DISM RestoreHealth and then System File Checker; takes 10 to 30 minutes
# run_as: system
# timeout: 3600
"DISM /RestoreHealth..."
$d = Start-Process dism.exe -ArgumentList '/Online', '/Cleanup-Image', '/RestoreHealth' -Wait -PassThru -NoNewWindow
"DISM exit code: $($d.ExitCode)"
"sfc /scannow..."
$out = & sfc.exe /scannow 2>&1 | ForEach-Object { ($_ -replace "`0", '').Trim() } | Where-Object { $_ -and $_ -notmatch '^Verification \d+% complete' }
$out
if ($d.ExitCode -ne 0) { exit 1 }
