# Controlled operator pairing smoke against local PostgreSQL. Never run in a Git worktree secret directory.
param(
    [Parameter(Mandatory = $true)] [string] $ControlPlaneJar,
    [Parameter(Mandatory = $true)] [string] $PkiHelper,
    [Parameter(Mandatory = $true)] [string] $OpenSsl
)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'
$scriptPath = Join-Path $PSScriptRoot 'operator-pair-lan.ps1'
$testRoot = Join-Path ([IO.Path]::GetFullPath($env:TEMP)) ('hyperlooms-pair-smoke-' + [guid]::NewGuid().ToString('N'))
$nodeId = $null
$revokeFailed = $false
New-Item -ItemType Directory -Path $testRoot -ErrorAction Stop | Out-Null
try {
    $owner = 'pair-smoke-' + [guid]::NewGuid().ToString('N')
    $issued = & java -jar $ControlPlaneJar operator issue-invite $owner 10 2>&1
    if ($LASTEXITCODE -ne 0) { throw 'Could not issue a test invitation' }
    $tokenMatch = [regex]::Match(($issued -join "`n"), '(?m)^INVITE_TOKEN=([A-Za-z0-9_-]{43})$')
    if (-not $tokenMatch.Success) { throw 'Test invitation token was not returned' }

    $shell = if ($PSVersionTable.PSEdition -eq 'Core') { 'pwsh' } else { 'powershell.exe' }
    $redeemed = $tokenMatch.Groups[1].Value | & $shell -NoProfile -NonInteractive -File $scriptPath `
        -ControlPlaneJar $ControlPlaneJar -RedeemInvitation -TokenFromStdin
    if ($LASTEXITCODE -ne 0) { throw 'Operator redeem stage failed' }
    $nodeMatch = [regex]::Match(($redeemed -join "`n"), '(?m)^NODE_ID=([0-9a-f-]{36})$')
    if (-not $nodeMatch.Success) { throw 'Redeemed node ID was not returned' }
    $nodeId = $nodeMatch.Groups[1].Value

    $key = Join-Path $testRoot 'provider.key'
    $csr = Join-Path $testRoot 'provider.csr'
    & $OpenSsl ecparam -name prime256v1 -genkey -noout -out $key
    if ($LASTEXITCODE -ne 0) { throw 'Could not create test provider key' }
    & $OpenSsl req -new -key $key -out $csr -subj '/CN=provider' `
        -addext "subjectAltName=URI:urn:hyperlooms:provider:$nodeId"
    if ($LASTEXITCODE -ne 0) { throw 'Could not create test provider CSR' }

    $issuerDirectory = Join-Path $testRoot 'issuer'
    & $PkiHelper bootstrap -dir $issuerDirectory -server-ip '127.0.0.1' | Out-Null
    if ($LASTEXITCODE -ne 0) { throw 'Could not bootstrap persistent LAN test issuer' }
    $activated = & $scriptPath -ControlPlaneJar $ControlPlaneJar -NodeId $nodeId `
        -PkiHelper $PkiHelper -CsrPath $csr -IssuerDirectory $issuerDirectory
    $bundle = Join-Path (Join-Path $issuerDirectory 'providers') $nodeId
    $activationFile = Join-Path $bundle 'provider-activation.json'
    $activation = Get-Content -LiteralPath $activationFile -Raw | ConvertFrom-Json
    if ($activation.nodeId -ne $nodeId -or $activation.grpcAddress -ne '127.0.0.1:9090' -or
        ($activated -join "`n") -notmatch [regex]::Escape("NODE_ID=$nodeId") -or
        $activation.PSObject.Properties.Name -contains 'clientKeyPem') {
        throw 'Public activation bundle did not match the redeemed node'
    }
    Write-Output 'PAIR_LAN_SMOKE_PASS: stable LAN issuer, invitation redeemed, CSR signed, leaf bound, public activation generated'
} finally {
    if ($nodeId) {
        $revoked = & java -jar $ControlPlaneJar operator revoke-node $nodeId 2>&1
        if ($LASTEXITCODE -ne 0 -or ($revoked -join "`n") -notmatch 'REVOKED=true') {
            $revokeFailed = $true
        }
    }
    $resolved = [IO.Path]::GetFullPath($testRoot)
    $tempBase = [IO.Path]::GetFullPath($env:TEMP).TrimEnd([IO.Path]::DirectorySeparatorChar) + [IO.Path]::DirectorySeparatorChar
    if (-not $resolved.StartsWith($tempBase, [StringComparison]::OrdinalIgnoreCase) -or
        -not (Split-Path -Leaf $resolved).StartsWith('hyperlooms-pair-smoke-', [StringComparison]::Ordinal)) {
        throw 'Test cleanup target escaped the dedicated temporary directory'
    }
    Remove-Item -LiteralPath $resolved -Recurse -Force
    if ($revokeFailed) {
        throw 'Temporary test node revocation failed; inspect the local database'
    }
}
