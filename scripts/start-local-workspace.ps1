# Operator-PC private preview. Keeps REST, OIDC, PostgreSQL, and S3 on loopback.
# Managed LAN mode also starts a dedicated HTTPS pairing listener on port 9092.
[CmdletBinding()]
param(
    [switch] $Build,
    [switch] $NoBrowser,
    [switch] $PrivateDirectMlTest,
    [switch] $EnableScheduling,
    [string] $LanPrivateIp,
    [string] $PkiHelper,
    [string] $LanIssuerDirectory,
    [string] $GrpcServerCertificate,
    [string] $GrpcServerPrivateKey,
    [string] $GrpcClientCa
)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

$workspace = Split-Path -Parent $PSScriptRoot
$composeFile = Join-Path $workspace 'infrastructure/compose/compose.yaml'
$javaProject = Join-Path $workspace 'services/control-plane'
$webProject = Join-Path $workspace 'apps/web'
$jar = Join-Path $javaProject 'build/libs/hyperlooms-control-plane-0.1.0-SNAPSHOT.jar'
$buildId = Join-Path $webProject '.next/BUILD_ID'
$standaloneApp = Join-Path $webProject '.next/standalone/apps/web'
$standaloneServer = Join-Path $standaloneApp 'server.js'
$logs = Join-Path $workspace 'tmp/local-workspace'
$controlStamp = Join-Path $logs 'control-plane-source.sha256'
$webStamp = Join-Path $logs 'web-source.sha256'
$composeArgs = @('compose', '-f', $composeFile, '--profile', 'identity')
$controlProcess = $null
$webProcess = $null
$previousEnvironment = @{}

function Assert-Command([string] $name) {
    $found = Get-Command $name -ErrorAction SilentlyContinue
    if (-not $found) { throw "$name is required on the operator PC." }
    return $found.Source
}

function Assert-DockerEngine([string] $docker) {
    New-Item -ItemType Directory -Force -Path $logs | Out-Null
    $start = New-Object System.Diagnostics.ProcessStartInfo
    $start.FileName = $docker
    $start.Arguments = 'info --format {{.ServerVersion}}'
    $start.UseShellExecute = $false
    $start.CreateNoWindow = $true
    $start.RedirectStandardOutput = $true
    $start.RedirectStandardError = $true
    $probe = New-Object System.Diagnostics.Process
    $probe.StartInfo = $start
    $started = $false
    try {
        $started = $probe.Start()
        if (-not $started) { throw 'Could not start the Docker engine preflight.' }
        if (-not $probe.WaitForExit(15000)) {
            [IO.File]::WriteAllText((Join-Path $logs 'docker-preflight.err.log'),
                'Docker CLI timed out while contacting the local engine.')
            throw "Docker Desktop did not answer within 15 seconds. Check that its Linux engine is running, then retry. Diagnostic: $logs"
        }
        [IO.File]::WriteAllText((Join-Path $logs 'docker-preflight.out.log'), $probe.StandardOutput.ReadToEnd())
        [IO.File]::WriteAllText((Join-Path $logs 'docker-preflight.err.log'), $probe.StandardError.ReadToEnd())
        if ($probe.ExitCode -ne 0) {
            throw "Docker Desktop Linux engine is unavailable (exit $($probe.ExitCode)). Check Docker Desktop, then retry. Diagnostic: $logs"
        }
    } finally {
        if ($started -and -not $probe.HasExited) {
            $probe.Kill()
            $null = $probe.WaitForExit(5000)
        }
        $probe.Dispose()
    }
}

