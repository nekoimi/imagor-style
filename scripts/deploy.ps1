param(
    [ValidateSet('init', 'up', 'update', 'stop', 'down', 'status', 'logs', 'credentials', 'backup', 'check', 'help')]
    [string]$Action = 'up'
)
$ErrorActionPreference = 'Stop'
$projectRoot = Split-Path -Parent $PSScriptRoot
Push-Location -LiteralPath $projectRoot
try {
    $deployEnvPath = if ($env:DEPLOY_ENV_FILE) { $env:DEPLOY_ENV_FILE } else { '.env.deploy' }
    function Initialize-Deployment {
        if (Test-Path -LiteralPath $deployEnvPath) {
            Write-Output "Keeping existing deployment settings: $deployEnvPath"
            return
        }
        $template = Get-Content -LiteralPath '.env.deploy.example' -Raw
        foreach ($key in @('JWT_SECRET', 'IMAGOR_SECRET')) {
            $bytes = New-Object byte[] 32
            $rng = [System.Security.Cryptography.RandomNumberGenerator]::Create()
            try { $rng.GetBytes($bytes) } finally { $rng.Dispose() }
            $secret = [BitConverter]::ToString($bytes).Replace('-', '').ToLowerInvariant()
            $template = [regex]::Replace($template, "(?m)^$key=\r?$", "$key=$secret")
        }
        # CreateNew prevents accidentally overwriting another deployment's secrets.
        $absoluteEnvPath = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($deployEnvPath)
        $stream = [System.IO.File]::Open($absoluteEnvPath, [System.IO.FileMode]::CreateNew)
        try {
            $content = [System.Text.Encoding]::UTF8.GetBytes($template.Replace("`r`n", "`n"))
            $stream.Write($content, 0, $content.Length)
        } finally { $stream.Dispose() }
        Write-Output "Created $deployEnvPath with random secrets. Edit ports/domain here before deployment."
    }
    function Invoke-Compose {
        & docker compose --env-file $deployEnvPath -f docker-compose.deploy.yml @args
        if ($LASTEXITCODE -ne 0) { throw "Docker Compose failed (exit $LASTEXITCODE)." }
    }
    function Backup-Deployment {
        New-Item -ItemType Directory -Path 'backups' -Force | Out-Null
        $stamp = [DateTime]::UtcNow.ToString('yyyyMMddTHHmmssZ') + '-' + [guid]::NewGuid().ToString('N').Substring(0, 8)
        $archive = "catalog-$stamp.tar.gz"
        $running = Invoke-Compose ps --status running -q app
        Invoke-Compose pull backup
        $backupUser = '0'
        $backupGroup = '0'
        if (Get-Command id -ErrorAction SilentlyContinue) {
            $backupUser = & id -u
            $backupGroup = & id -g
        }
        if ($running) { Invoke-Compose stop app }
        try {
            Invoke-Compose run --rm --no-deps -e "BACKUP_FILE=$archive" -e "BACKUP_UID=$backupUser" -e "BACKUP_GID=$backupGroup" backup
        } finally {
            if ($running) { Invoke-Compose start --wait --wait-timeout 90 app }
        }
        Copy-Item -LiteralPath $deployEnvPath -Destination "backups/settings-$stamp.env"
        Write-Output "Backup saved: backups/$archive and backups/settings-$stamp.env"
    }
    if ($Action -eq 'help') {
        Write-Output 'Usage: ./scripts/deploy.ps1 [init|up|update|stop|down|status|logs|credentials|backup|check]'
        return
    }
    if ($Action -in @('init', 'up')) { Initialize-Deployment }
    if ($Action -eq 'init') { return }
    if (-not (Get-Command docker -ErrorAction SilentlyContinue)) { throw 'Docker with Compose v2 is required. Install/start Docker, then retry.' }
    & docker compose version | Out-Null
    if ($LASTEXITCODE -ne 0) { throw 'Docker Compose v2 is required.' }
    if (-not (Test-Path -LiteralPath $deployEnvPath)) { throw 'Deployment settings missing. Run: ./scripts/deploy.ps1 init' }
    Invoke-Compose config --quiet
    switch ($Action) {
        'up' {
            Invoke-Compose up --build --detach --remove-orphans --wait --wait-timeout 180
            Write-Output 'Ready. Default console: http://localhost:8080/console/; images: http://localhost:8080/'
            Write-Output 'Use your configured ports/server address. View the initial login with: ./scripts/deploy.ps1 credentials'
        }
        'update' {
            Backup-Deployment
            Invoke-Compose pull imagor
            Invoke-Compose up --build --detach --remove-orphans --wait --wait-timeout 180
        }
        'stop' { Invoke-Compose stop }
        'down' { Invoke-Compose down }
        'status' { Invoke-Compose ps }
        'logs' { Invoke-Compose logs --follow --tail 100 }
        'credentials' {
            Invoke-Compose logs --no-color app | Select-String -Pattern '初始管理员账号:|初始管理员密码:' | ForEach-Object { $_.Line }
            Write-Output 'Credentials appear only on first initialization; existing accounts are preserved.'
        }
        'backup' { Backup-Deployment }
        'check' { Write-Output 'Deployment Compose configuration is valid.' }
    }
} finally { Pop-Location }
