# name: Refresh network
# description: Flushes DNS, renews the IP address and tests the internet connection
# run_as: system
# timeout: 300
ipconfig /flushdns | Select-Object -Last 1
ipconfig /release | Out-Null
ipconfig /renew | Out-Null
"IP address renewed"
Get-NetIPConfiguration | Where-Object { $_.IPv4DefaultGateway } | ForEach-Object {
    "{0}: {1}, gateway {2}, DNS {3}" -f $_.InterfaceAlias, $_.IPv4Address.IPAddress, $_.IPv4DefaultGateway.NextHop, ($_.DNSServer.ServerAddresses -join ', ')
}
$t = Test-NetConnection -ComputerName 1.1.1.1 -Port 443 -WarningAction SilentlyContinue
"Internet (1.1.1.1:443): " + $(if ($t.TcpTestSucceeded) { 'OK' } else { 'no connection' })
try { [void][Net.Dns]::GetHostAddresses('www.microsoft.com'); "DNS: OK" } catch { "DNS: not working" }
