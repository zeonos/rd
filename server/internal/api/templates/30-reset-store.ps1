# name: Reset Microsoft Store
# description: Clears the Store cache and registers the Store app again for the logged-on user (through a one-off scheduled task in their session)
# run_as: system
# timeout: 600
$ErrorActionPreference = 'Stop'
$user = (Get-CimInstance Win32_ComputerSystem).UserName
if (-not $user) { "Nobody is logged on. Log on and run it again."; exit 1 }
"Resetting the Store for $user"
$inner = @'
Get-Process WinStore.App, WindowsStore -ErrorAction SilentlyContinue | Stop-Process -Force
$cache = Join-Path $env:LOCALAPPDATA 'Packages\Microsoft.WindowsStore_8wekyb3d8bbwe\LocalCache'
if (Test-Path $cache) { Remove-Item "$cache\*" -Recurse -Force -ErrorAction SilentlyContinue }
$pkg = Get-AppxPackage Microsoft.WindowsStore
if ($pkg) { Add-AppxPackage -DisableDevelopmentMode -Register (Join-Path $pkg.InstallLocation 'AppXManifest.xml') }
'@
$enc = [Convert]::ToBase64String([Text.Encoding]::Unicode.GetBytes($inner))
$name = 'RD Store reset'
$action = New-ScheduledTaskAction -Execute 'powershell.exe' -Argument "-NoProfile -WindowStyle Hidden -EncodedCommand $enc"
$principal = New-ScheduledTaskPrincipal -UserId $user -LogonType Interactive -RunLevel Limited
Register-ScheduledTask -TaskName $name -Action $action -Principal $principal -Force | Out-Null
Start-ScheduledTask -TaskName $name
$deadline = (Get-Date).AddMinutes(5)
do { Start-Sleep -Seconds 2 } while ((Get-ScheduledTask -TaskName $name).State -eq 'Running' -and (Get-Date) -lt $deadline)
$result = (Get-ScheduledTaskInfo -TaskName $name).LastTaskResult
Unregister-ScheduledTask -TaskName $name -Confirm:$false
if ($result -eq 0) { "Store cache cleared and the Store registered again" } else { "The reset finished with code $result"; exit 1 }
