# name: Last restart and uptime
# description: Shows when the PC last started, how long it has been up, and the latest restarts and shutdowns with who caused them
# run_as: system
# timeout: 120
$os = Get-CimInstance Win32_OperatingSystem
$boot = $os.LastBootUpTime
$up = (Get-Date) - $boot
"Last start: {0:yyyy-MM-dd HH:mm}  (up {1}d {2}h {3}m)" -f $boot, $up.Days, $up.Hours, $up.Minutes
""
"Latest restarts and shutdowns:"
Get-WinEvent -FilterHashtable @{ LogName = 'System'; Id = 1074, 6008, 41 } -MaxEvents 10 -ErrorAction SilentlyContinue | ForEach-Object {
    $what = switch ($_.Id) {
        1074 { "{0} by {1} ({2})" -f $_.Properties[4].Value, $_.Properties[6].Value, $_.Properties[0].Value }
        6008 { 'Unexpected shutdown' }
        41   { 'Restarted without a clean shutdown (power loss or crash)' }
    }
    "  {0:yyyy-MM-dd HH:mm}  {1}" -f $_.TimeCreated, $what
}
