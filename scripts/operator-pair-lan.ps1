# Operator-only, two-stage, one-node LAN rehearsal. Not a public enrollment service.
[CmdletBinding(DefaultParameterSetName = 'Activate')]
param(
    [Parameter(Mandatory = $true)] [string] $ControlPlaneJar,
    [Parameter(Mandatory = $true, ParameterSetName = 'Redeem')] [switch] $RedeemInvitation,
    [Parameter(ParameterSetName = 'Redeem')] [switch] $TokenFromStdin,
    [Parameter(Mandatory = $true, ParameterSetName = 'Activate')]
    [Parameter(Mandatory = $true, ParameterSetName = 'ActivateExisting')] [string] $NodeId,
    [Parameter(Mandatory = $true, ParameterSetName = 'Activate')]
    [Parameter(Mandatory = $true, ParameterSetName = 'ActivateExisting')] [string] $PkiHelper,
    [Parameter(Mandatory = $true, ParameterSetName = 'Activate')] [string] $ServerIp,
    [Parameter(Mandatory = $true, ParameterSetName = 'Activate')]
    [Parameter(Mandatory = $true, ParameterSetName = 'ActivateExisting')] [string] $CsrPath,
    [Parameter(Mandatory = $true, ParameterSetName = 'Activate')] [string] $BundleRoot,
    [Parameter(Mandatory = $true, ParameterSetName = 'ActivateExisting')] [string] $IssuerDirectory
)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

function Resolve-RegularFile([string] $value, [string] $label) {
    $item = Get-Item -LiteralPath $value -ErrorAction Stop
    if (-not $item.PSIsContainer -and $item.Length -gt 0) {
        return $item.FullName
    }
    throw "$label must be a nonempty regular file"
}

$jar = Resolve-RegularFile $ControlPlaneJar 'Control-plane JAR'
if (-not (Get-Command java -ErrorAction SilentlyContinue)) {
    throw 'Java 17+ is required on this trusted operator PC'
}

if ($PSCmdlet.ParameterSetName -eq 'Redeem') {
    if ($TokenFromStdin) {
        $token = [Console]::In.ReadLine()
    } else {
        $secureToken = Read-Host 'Paste the private invitation token' -AsSecureString
        $pointer = [Runtime.InteropServices.Marshal]::SecureStringToBSTR($secureToken)
        try {
            $token = [Runtime.InteropServices.Marshal]::PtrToStringBSTR($pointer)
        } finally {
            [Runtime.InteropServices.Marshal]::ZeroFreeBSTR($pointer)
        }
    }
    if ($token -cnotmatch '^[A-Za-z0-9_-]{43}$') {
        throw 'Invitation token format is invalid'
    }
    # The token is sent only on standard input; it never appears in process arguments.
    $redemption = $token | & java -jar $jar operator redeem-invite 2>&1
    $token = $null
    if ($LASTEXITCODE -ne 0) {
        throw 'Invitation redemption failed; check its expiry and the operator database connection'
    }
    $nodeMatches = [regex]::Matches(($redemption -join "`n"),
        '(?m)^NODE_ID=(?<id>[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12})$')
    if ($nodeMatches.Count -ne 1) {
        throw 'Operator command did not return exactly one pending node ID'
    }
    Write-Output "NODE_ID=$($nodeMatches[0].Groups['id'].Value)"
    Write-Output 'Give this node ID to the provider. Ask them to download the public CSR from their local console.'
    return
}

