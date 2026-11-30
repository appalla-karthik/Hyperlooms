# Operator-PC rehearsal only. Starts a real control plane and Windows agent on this host's private IP.
# Uses short-lived test certificates, never enables GPU reporting or remote execution.
[CmdletBinding()]
param(
    [Parameter(Mandatory = $true)] [string] $ControlPlaneJar,
    [Parameter(Mandatory = $true)] [string] $Agent,
    [Parameter(Mandatory = $true)] [string] $PkiHelper,
    [Parameter(Mandatory = $true)] [string] $OpenSsl,
    [Parameter(Mandatory = $true)] [string] $PrivateIp,
    [string] $PsqlPath,
    [string] $DatabaseHost = 'localhost',
    [string] $DatabaseUser = 'hyperlooms',
    [string] $DatabaseName = 'hyperlooms'
)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

function Resolve-NonemptyFile([string] $path) {
    $item = Get-Item -LiteralPath $path -ErrorAction Stop
    if ($item.PSIsContainer -or $item.Length -le 0) { throw "Expected a nonempty file: $path" }
    return $item.FullName
}

$jar = Resolve-NonemptyFile $ControlPlaneJar
$agentBinary = Resolve-NonemptyFile $Agent
$pki = Resolve-NonemptyFile $PkiHelper
$opensslBinary = Resolve-NonemptyFile $OpenSsl
$psqlBinary = if ($PsqlPath) { Resolve-NonemptyFile $PsqlPath } else { $null }
$java = (Get-Command java -ErrorAction Stop).Source
$address = $null
if (-not [Net.IPAddress]::TryParse($PrivateIp, [ref] $address) -or
    $address.AddressFamily -ne [Net.Sockets.AddressFamily]::InterNetwork -or
    -not (Get-NetIPAddress -AddressFamily IPv4 -ErrorAction Stop |
        Where-Object IPAddress -eq $PrivateIp)) {
    throw 'PrivateIp must be an IPv4 address assigned to this operator PC'
}
$octets = $address.GetAddressBytes()
if (-not ($octets[0] -eq 10 -or
    ($octets[0] -eq 172 -and $octets[1] -ge 16 -and $octets[1] -le 31) -or
    ($octets[0] -eq 192 -and $octets[1] -eq 168))) {
    throw 'PrivateIp must be an RFC1918 address, not public or loopback'
}
foreach ($port in @(8080, 9090, 19091)) {
    if (Get-NetTCPConnection -State Listen -LocalPort $port -ErrorAction SilentlyContinue) {
        throw "Port $port is already in use; this smoke will not disturb the existing process"
    }
}

$compose = Join-Path $PSScriptRoot '..\infrastructure\compose\compose.yaml'
function Invoke-DatabaseScalar([string] $sql) {
    if ($psqlBinary) {
        $result = & $psqlBinary -h $DatabaseHost -U $DatabaseUser -d $DatabaseName -Atq -c $sql 2>&1
    } else {
        $result = & docker compose -f $compose exec -T postgres psql -U $DatabaseUser -d $DatabaseName -Atq -c $sql 2>&1
    }
    if ($LASTEXITCODE -ne 0) { throw 'PostgreSQL query failed during LAN presence smoke' }
    return ($result -join '').Trim()
}
if ((Invoke-DatabaseScalar 'SELECT 1') -ne '1') {
    throw 'The operator PostgreSQL database is not ready'
}

