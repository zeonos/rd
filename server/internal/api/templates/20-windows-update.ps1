# name: Install Windows updates
# description: Searches for, downloads and installs Windows updates; restarts afterwards only if you ask it to
# run_as: system
# timeout: 7200
# param: REBOOT=no yes = restart the PC if an update needs it
$ErrorActionPreference = 'Stop'
$session = New-Object -ComObject Microsoft.Update.Session
$searcher = $session.CreateUpdateSearcher()
"Searching for updates..."
$found = $searcher.Search("IsInstalled=0 and IsHidden=0 and Type='Software'").Updates
if ($found.Count -eq 0) { "No updates to install"; exit 0 }

$list = New-Object -ComObject Microsoft.Update.UpdateColl
foreach ($u in $found) {
    if (-not $u.EulaAccepted) { $u.AcceptEula() }
    [void]$list.Add($u)
    "  " + $u.Title
}
"Downloading $($list.Count) update(s)..."
$dl = $session.CreateUpdateDownloader()
$dl.Updates = $list
[void]$dl.Download()

$ready = New-Object -ComObject Microsoft.Update.UpdateColl
foreach ($u in $list) { if ($u.IsDownloaded) { [void]$ready.Add($u) } }
if ($ready.Count -eq 0) { "Nothing could be downloaded"; exit 1 }

"Installing $($ready.Count) update(s)..."
$inst = $session.CreateUpdateInstaller()
$inst.Updates = $ready
$res = $inst.Install()
$codes = @{ 0 = 'not started'; 1 = 'in progress'; 2 = 'installed'; 3 = 'installed with errors'; 4 = 'failed'; 5 = 'aborted' }
for ($i = 0; $i -lt $ready.Count; $i++) {
    "  {0}: {1}" -f $codes[[int]$res.GetUpdateResult($i).ResultCode], $ready.Item($i).Title
}
"Result: " + $codes[[int]$res.ResultCode]
if ($res.RebootRequired) {
    if ($REBOOT -eq 'yes') { "Restarting in 1 minute"; shutdown.exe /r /t 60 /c "Windows updates were installed (RD)" }
    else { "A restart is needed to finish" }
}
if ([int]$res.ResultCode -ge 4) { exit 1 }
