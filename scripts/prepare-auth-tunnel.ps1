# Creates a dedicated client key locally. Never logs the private key or changes the SSH server.
[CmdletBinding()]
param([Parameter(Mandatory)][string]$Server)

$ErrorActionPreference = 'Stop'
if ($Server -notmatch '^[a-zA-Z0-9][a-zA-Z0-9.-]*$') { throw 'Expected an SSH hostname or IPv4 address.' }
$sshDir = Join-Path $HOME '.ssh'
$knownHosts = Join-Path $sshDir 'known_hosts'
$matchesFound = @(ssh-keygen -F $Server -f $knownHosts |
    Where-Object { $_ -match '^\S+ ssh-ed25519 [A-Za-z0-9+/=]+' })
if ($matchesFound.Count -ne 1) {
    throw 'Expected one previously verified ED25519 host key. Check the host fingerprint with your hosting provider first.'
}

$key = Join-Path $sshDir 'hyperlooms-auth'
if (!(Test-Path -LiteralPath $key) -and !(Test-Path -LiteralPath "$key.pub")) {
    # Windows PowerShell 5.1 drops empty arguments without the extra quotes.
    $empty = if ($PSVersionTable.PSVersion -lt [version]'7.3' -or $PSNativeCommandArgumentPassing -eq 'Legacy') { '""' } else { '' }
    ssh-keygen -q -t ed25519 -C hyperlooms-auth -f $key -N $empty
    if ($LASTEXITCODE -ne 0) { throw 'Could not create the dedicated SSH key.' }
}
if (!(Test-Path -LiteralPath $key) -or !(Test-Path -LiteralPath "$key.pub")) {
    throw 'Incomplete key pair. Resolve the existing files before retrying.'
}

$publicKey = (Get-Content -LiteralPath "$key.pub" -Raw).Trim()
if ($publicKey -notmatch '^ssh-ed25519 [A-Za-z0-9+/=]+ hyperlooms-auth$') {
    throw 'Unexpected key format. Do not use an existing personal key.'
}
$line = 'restrict,port-forwarding,permitopen="127.0.0.1:3306",command="/bin/false" ' + $publicKey
$hostPin = ($matchesFound[0] -split ' ')[1..2] -join ' '
Write-Output 'Append this single PUBLIC line to the server ~/.ssh/authorized_keys once'
Write-Output $line
Write-Output ''
Write-Output "HL_SSH_HOST=$Server"
Write-Output "HL_SSH_HOST_KEY=$hostPin"
Write-Output 'Private key stays in ~/.ssh/hyperlooms-auth. Never send it in chat.'
