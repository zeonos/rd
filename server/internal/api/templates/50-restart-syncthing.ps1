# name: Restart Syncthing
# description: Restarts Syncthing (its Windows service, or the running program through its own API)
# run_as: system
# timeout: 300
$ErrorActionPreference = 'SilentlyContinue'
$svc = @(Get-CimInstance Win32_Service | Where-Object { $_.Name -match 'syncthing' -or $_.PathName -match 'syncthing' })
if ($svc) {
    foreach ($s in $svc) {
        Restart-Service -Name $s.Name -Force -ErrorAction Stop
        "Service '{0}' restarted: {1}" -f $s.Name, (Get-Service $s.Name).Status
    }
    exit 0
}
$procs = @(Get-CimInstance Win32_Process -Filter "Name='syncthing.exe'")
if (-not $procs) { "Syncthing is not running and has no service"; exit 1 }
# Ask Syncthing itself to restart: find its config for the API key and address.
$configs = @(Get-ChildItem -Path "$env:SystemDrive\Users\*\AppData\Local\Syncthing\config.xml", "$env:ProgramData\Syncthing\config.xml",
    "$env:SystemDrive\Users\*\AppData\Local\SyncTrayzor\syncthing\config.xml", "$env:SystemDrive\Users\*\AppData\Roaming\SyncTrayzor\syncthing\config.xml" -Force |
    Sort-Object LastWriteTimeUtc -Descending)
foreach ($c in $configs) {
    [xml]$x = Get-Content -LiteralPath $c.FullName -Raw
    $key = [string]$x.configuration.gui.apikey
    $addr = [string]$x.configuration.gui.address
    if (-not $key -or -not $addr) { continue }
    $scheme = if ($x.configuration.gui.tls -eq 'true') { 'https' } else { 'http' }
    $addr = $addr -replace '^0\.0\.0\.0', '127.0.0.1' -replace '^\[::\]', '127.0.0.1'
    try {
        Invoke-RestMethod -Method Post -Uri "${scheme}://$addr/rest/system/restart" -Headers @{ 'X-API-Key' = $key } -TimeoutSec 15 | Out-Null
        "Restart requested through the API ($($c.FullName))"
        exit 0
    } catch { "API at $addr did not answer: $($_.Exception.Message)" }
}
"Could not reach Syncthing's API; stopping the process instead (a tray app or scheduled task starts it again)"
$procs | ForEach-Object { Stop-Process -Id $_.ProcessId -Force }