if ($NodeId -cnotmatch '^[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$') {
    throw 'NodeId must be the redeemed canonical node UUID'
}
$issuer = Resolve-RegularFile $PkiHelper 'LAN test-PKI helper'
$csr = Resolve-RegularFile $CsrPath 'Public device CSR'
if ($PSCmdlet.ParameterSetName -eq 'ActivateExisting') {
    if (-not [IO.Path]::IsPathRooted($IssuerDirectory)) {
        throw 'IssuerDirectory must be an absolute operator-only path'
    }
    $issuerItem = Get-Item -LiteralPath $IssuerDirectory -ErrorAction Stop
    if (-not $issuerItem.PSIsContainer) {
        throw 'IssuerDirectory must be an existing directory'
    }
    $root = $issuerItem.FullName
    $bundle = Join-Path (Join-Path $root 'providers') $NodeId
    if (Test-Path -LiteralPath $bundle) {
        throw 'This node already has a certificate bundle; review it before any retry'
    }
    & $issuer sign-client -dir $root -node-id $NodeId -csr $csr | Out-Null
    if ($LASTEXITCODE -ne 0) {
        throw 'LAN test client certificate signing failed'
    }
} else {
    if (-not [IO.Path]::IsPathRooted($BundleRoot)) {
        throw 'BundleRoot must be an absolute directory outside the repository'
    }
    $root = [IO.Path]::GetFullPath($BundleRoot)
    if ($root -eq [IO.Path]::GetPathRoot($root)) {
        throw 'BundleRoot cannot be a filesystem root'
    }
    $ancestor = $root
    while ($ancestor) {
        if (Test-Path -LiteralPath (Join-Path $ancestor '.git')) {
            throw 'BundleRoot cannot be inside a Git worktree'
        }
        $ancestor = [IO.Path]::GetDirectoryName($ancestor)
    }
    $parsedIp = $null
    if (-not [Net.IPAddress]::TryParse($ServerIp, [ref] $parsedIp)) {
        throw 'ServerIp must be a private or loopback IP address'
    }
    $bundle = Join-Path $root $NodeId
    if (Test-Path -LiteralPath $bundle) {
        throw "A LAN test bundle already exists for this node. Choose a different BundleRoot after reviewing the existing secret material."
    }
    & $issuer -dir $bundle -server-ip $ServerIp -node-id $NodeId -csr $csr | Out-Null
    if ($LASTEXITCODE -ne 0) {
        throw 'LAN test certificate issuance failed; inspect the CSR and bundle directory'
    }
}

$certificateRoot = if ($PSCmdlet.ParameterSetName -eq 'ActivateExisting') { $root } else { $bundle }
foreach ($name in @('ca.key', 'ca.pem', 'server.key', 'server.pem')) {
    [void](Resolve-RegularFile (Join-Path $certificateRoot $name) $name)
}
$clientCert = Resolve-RegularFile (Join-Path $bundle 'client.pem') 'client.pem'
$activationFile = Resolve-RegularFile (Join-Path $bundle 'provider-activation.json') 'provider-activation.json'

$previousCa = [Environment]::GetEnvironmentVariable('HYPERLOOMS_AGENT_GRPC_CLIENT_CA', 'Process')
try {
    [Environment]::SetEnvironmentVariable('HYPERLOOMS_AGENT_GRPC_CLIENT_CA', (Join-Path $certificateRoot 'ca.pem'), 'Process')
    $binding = & java -jar $jar operator bind-certificate $NodeId $clientCert 2>&1
    if ($LASTEXITCODE -ne 0 -or ($binding -join "`n") -notmatch [regex]::Escape("CERTIFICATE_BOUND=$NodeId")) {
        throw 'Certificate binding failed; keep the bundle private for operator recovery'
    }
} finally {
    [Environment]::SetEnvironmentVariable('HYPERLOOMS_AGENT_GRPC_CLIENT_CA', $previousCa, 'Process')
}

Write-Output "NODE_ID=$NodeId"
Write-Output "ACTIVATION_FILE=$activationFile"
Write-Output "SERVER_CERT=$(Join-Path $certificateRoot 'server.pem')"
Write-Output "SERVER_KEY=$(Join-Path $certificateRoot 'server.key')"
Write-Output "CLIENT_CA=$(Join-Path $certificateRoot 'ca.pem')"
Write-Output 'Keep ca.key and server.key on this operator PC. Transfer only the public activation file to the provider.'
if ($PSCmdlet.ParameterSetName -eq 'ActivateExisting') {
    Write-Output 'The running Java gRPC listener can retain its existing server certificate and CA; execution remains off.'
} else {
    Write-Output 'Configure the Java gRPC listener with these server files, then start it; execution remains off.'
}
