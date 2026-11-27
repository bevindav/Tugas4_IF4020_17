$ErrorActionPreference = 'Stop'

$psqlCommand = Get-Command psql -ErrorAction SilentlyContinue
$psqlPath = if ($psqlCommand) { $psqlCommand.Source }
if (-not $psqlPath) {
    $runningService = Get-Service -Name 'postgresql-x64-*' -ErrorAction SilentlyContinue | Where-Object Status -eq 'Running' | Select-Object -First 1
    if ($runningService -and $runningService.Name -match 'postgresql-x64-(\d+)') {
        $candidate = "C:\Program Files\PostgreSQL\$($Matches[1])\bin\psql.exe"
        if (Test-Path -LiteralPath $candidate) { $psqlPath = $candidate }
    }
}
if (-not $psqlPath) {
    throw 'psql.exe was not found. Install the PostgreSQL command-line tools or add the PostgreSQL bin directory to PATH.'
}

$adminUser = Read-Host 'PostgreSQL admin user [postgres]'
if (-not $adminUser) { $adminUser = 'postgres' }
$postgresPort = Read-Host 'PostgreSQL port [5433]'
if (-not $postgresPort) { $postgresPort = '5433' }
if ($postgresPort -notmatch '^\d{1,5}$' -or [int]$postgresPort -lt 1 -or [int]$postgresPort -gt 65535) {
    throw 'PostgreSQL port must be between 1 and 65535.'
}
$adminPasswordSecure = Read-Host 'PostgreSQL admin password' -AsSecureString
$adminPasswordPtr = [Runtime.InteropServices.Marshal]::SecureStringToBSTR($adminPasswordSecure)
$roleSql = $null
try {
    $env:PGPASSWORD = [Runtime.InteropServices.Marshal]::PtrToStringBSTR($adminPasswordPtr)
    & $psqlPath -h 127.0.0.1 -p $postgresPort -U $adminUser -d postgres -v ON_ERROR_STOP=1 -Atc 'SELECT 1' | Out-Null
    if ($LASTEXITCODE -ne 0) { throw 'Could not connect to PostgreSQL. Check that the service is running and credentials are correct.' }

    $randomBytes = New-Object byte[] 24
    $rng = [Security.Cryptography.RandomNumberGenerator]::Create()
    $rng.GetBytes($randomBytes)
    $rng.Dispose()
    $appPassword = ([BitConverter]::ToString($randomBytes)).Replace('-', '').ToLowerInvariant()
    $roleExists = (& $psqlPath -h 127.0.0.1 -p $postgresPort -U $adminUser -d postgres -Atc "SELECT 1 FROM pg_roles WHERE rolname = 'tugas4_app'") -join ''
    $roleSql = Join-Path $env:TEMP ([Guid]::NewGuid().ToString() + '.sql')
    if ($roleExists -eq '1') {
        [IO.File]::WriteAllText($roleSql, "ALTER ROLE tugas4_app WITH LOGIN PASSWORD '$appPassword';")
    } else {
        [IO.File]::WriteAllText($roleSql, "CREATE ROLE tugas4_app WITH LOGIN PASSWORD '$appPassword';")
    }
    & $psqlPath -h 127.0.0.1 -p $postgresPort -U $adminUser -d postgres -v ON_ERROR_STOP=1 -f $roleSql
    if ($LASTEXITCODE -ne 0) { throw 'Could not create or update the application role.' }

    $databaseExists = (& $psqlPath -h 127.0.0.1 -p $postgresPort -U $adminUser -d postgres -Atc "SELECT 1 FROM pg_database WHERE datname = 'tugas4'") -join ''
    if ($databaseExists -eq '1') {
        & $psqlPath -h 127.0.0.1 -p $postgresPort -U $adminUser -d postgres -v ON_ERROR_STOP=1 -c 'ALTER DATABASE tugas4 OWNER TO tugas4_app'
    } else {
        & $psqlPath -h 127.0.0.1 -p $postgresPort -U $adminUser -d postgres -v ON_ERROR_STOP=1 -c 'CREATE DATABASE tugas4 OWNER tugas4_app'
    }
    if ($LASTEXITCODE -ne 0) { throw 'Could not create or assign the application database.' }

    $repoRoot = Split-Path $PSScriptRoot -Parent
    $envFile = Join-Path $repoRoot '.env'
    $contents = "DATABASE_URL=postgres://tugas4_app:$appPassword@127.0.0.1:$postgresPort/tugas4?sslmode=disable`nCKKS_PROFILE=standard`n"
    [IO.File]::WriteAllText($envFile, $contents, [Text.UTF8Encoding]::new($false))
    Write-Output 'Setup complete. Start the server with: go run ./cmd/server'
} finally {
    Remove-Item Env:PGPASSWORD -ErrorAction SilentlyContinue
    if ($roleSql -and (Test-Path -LiteralPath $roleSql)) { Remove-Item -LiteralPath $roleSql -Force }
    [Runtime.InteropServices.Marshal]::ZeroFreeBSTR($adminPasswordPtr)
}