function Get-SourceFingerprint([string[]] $files, [string[]] $directories) {
    $paths = New-Object 'System.Collections.Generic.List[string]'
    foreach ($file in $files) {
        if (-not (Test-Path -LiteralPath $file -PathType Leaf)) {
            throw "Build input is missing: $file"
        }
        $paths.Add([IO.Path]::GetFullPath($file))
    }
    foreach ($directory in $directories) {
        if (-not (Test-Path -LiteralPath $directory -PathType Container)) {
            throw "Build input directory is missing: $directory"
        }
        foreach ($file in Get-ChildItem -LiteralPath $directory -Recurse -File) {
            $paths.Add($file.FullName)
        }
    }
    $entries = foreach ($path in ($paths | Sort-Object -Unique)) {
        $relative = $path.Substring($workspace.Length).TrimStart('\', '/')
        $relative + ':' + (Get-FileHash -LiteralPath $path -Algorithm SHA256).Hash
    }
    $sha = [Security.Cryptography.SHA256]::Create()
    try {
        $digest = $sha.ComputeHash([Text.Encoding]::UTF8.GetBytes(($entries -join "`n")))
        return [BitConverter]::ToString($digest).Replace('-', '').ToLowerInvariant()
    } finally { $sha.Dispose() }
}

function Test-BuildCurrent([string] $artifact, [string] $stamp, [string] $fingerprint) {
    return (Test-Path -LiteralPath $artifact -PathType Leaf) -and
        (Test-Path -LiteralPath $stamp -PathType Leaf) -and
        ((Get-Content -LiteralPath $stamp -Raw).Trim() -eq $fingerprint)
}

function Assert-PortFree([int] $port) {
    if (Get-NetTCPConnection -State Listen -LocalPort $port -ErrorAction SilentlyContinue) {
        throw "Port $port is already in use. Stop the existing service before starting another workspace."
    }
}

function Get-PublishedPort($service, [int] $target) {
    $mapping = @($service.ports | Where-Object { $_.target -eq $target })
    if ($mapping.Count -ne 1) { throw "Expected one Compose port mapping for $target." }
    return $mapping[0]
}

function Wait-Http([string] $url, [int] $attempts, $process) {
    for ($attempt = 0; $attempt -lt $attempts; $attempt++) {
        if ($process -and $process.HasExited) {
            throw "Service exited before becoming ready: $url (exit $($process.ExitCode)). Check $logs."
        }
        try {
            $response = Invoke-WebRequest -Uri $url -UseBasicParsing -TimeoutSec 4
            if ($response.StatusCode -eq 200) { return }
        } catch {
            # A service may refuse connections while it starts. The bounded loop reports failure.
        }
        Start-Sleep -Seconds 2
    }
    throw "Service did not become ready: $url. Check $logs."
}

function Set-ChildEnvironment([hashtable] $values) {
    foreach ($name in $values.Keys) {
        if (-not $previousEnvironment.ContainsKey($name)) {
            $previousEnvironment[$name] = [Environment]::GetEnvironmentVariable($name, 'Process')
        }
        [Environment]::SetEnvironmentVariable($name, [string] $values[$name], 'Process')
    }
}

function Stop-OwnedProcess($process) {
    if (-not $process) { return }
    $process.Refresh()
    if (-not $process.HasExited) {
        Stop-Process -Id $process.Id -Force -ErrorAction SilentlyContinue
        $null = $process.WaitForExit(5000)
    }
}

try {
    if ([Environment]::OSVersion.Platform -ne [PlatformID]::Win32NT) {
        throw 'This local workspace launcher currently supports the Windows operator PC only.'
    }
    if ($EnableScheduling -and -not $PrivateDirectMlTest) {
        throw '-EnableScheduling requires -PrivateDirectMlTest. Scheduling is off by default.'
    }
    $certificateArgs = @(@($GrpcServerCertificate, $GrpcServerPrivateKey, $GrpcClientCa) |
        Where-Object { -not [string]::IsNullOrWhiteSpace($_) })
    if ($LanPrivateIp -and $certificateArgs.Count -ne 0) {
        throw 'Use -LanPrivateIp or the three gRPC certificate paths, not both.'
    }
    if (-not $LanPrivateIp -and ($PkiHelper -or $LanIssuerDirectory)) {
        throw '-PkiHelper and -LanIssuerDirectory require -LanPrivateIp.'
    }
    if ($PrivateDirectMlTest -and -not $LanPrivateIp -and $certificateArgs.Count -ne 3) {
        throw '-PrivateDirectMlTest requires -LanPrivateIp or all three gRPC certificate paths. Never run the test lane without mTLS.'
    }
    if ($LanPrivateIp) {
        $address = $null
        if (-not [Net.IPAddress]::TryParse($LanPrivateIp, [ref] $address) -or
            $address.AddressFamily -ne [Net.Sockets.AddressFamily]::InterNetwork -or
            -not (Get-NetIPAddress -AddressFamily IPv4 -ErrorAction Stop |
                Where-Object IPAddress -eq $LanPrivateIp)) {
            throw '-LanPrivateIp must be an IPv4 address assigned to this operator PC.'
        }
        $octets = $address.GetAddressBytes()
        if (-not ($octets[0] -eq 10 -or
            ($octets[0] -eq 172 -and $octets[1] -ge 16 -and $octets[1] -le 31) -or
            ($octets[0] -eq 192 -and $octets[1] -eq 168))) {
            throw '-LanPrivateIp must be an RFC1918 address, not public or loopback.'
        }
        Assert-PortFree 9090
        Assert-PortFree 9092
        $helper = if ($PkiHelper) { $PkiHelper } else {
            Join-Path $workspace 'agents/provider/dist/hyperlooms-lan-test-pki-windows-amd64.exe'
        }
        if (-not [IO.Path]::IsPathRooted($helper) -or -not (Test-Path -LiteralPath $helper -PathType Leaf)) {
            throw 'The operator-only LAN test-PKI helper must be an existing absolute executable path.'
        }
        $issuerDirectory = if ($LanIssuerDirectory) { $LanIssuerDirectory } else {
            Join-Path $env:LOCALAPPDATA 'Hyperlooms/lan-test-issuer'
        }
        if (-not [IO.Path]::IsPathRooted($issuerDirectory)) {
            throw 'LAN issuer directory must be an absolute path outside this repository.'
        }
        if (Test-Path -LiteralPath $issuerDirectory) {
            if (-not (Test-Path -LiteralPath $issuerDirectory -PathType Container)) {
                throw 'LAN issuer path exists but is not a directory.'
            }
        } else {
            & $helper bootstrap -dir $issuerDirectory -server-ip $LanPrivateIp
            if ($LASTEXITCODE -ne 0) { throw 'Could not create the short-lived operator LAN test issuer.' }
        }
        $issuerInfo = & $helper verify-issuer -dir $issuerDirectory -server-ip $LanPrivateIp
        if ($LASTEXITCODE -ne 0) {
            throw 'LAN issuer is invalid, expired, or for a different IP. Use a new issuer directory; do not overwrite existing keys.'
        }
        if ($issuerInfo -notcontains 'PAIRING_PROTOCOL=HL1') {
            throw 'Update -PkiHelper to the matching Windows preview helper for one-code pairing.'
        }
        $GrpcServerCertificate = Join-Path $issuerDirectory 'server.pem'
        $GrpcServerPrivateKey = Join-Path $issuerDirectory 'server.key'
        $GrpcClientCa = Join-Path $issuerDirectory 'ca.pem'
        $certificateArgs = @($GrpcServerCertificate, $GrpcServerPrivateKey, $GrpcClientCa)
    }
    $docker = Assert-Command 'docker'
    Assert-DockerEngine $docker
    $java = Assert-Command 'java'
    $node = Assert-Command 'node'
    $nodeVersion = (& $node --version).TrimStart('v')
    if ([version] $nodeVersion -lt [version] '22.0') {
        throw "Node.js 22 or newer is required; found $nodeVersion."
    }
    if ($certificateArgs.Count -ne 0 -and $certificateArgs.Count -ne 3) {
        throw 'Provide all three gRPC certificate paths together, or none.'
    }
    $lanPresence = $certificateArgs.Count -eq 3
    if ($lanPresence) {
        foreach ($path in $certificateArgs) {
            if (-not [IO.Path]::IsPathRooted($path) -or -not (Test-Path -LiteralPath $path -PathType Leaf)) {
                throw "gRPC certificate paths must be absolute existing files: $path"
            }
        }
        Assert-PortFree 9090
    }
    Assert-PortFree 8080
    Assert-PortFree 3000

    $composeJson = & $docker @composeArgs config --format json
    if ($LASTEXITCODE -ne 0) { throw 'Docker Compose configuration is invalid.' }
    $compose = $composeJson | ConvertFrom-Json
    $dbPort = Get-PublishedPort $compose.services.postgres 5432
    $s3Port = Get-PublishedPort $compose.services.'object-storage' 9000
    $identityPort = Get-PublishedPort $compose.services.'identity-provider' 8080
    foreach ($mapping in @($dbPort, $s3Port, $identityPort)) {
        if ($mapping.host_ip -notin @('127.0.0.1', '::1')) {
            throw 'PostgreSQL, S3, and local identity must bind loopback for this private workspace.'
        }
    }
    $dbUser = [string] $compose.services.postgres.environment.POSTGRES_USER
    $dbPassword = [string] $compose.services.postgres.environment.POSTGRES_PASSWORD
    $dbName = [string] $compose.services.postgres.environment.POSTGRES_DB
    $s3User = [string] $compose.services.'object-storage'.environment.MINIO_ROOT_USER
    $s3Password = [string] $compose.services.'object-storage'.environment.MINIO_ROOT_PASSWORD
    $bucket = [string] $compose.services.'artifact-bootstrap'.environment.HYPERLOOMS_ARTIFACT_BUCKET
    if (@($dbUser, $dbPassword, $dbName, $s3User, $s3Password, $bucket) |
        Where-Object { [string]::IsNullOrWhiteSpace($_) }) {
        throw 'Compose database, S3, and bucket settings must not be empty.'
    }

    $keyBytes = New-Object byte[] 32
    $random = [Security.Cryptography.RandomNumberGenerator]::Create()
    try { $random.GetBytes($keyBytes) } finally { $random.Dispose() }
    $sessionKey = [Convert]::ToBase64String($keyBytes)
    $issuer = "http://localhost:$($identityPort.published)/realms/hyperlooms-dev"
    Set-ChildEnvironment @{
        COMPOSE_PROGRESS = 'quiet'
        HYPERLOOMS_DATABASE_URL = "jdbc:postgresql://127.0.0.1:$($dbPort.published)/$dbName"
        HYPERLOOMS_DATABASE_USER = $dbUser
        HYPERLOOMS_DATABASE_PASSWORD = $dbPassword
        HYPERLOOMS_S3_ENDPOINT = "http://127.0.0.1:$($s3Port.published)"
        HYPERLOOMS_S3_ACCESS_KEY = $s3User
        HYPERLOOMS_S3_SECRET_KEY = $s3Password
        HYPERLOOMS_S3_PATH_STYLE = 'true'
        HYPERLOOMS_S3_ALLOW_INSECURE_LOCAL = 'true'
        HYPERLOOMS_ARTIFACT_BUCKET = $bucket
        HYPERLOOMS_CONTROL_PLANE_PORT = '8080'
        HYPERLOOMS_CONTROL_PLANE_BIND_ADDRESS = '127.0.0.1'
        HYPERLOOMS_REQUESTER_API_ENABLED = 'true'
        HYPERLOOMS_REQUESTER_ISSUER_URI = $issuer
        HYPERLOOMS_REQUESTER_JWK_SET_URI = "$issuer/protocol/openid-connect/certs"
        HYPERLOOMS_REQUESTER_AUDIENCE = 'hyperlooms-api'
        HYPERLOOMS_REQUESTER_ALLOW_INSECURE_LOCAL_ISSUER = 'true'
        HYPERLOOMS_PROVIDER_ONBOARDING_ENABLED = 'true'
        HYPERLOOMS_LAN_PAIRING_ENABLED = $(if ($LanPrivateIp) { 'true' } else { 'false' })
        HYPERLOOMS_LAN_PAIRING_ADDRESS = $LanPrivateIp
        HYPERLOOMS_LAN_PAIRING_HELPER = $(if ($LanPrivateIp) { $helper } else { '' })
        HYPERLOOMS_AGENT_GRPC_ENABLED = $(if ($lanPresence) { 'true' } else { 'false' })
        HYPERLOOMS_AGENT_GRPC_PORT = '9090'
        HYPERLOOMS_AGENT_GRPC_CERTIFICATE = $(if ($lanPresence) { $GrpcServerCertificate } else { '' })
        HYPERLOOMS_AGENT_GRPC_PRIVATE_KEY = $(if ($lanPresence) { $GrpcServerPrivateKey } else { '' })
        HYPERLOOMS_AGENT_GRPC_CLIENT_CA = $(if ($lanPresence) { $GrpcClientCa } else { '' })
        HYPERLOOMS_AGENT_COMMAND_STAGING_ENABLED = $(if ($PrivateDirectMlTest) { 'true' } else { 'false' })
        HYPERLOOMS_AGENT_INPUT_READ_ENABLED = $(if ($PrivateDirectMlTest) { 'true' } else { 'false' })
        HYPERLOOMS_AGENT_EXECUTION_ENABLED = $(if ($PrivateDirectMlTest) { 'true' } else { 'false' })
        HYPERLOOMS_LEASE_EXPIRY_ENABLED = $(if ($PrivateDirectMlTest) { 'true' } else { 'false' })
        HYPERLOOMS_SCHEDULER_ENABLED = $(if ($EnableScheduling) { 'true' } else { 'false' })
        HYPERLOOMS_WINDOWS_DIRECTML_TEST_ENABLED = $(if ($PrivateDirectMlTest) { 'true' } else { 'false' })
        HYPERLOOMS_WEB_ORIGIN = 'http://localhost:3000'
        HYPERLOOMS_WEB_API_ORIGIN = 'http://127.0.0.1:8080'
        HYPERLOOMS_WEB_OIDC_ISSUER = $issuer
        HYPERLOOMS_WEB_OIDC_CLIENT_ID = 'hyperlooms-local-client'
        HYPERLOOMS_WEB_SESSION_KEY = $sessionKey
        HYPERLOOMS_WEB_ALLOW_INSECURE_LOCAL = 'true'
        PORT = '3000'
        HOSTNAME = '127.0.0.1'
    }

    New-Item -ItemType Directory -Force -Path $logs | Out-Null
    Write-Host 'Starting local PostgreSQL, S3, and identity services...'
    for ($attempt = 1; $attempt -le 2; $attempt++) {
        & $docker @composeArgs up -d --wait --wait-timeout 180 postgres object-storage identity-provider
        if ($LASTEXITCODE -eq 0) { break }
        if ($attempt -eq 2) { throw 'Local infrastructure did not become ready.' }
        Write-Host 'Docker port rebind was not ready; retrying once...'
        Start-Sleep -Seconds 3
    }
    & $docker @composeArgs run --rm artifact-bootstrap
    if ($LASTEXITCODE -ne 0) { throw 'Artifact bucket bootstrap failed.' }
    Wait-Http "$issuer/.well-known/openid-configuration" 60 $null

    $controlSource = Get-SourceFingerprint `
        @((Join-Path $javaProject 'build.gradle.kts'),
          (Join-Path $javaProject 'settings.gradle.kts'),
          (Join-Path $javaProject 'gradle.lockfile')) `
        @((Join-Path $javaProject 'src'))
    if ($Build -or -not (Test-BuildCurrent $jar $controlStamp $controlSource)) {
        Write-Host 'Building the control plane...'
        if (Test-Path -LiteralPath $controlStamp) { Remove-Item -LiteralPath $controlStamp }
        Push-Location $javaProject
        try {
            & (Join-Path $javaProject 'gradlew.bat') --no-daemon bootJar --console=plain
        } finally { Pop-Location }
        if ($LASTEXITCODE -ne 0) { throw 'Control-plane build failed.' }
        if (-not (Test-Path -LiteralPath $jar -PathType Leaf)) { throw 'Control-plane JAR is missing after build.' }
        [IO.File]::WriteAllText($controlStamp, $controlSource)
    }
    if (-not (Test-Path -LiteralPath (Join-Path $webProject 'node_modules/next/dist/bin/next') -PathType Leaf)) {
        throw 'Web dependencies are missing. Run pnpm install --frozen-lockfile at the repository root.'
    }
    $webSource = Get-SourceFingerprint `
        @((Join-Path $webProject 'package.json'),
          (Join-Path $webProject 'next.config.ts'),
          (Join-Path $webProject 'tsconfig.json'),
          (Join-Path $webProject 'postcss.config.mjs'),
          (Join-Path $workspace 'pnpm-lock.yaml')) `
        @((Join-Path $webProject 'src'), (Join-Path $webProject 'public'))
    if ($Build -or -not (Test-BuildCurrent $buildId $webStamp $webSource) -or
        -not (Test-Path -LiteralPath $standaloneServer -PathType Leaf)) {
        Write-Host 'Building the browser console...'
        if (Test-Path -LiteralPath $webStamp) { Remove-Item -LiteralPath $webStamp }
        $pnpm = Assert-Command 'pnpm'
        & $pnpm --dir $webProject build
        if ($LASTEXITCODE -ne 0) { throw 'Web build failed.' }
        if (-not (Test-Path -LiteralPath $buildId -PathType Leaf)) { throw 'Browser build ID is missing after build.' }
        if (-not (Test-Path -LiteralPath $standaloneServer -PathType Leaf)) { throw 'Standalone browser server is missing after build.' }
        [IO.File]::WriteAllText($webStamp, $webSource)
    }
    $staticSource = Join-Path $webProject '.next/static'
    $standaloneStatic = Join-Path $standaloneApp '.next/static'
    if (-not (Test-Path -LiteralPath $standaloneStatic -PathType Container)) {
        if (-not (Test-Path -LiteralPath $staticSource -PathType Container)) {
            throw 'Browser static assets are missing after build.'
        }
        Copy-Item -LiteralPath $staticSource -Destination (Join-Path $standaloneApp '.next') -Recurse
    }
    $publicSource = Join-Path $webProject 'public'
    $standalonePublic = Join-Path $standaloneApp 'public'
    if (-not (Test-Path -LiteralPath $standalonePublic -PathType Container)) {
        Copy-Item -LiteralPath $publicSource -Destination $standaloneApp -Recurse
    }

    $controlProcess = Start-Process -FilePath $java -ArgumentList @('-Dsun.net.httpserver.maxReqTime=15', '-Dsun.net.httpserver.maxRspTime=20', '-jar', ('"' + $jar + '"')) `
        -WorkingDirectory $javaProject -WindowStyle Hidden -PassThru `
        -RedirectStandardOutput (Join-Path $logs 'control-plane.out.log') `
        -RedirectStandardError (Join-Path $logs 'control-plane.err.log')
    Wait-Http 'http://127.0.0.1:8080/actuator/health' 60 $controlProcess
    $webProcess = Start-Process -FilePath $node -ArgumentList @(('"' + $standaloneServer + '"')) `
        -WorkingDirectory $standaloneApp -WindowStyle Hidden -PassThru `
        -RedirectStandardOutput (Join-Path $logs 'web.out.log') `
        -RedirectStandardError (Join-Path $logs 'web.err.log')
    Wait-Http 'http://127.0.0.1:3000/' 60 $webProcess

    Write-Host 'Hyperlooms local workspace is ready: http://localhost:3000/console'
    Write-Host 'Requester API: http://127.0.0.1:8080 (loopback only)'
    if ($lanPresence) {
        Write-Host 'Provider mTLS listener: port 9090. Permit only the trusted LAN in your firewall.'
        if ($LanPrivateIp) {
            Write-Host "Provider address: $($LanPrivateIp):9090 (server certificate SAN verified)"
            Write-Host "One-code pairing: $($LanPrivateIp):9092. Limit both ports to your trusted LAN."
            Write-Host "Operator-only test issuer: $issuerDirectory (short-lived; never transfer its keys)"
        }
    } else {
        Write-Host 'Provider mTLS listener is off. Pass the three certificate paths to enable LAN presence.'
    }
    if ($PrivateDirectMlTest) {
        Write-Warning 'PRIVATE DIRECTML TEST ONLY: the Windows provider runner is not sandboxed. Use one trusted laptop, an approved fixed recipe, and no untrusted users.'
        if ($EnableScheduling) {
            Write-Host 'Scheduler ON. Confirm recipe registration, GPU review, and a fresh authenticated provider before enabling the node.'
        } else {
            Write-Host 'Execution protocol ON; scheduler OFF for recipe registration and first GPU review.'
        }
    } else {
        Write-Host 'Scheduling and remote execution remain OFF.'
    }
    Write-Host 'Press Ctrl+C to stop the Java and web processes.'
    Write-Host 'Application builds match current source fingerprints. Pass -Build to force a rebuild.'
    Write-Host "Service logs: $logs"
    if (-not $NoBrowser) { Start-Process 'http://localhost:3000/console' | Out-Null }
    while ($true) {
        Start-Sleep -Seconds 2
        $controlProcess.Refresh()
        $webProcess.Refresh()
        if ($controlProcess.HasExited -or $webProcess.HasExited) {
            throw 'A workspace process exited. Check the local service logs.'
        }
    }
} finally {
    Stop-OwnedProcess $webProcess
    Stop-OwnedProcess $controlProcess
    foreach ($name in $previousEnvironment.Keys) {
        [Environment]::SetEnvironmentVariable($name, $previousEnvironment[$name], 'Process')
    }
    if ($webProcess -or $controlProcess) {
        Write-Host 'Workspace processes stopped. Docker infrastructure was left running for reuse.'
    }
}