$testRoot = Join-Path ([IO.Path]::GetFullPath($env:TEMP)) ('hyperlooms-lan-presence-' + [guid]::NewGuid().ToString('N'))
$originalEnvironment = @{}
$serverProcess = $null
$agentProcess = $null
$nodeId = $null
$cleanupFailed = $false
$passed = $false
$variables = @(
    'HYPERLOOMS_AGENT_GRPC_ENABLED', 'HYPERLOOMS_AGENT_GRPC_CERTIFICATE',
    'HYPERLOOMS_AGENT_GRPC_PRIVATE_KEY', 'HYPERLOOMS_AGENT_GRPC_CLIENT_CA',
    'HYPERLOOMS_CONTROL_PLANE_BIND_ADDRESS', 'HYPERLOOMS_SCHEDULER_ENABLED',
    'HYPERLOOMS_AGENT_EXECUTION_ENABLED', 'HYPERLOOMS_AGENT_WINDOWS_DIRECTML_EXECUTION_ENABLED',
    'HYPERLOOMS_AGENT_GRPC_ADDRESS', 'HYPERLOOMS_AGENT_NODE_ID',
    'HYPERLOOMS_AGENT_SERVER_CA', 'HYPERLOOMS_AGENT_CLIENT_CERT',
    'HYPERLOOMS_AGENT_CLIENT_KEY', 'HYPERLOOMS_AGENT_STATE_DIR',
    'HYPERLOOMS_AGENT_HEALTH_ADDRESS'
)
foreach ($name in $variables) {
    $originalEnvironment[$name] = [Environment]::GetEnvironmentVariable($name, 'Process')
}
New-Item -ItemType Directory -Path $testRoot -ErrorAction Stop | Out-Null
try {
    $issuer = Join-Path $testRoot 'issuer'
    & $pki bootstrap -dir $issuer -server-ip $PrivateIp | Out-Null
    if ($LASTEXITCODE -ne 0) { throw 'Could not create the temporary LAN issuer; use the current PKI helper build' }
    $owner = 'lan-presence-smoke:' + [guid]::NewGuid().ToString('N')
    $issued = & $java -jar $jar operator issue-invite $owner 10 2>&1
    if ($LASTEXITCODE -ne 0) { throw 'Could not issue a temporary provider invitation' }
    $token = [regex]::Match(($issued -join "`n"), '(?m)^INVITE_TOKEN=([A-Za-z0-9_-]{43})$')
    if (-not $token.Success) { throw 'Invitation token was not returned' }
    $shell = if ($PSVersionTable.PSEdition -eq 'Core') { 'pwsh' } else { 'powershell.exe' }
    $redeemed = $token.Groups[1].Value | & $shell -NoProfile -NonInteractive -File `
        (Join-Path $PSScriptRoot 'operator-pair-lan.ps1') -ControlPlaneJar $jar `
        -RedeemInvitation -TokenFromStdin
    if ($LASTEXITCODE -ne 0) { throw 'Could not redeem the temporary invitation' }
    $match = [regex]::Match(($redeemed -join "`n"), '(?m)^NODE_ID=([0-9a-f-]{36})$')
    if (-not $match.Success) { throw 'Redeemed node ID was not returned' }
    $nodeId = $match.Groups[1].Value

    $key = Join-Path $testRoot 'device.key'
    $csr = Join-Path $testRoot 'device.csr'
    & $opensslBinary ecparam -name prime256v1 -genkey -noout -out $key
    if ($LASTEXITCODE -ne 0) { throw 'Could not create the temporary device key' }
    & $opensslBinary req -new -key $key -out $csr -subj '/CN=provider' `
        -addext "subjectAltName=URI:urn:hyperlooms:provider:$nodeId"
    if ($LASTEXITCODE -ne 0) { throw 'Could not create the temporary device CSR' }
    & (Join-Path $PSScriptRoot 'operator-pair-lan.ps1') -ControlPlaneJar $jar `
        -NodeId $nodeId -PkiHelper $pki -CsrPath $csr -IssuerDirectory $issuer | Out-Null
    if ($LASTEXITCODE -ne 0) { throw 'Could not sign and bind the device certificate' }

    [Environment]::SetEnvironmentVariable('HYPERLOOMS_AGENT_GRPC_ENABLED', 'true', 'Process')
    [Environment]::SetEnvironmentVariable('HYPERLOOMS_AGENT_GRPC_CERTIFICATE', (Join-Path $issuer 'server.pem'), 'Process')
    [Environment]::SetEnvironmentVariable('HYPERLOOMS_AGENT_GRPC_PRIVATE_KEY', (Join-Path $issuer 'server.key'), 'Process')
    [Environment]::SetEnvironmentVariable('HYPERLOOMS_AGENT_GRPC_CLIENT_CA', (Join-Path $issuer 'ca.pem'), 'Process')
    [Environment]::SetEnvironmentVariable('HYPERLOOMS_CONTROL_PLANE_BIND_ADDRESS', '127.0.0.1', 'Process')
    [Environment]::SetEnvironmentVariable('HYPERLOOMS_SCHEDULER_ENABLED', 'false', 'Process')
    [Environment]::SetEnvironmentVariable('HYPERLOOMS_AGENT_EXECUTION_ENABLED', 'false', 'Process')
    [Environment]::SetEnvironmentVariable('HYPERLOOMS_AGENT_WINDOWS_DIRECTML_EXECUTION_ENABLED', 'false', 'Process')
    $serverProcess = Start-Process -FilePath $java -ArgumentList "-jar `"$jar`"" `
        -WindowStyle Hidden -RedirectStandardOutput (Join-Path $testRoot 'server.out') `
        -RedirectStandardError (Join-Path $testRoot 'server.err') -PassThru
    $healthy = $false
    for ($attempt = 0; $attempt -lt 90; $attempt++) {
        $serverProcess.Refresh()
        if ($serverProcess.HasExited) { throw 'Control plane exited before health became UP' }
        try {
            $health = Invoke-RestMethod 'http://127.0.0.1:8080/actuator/health' -TimeoutSec 2
            if ($health.status -eq 'UP') { $healthy = $true; break }
        } catch { }
        Start-Sleep -Seconds 1
    }
    if (-not $healthy) { throw 'Control plane did not become healthy in 90 seconds' }

    [Environment]::SetEnvironmentVariable('HYPERLOOMS_AGENT_GRPC_ADDRESS', "${PrivateIp}:9090", 'Process')
    [Environment]::SetEnvironmentVariable('HYPERLOOMS_AGENT_NODE_ID', $nodeId, 'Process')
    [Environment]::SetEnvironmentVariable('HYPERLOOMS_AGENT_SERVER_CA', (Join-Path $issuer 'ca.pem'), 'Process')
    [Environment]::SetEnvironmentVariable('HYPERLOOMS_AGENT_CLIENT_CERT', `
        (Join-Path (Join-Path (Join-Path $issuer 'providers') $nodeId) 'client.pem'), 'Process')
    [Environment]::SetEnvironmentVariable('HYPERLOOMS_AGENT_CLIENT_KEY', $key, 'Process')
    [Environment]::SetEnvironmentVariable('HYPERLOOMS_AGENT_STATE_DIR', (Join-Path $testRoot 'agent-state'), 'Process')
    [Environment]::SetEnvironmentVariable('HYPERLOOMS_AGENT_HEALTH_ADDRESS', '127.0.0.1:19091', 'Process')
    # The agent is on the same host only for this test. Give it an explicit environment
    # so it does not inherit the operator's database/S3 credentials or server key paths.
    $agentStart = New-Object System.Diagnostics.ProcessStartInfo
    $agentStart.FileName = $agentBinary
    $agentStart.UseShellExecute = $false
    $agentStart.CreateNoWindow = $true
    $agentStart.EnvironmentVariables.Clear()
    foreach ($name in @('SystemRoot', 'WINDIR', 'USERPROFILE', 'LOCALAPPDATA', 'TEMP', 'TMP', 'PATH',
            'HYPERLOOMS_AGENT_GRPC_ADDRESS', 'HYPERLOOMS_AGENT_NODE_ID',
            'HYPERLOOMS_AGENT_SERVER_CA', 'HYPERLOOMS_AGENT_CLIENT_CERT',
            'HYPERLOOMS_AGENT_CLIENT_KEY', 'HYPERLOOMS_AGENT_STATE_DIR',
            'HYPERLOOMS_AGENT_HEALTH_ADDRESS',
            'HYPERLOOMS_AGENT_EXECUTION_ENABLED',
            'HYPERLOOMS_AGENT_WINDOWS_DIRECTML_EXECUTION_ENABLED')) {
        $value = [Environment]::GetEnvironmentVariable($name, 'Process')
        if ($null -ne $value) { $agentStart.EnvironmentVariables[$name] = $value }
    }
    $agentProcess = [Diagnostics.Process]::Start($agentStart)
    $connected = $false
    for ($attempt = 0; $attempt -lt 50; $attempt++) {
        $agentProcess.Refresh()
        if ($agentProcess.HasExited) { throw 'Windows agent exited before connecting' }
        try {
            $status = Invoke-RestMethod 'http://127.0.0.1:19091/api/status' -TimeoutSec 2
            if ($status.connection -eq 'connected' -and $status.ready -and $status.lastHeartbeat) {
                $connected = $true
                break
            }
        } catch { }
        Start-Sleep -Seconds 1
    }
    if (-not $connected) { throw 'Windows agent did not complete mTLS hello and heartbeat' }
    $sql = "SELECT enrollment_state || '|' || availability_state || '|' || " +
        "CASE WHEN last_seen_at > now() - interval '90 seconds' THEN 'ONLINE' ELSE 'OFFLINE' END || '|' || " +
        "(SELECT COUNT(*) FROM provider_gpus WHERE node_id = '$nodeId') " +
        "FROM provider_nodes WHERE id = '$nodeId'"
    $record = Invoke-DatabaseScalar $sql
    if ($record -ne 'VERIFIED|OFFLINE|ONLINE|0') {
        throw 'Authenticated provider state did not match VERIFIED|OFFLINE|ONLINE|0'
    }
    $passed = $true
} finally {
    foreach ($process in @($agentProcess, $serverProcess)) {
        if ($null -ne $process) {
            $process.Refresh()
            if (-not $process.HasExited) {
                $process.Kill()
                [void]$process.WaitForExit(10000)
            }
        }
    }
    if ($nodeId) {
        [Environment]::SetEnvironmentVariable('HYPERLOOMS_AGENT_GRPC_ENABLED', 'false', 'Process')
        $revoked = & $java -jar $jar operator revoke-node $nodeId 2>&1
        if ($LASTEXITCODE -ne 0 -or ($revoked -join "`n") -notmatch 'REVOKED=true') {
            $cleanupFailed = $true
        }
    }
    foreach ($name in $variables) {
        [Environment]::SetEnvironmentVariable($name, $originalEnvironment[$name], 'Process')
    }
    $resolved = [IO.Path]::GetFullPath($testRoot)
    $tempBase = [IO.Path]::GetFullPath($env:TEMP).TrimEnd([IO.Path]::DirectorySeparatorChar) + [IO.Path]::DirectorySeparatorChar
    if (-not $resolved.StartsWith($tempBase, [StringComparison]::OrdinalIgnoreCase) -or
        -not (Split-Path -Leaf $resolved).StartsWith('hyperlooms-lan-presence-', [StringComparison]::Ordinal)) {
        throw 'Temporary cleanup path escaped the dedicated test directory'
    }
    Remove-Item -LiteralPath $resolved -Recurse -Force
    if ($cleanupFailed) { throw 'Temporary provider node revocation failed; inspect local PostgreSQL' }
}
if ($passed) {
    Write-Output 'LAN_PRESENCE_SMOKE_PASS: real Spring process, private-IP mTLS Windows agent, fresh PostgreSQL heartbeat, zero GPUs, execution off'
}
