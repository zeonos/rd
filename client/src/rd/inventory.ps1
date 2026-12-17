[Console]::OutputEncoding = [System.Text.Encoding]::UTF8
$ErrorActionPreference = 'SilentlyContinue'
$ProgressPreference = 'SilentlyContinue'

$cs = Get-CimInstance Win32_ComputerSystem
$bios = Get-CimInstance Win32_BIOS
$os = Get-CimInstance Win32_OperatingSystem
$ubr = (Get-ItemProperty 'HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion').UBR

$disks = @(Get-CimInstance Win32_LogicalDisk -Filter 'DriveType=3' | ForEach-Object {
    [ordered]@{ name = $_.DeviceID; label = [string]$_.VolumeName; size = [int64]$_.Size; free = [int64]$_.FreeSpace }
})

$keys = 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\*',
        'HKLM:\SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall\*'
$software = @(Get-ItemProperty $keys |
    Where-Object { $_.DisplayName -and -not $_.SystemComponent -and -not $_.ParentKeyName } |
    ForEach-Object { [pscustomobject]@{ name = [string]$_.DisplayName; version = [string]$_.DisplayVersion; publisher = [string]$_.Publisher } } |
    Sort-Object name, version -Unique)

# Offline search: uses the result of Windows Update's last scan, no network.
$pending = -1
$lastUpdate = $null
try {
    $searcher = (New-Object -ComObject Microsoft.Update.Session).CreateUpdateSearcher()
    $searcher.Online = $false
    $pending = $searcher.Search('IsInstalled=0 and IsHidden=0').Updates.Count
    # newest successful install (ResultCode 2 = succeeded, 3 = with errors)
    $n = $searcher.GetTotalHistoryCount()
    if ($n -gt 0) {
        $lastUpdate = $searcher.QueryHistory(0, [Math]::Min($n, 200)) |
            Where-Object { $_.Operation -eq 1 -and ($_.ResultCode -eq 2 -or $_.ResultCode -eq 3) } |
            Sort-Object Date -Descending | Select-Object -First 1 -ExpandProperty Date
    }
} catch {}
$hotfix = Get-HotFix | Where-Object { $_.InstalledOn } | Sort-Object InstalledOn -Descending | Select-Object -First 1 -ExpandProperty InstalledOn
if ($hotfix -and (-not $lastUpdate -or $hotfix -gt $lastUpdate)) { $lastUpdate = $hotfix }

# Antivirus: Defender first, then whatever Security Center knows about
# (a third-party product turns Defender's real-time protection off).
$av = $null
$mp = Get-MpComputerStatus
if ($mp -and $mp.AMServiceEnabled -and $mp.RealTimeProtectionEnabled) {
    $av = [ordered]@{ name = 'Microsoft Defender'; enabled = $true; sig_age_days = [int]$mp.AntivirusSignatureAge }
}
if (-not $av) {
    $products = @(Get-CimInstance -Namespace root/SecurityCenter2 -ClassName AntiVirusProduct)
    foreach ($p in $products) {
        # productState bits 12-13: 1 = on; bits 4-5: 0 = signatures up to date
        $state = [int]$p.productState
        $on = (($state -shr 12) -band 3) -eq 1
        $old = (($state -shr 4) -band 3) -ne 0
        if ($on -or -not $av) {
            $av = [ordered]@{ name = [string]$p.displayName; enabled = $on; sig_age_days = $(if ($old) { 99 } else { 0 }) }
        }
        if ($on) { break }
    }
}
if (-not $av -and $mp) {
    $av = [ordered]@{ name = 'Microsoft Defender'; enabled = $false; sig_age_days = [int]$mp.AntivirusSignatureAge }
}

# Physical disks: Storage health, plus the drive's own SMART prediction.
$predict = @{}
Get-CimInstance -Namespace root/wmi -ClassName MSStorageDriver_FailurePredictStatus | ForEach-Object {
    $predict[[string]$_.InstanceName] = [bool]$_.PredictFailure
}
$anyPredict = [bool]($predict.Values | Where-Object { $_ })
$physical = @(Get-PhysicalDisk | ForEach-Object {
    [ordered]@{
        name   = [string]$_.FriendlyName
        media  = [string]$_.MediaType
        health = [string]$_.HealthStatus
        status = [string](@($_.OperationalStatus) -join ', ')
    }
})

$rebootPending = (Test-Path 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Component Based Servicing\RebootPending') -or
    (Test-Path 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\WindowsUpdate\Auto Update\RebootRequired') -or
    [bool](Get-ItemProperty 'HKLM:\SYSTEM\CurrentControlSet\Control\Session Manager').PendingFileRenameOperations

[ordered]@{
    manufacturer    = [string]$cs.Manufacturer
    model           = [string]$cs.Model
    serial          = [string]$bios.SerialNumber
    memory          = [int64]$cs.TotalPhysicalMemory
    os_caption      = [string]$os.Caption
    os_build        = if ($ubr) { "$($os.BuildNumber).$ubr" } else { [string]$os.BuildNumber }
    boot_time       = if ($os.LastBootUpTime) { $os.LastBootUpTime.ToUniversalTime().ToString('o') } else { '' }
    pending_updates = $pending
    reboot_pending  = $rebootPending
    last_update     = if ($lastUpdate) { ([datetime]$lastUpdate).ToUniversalTime().ToString('o') } else { '' }
    antivirus       = $av
    physical_disks  = $physical
    smart_failure   = $anyPredict
    disks           = $disks
    software        = $software
} | ConvertTo-Json -Depth 4 -Compress
