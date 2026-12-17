# name: Reset game launchers
# description: Closes Steam, Epic Games, EA app, Battle.net and Ubisoft Connect and clears their web and download caches (logins and games are kept)
# run_as: system
# timeout: 900
# param: LAUNCHER=all all, or one of: steam, epic, ea, battlenet, ubisoft
$ErrorActionPreference = 'SilentlyContinue'
$which = $LAUNCHER.ToLower()
$users = @(Get-ChildItem "$env:SystemDrive\Users" -Directory -Force | Select-Object -ExpandProperty FullName)
function Clear-Paths($label, $procs, $paths) {
    Get-Process -Name $procs -ErrorAction SilentlyContinue | Stop-Process -Force
    Start-Sleep -Seconds 2
    $n = 0
    foreach ($p in $paths) {
        foreach ($i in @(Get-Item -Path $p -Force -ErrorAction SilentlyContinue)) { Remove-Item -LiteralPath $i.FullName -Recurse -Force; $n++ }
    }
    "{0}: closed, {1} cache folder(s) cleared" -f $label, $n
}
$steam = (Get-ItemProperty 'HKLM:\SOFTWARE\WOW6432Node\Valve\Steam').InstallPath
if (-not $steam) { $steam = "${env:ProgramFiles(x86)}\Steam" }
if ($which -in 'all', 'steam') {
    Clear-Paths 'Steam' @('steam', 'steamwebhelper', 'steamservice') @("$steam\appcache\httpcache", "$steam\appcache\librarycache", "$steam\depotcache",
        ($users | ForEach-Object { "$_\AppData\Local\Steam\htmlcache" }))
}
if ($which -in 'all', 'epic') {
    Clear-Paths 'Epic Games' @('EpicGamesLauncher', 'EpicWebHelper') ($users | ForEach-Object { "$_\AppData\Local\EpicGamesLauncher\Saved\webcache*" })
}
if ($which -in 'all', 'ea') {
    Clear-Paths 'EA app' @('EADesktop', 'EABackgroundService', 'EALocalHostSvc') (@("$env:ProgramData\EA Desktop\cache") +
        ($users | ForEach-Object { "$_\AppData\Local\Electronic Arts\EA Desktop\CEF"; "$_\AppData\Roaming\EA Desktop\cache" }))
}
if ($which -in 'all', 'battlenet') {
    Clear-Paths 'Battle.net' @('Battle.net', 'Agent') (@("$env:ProgramData\Battle.net\Agent\data\cache", "$env:ProgramData\Blizzard Entertainment\Battle.net\Cache") +
        ($users | ForEach-Object { "$_\AppData\Local\Battle.net\Cache"; "$_\AppData\Local\Battle.net\BrowserCache" }))
}
if ($which -in 'all', 'ubisoft') {
    Clear-Paths 'Ubisoft Connect' @('upc', 'UbisoftConnect', 'UplayWebCore') @("${env:ProgramFiles(x86)}\Ubisoft\Ubisoft Game Launcher\cache\http",
        "${env:ProgramFiles(x86)}\Ubisoft\Ubisoft Game Launcher\cache\ownership")
}
"Done. The launchers start again when a user opens them."
