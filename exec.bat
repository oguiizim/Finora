@echo off
setlocal
set "FINORA_LAUNCH_FILE=%~f0"
set "FINORA_ROOT=%~dp0"
powershell.exe -NoLogo -NoProfile -Command "$ErrorActionPreference='Stop'; try { $s=[IO.File]::ReadAllText($env:FINORA_LAUNCH_FILE); $m='# FINORA_'+'POWERSHELL'; $i=$s.IndexOf($m); if($i -lt 0){throw 'Inicializador invalido'}; & ([scriptblock]::Create($s.Substring($i+$m.Length))) } catch { Write-Host ('Erro ao iniciar: ' + $_.Exception.Message) -ForegroundColor Red; Read-Host 'Pressione Enter para fechar' | Out-Null; exit 1 }"
exit /b %errorlevel%
# FINORA_POWERSHELL
$ErrorActionPreference = 'Stop'

$root = [IO.Path]::GetFullPath($env:FINORA_ROOT)
$backend = Join-Path $root 'back'
$frontend = Join-Path $root 'front'
$backendProcess = $null
$frontendProcess = $null
$backendPort = if ($env:FINORA_BACKEND_PORT) { [int]$env:FINORA_BACKEND_PORT } else { 8080 }
$frontendPort = if ($env:FINORA_FRONTEND_PORT) { [int]$env:FINORA_FRONTEND_PORT } else { 3000 }
$backendUrl = "http://localhost:$backendPort"
$frontendUrl = "http://localhost:$frontendPort"
$logDir = Join-Path ([IO.Path]::GetTempPath()) ('finora-' + [Guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $logDir | Out-Null

function Test-PortAvailable([int]$Port) {
    $listener = [System.Net.Sockets.TcpListener]::new([System.Net.IPAddress]::Loopback, $Port)
    try { $listener.Start(); return $true } catch { return $false } finally { $listener.Stop() }
}

function Wait-ForUrl([string]$Url, $Process, [string]$Name) {
    $deadline = [DateTime]::UtcNow.AddSeconds(120)
    while ([DateTime]::UtcNow -lt $deadline) {
        if ($Process.HasExited) { throw "$Name encerrou antes de iniciar. Consulte os logs em $logDir." }
        try {
            $response = Invoke-WebRequest -UseBasicParsing -Uri $Url -TimeoutSec 2
            if ($response.StatusCode -eq 200) { return }
        } catch { }
        Start-Sleep -Seconds 1
    }
    throw "$Name nao respondeu a tempo. Consulte os logs em $logDir."
}

function Stop-StartedProcess($Process) {
    if ($null -ne $Process -and -not $Process.HasExited) {
        # The PID belongs to the process object created in this launch; /T
        # also stops the Go/Vite child processes started by that process.
        try {
            & "$env:SystemRoot\System32\taskkill.exe" /PID $Process.Id /T /F 2>$null | Out-Null
            if ($LASTEXITCODE -ne 0) { Write-Warning "Nao foi possivel encerrar o processo $($Process.Id)." }
        } catch {
            Write-Warning "Nao foi possivel encerrar o processo $($Process.Id)."
        }
    }
}

try {
    Write-Host 'Iniciando Finora em modo local...' -ForegroundColor Cyan
    $go = Get-Command go -CommandType Application -ErrorAction Stop | Select-Object -First 1
    $bun = Get-Command bun -CommandType Application -ErrorAction Stop | Select-Object -First 1
    foreach ($port in @($backendPort, $frontendPort)) {
        if (-not (Test-PortAvailable $port)) { throw "A porta $port ja esta em uso. Encerre o servico que a utiliza e tente novamente." }
    }

    Write-Host 'Verificando dependencias do frontend...'
    Push-Location $frontend
    try {
        & $bun.Source install --frozen-lockfile
        if ($LASTEXITCODE -ne 0) { throw 'Nao foi possivel instalar as dependencias do frontend.' }
    } finally { Pop-Location }

    # Do not migrate a configured cloud database when starting a local preview.
    $env:USE_CLOUD = 'false'
    $env:PORT = [string]$backendPort
    $env:VITE_API_URL = "$backendUrl/api"
    $env:FRONTEND_ORIGINS = $frontendUrl
    if (-not $env:JWT_SECRET -and -not (Test-Path -LiteralPath (Join-Path $backend '.env'))) {
        $bytes = New-Object byte[] 32
        [System.Security.Cryptography.RandomNumberGenerator]::Create().GetBytes($bytes)
        $env:JWT_SECRET = [Convert]::ToBase64String($bytes)
        Write-Host 'Usando uma chave temporaria para esta sessao local.'
    }

    Write-Host 'Atualizando o banco local...'
    Push-Location $backend
    try {
        & $go.Source run ./cmd/migrate
        if ($LASTEXITCODE -ne 0) { throw 'Nao foi possivel aplicar as migrations no banco local.' }
    } finally { Pop-Location }

    Write-Host 'Iniciando backend...'
    $backendProcess = Start-Process -FilePath $go.Source -ArgumentList @('run', '.') -WorkingDirectory $backend -WindowStyle Hidden -PassThru -RedirectStandardOutput (Join-Path $logDir 'backend.out.log') -RedirectStandardError (Join-Path $logDir 'backend.err.log')
    Wait-ForUrl "$backendUrl/api/health" $backendProcess 'Backend'

    Write-Host 'Iniciando frontend...'
    $frontendProcess = Start-Process -FilePath $bun.Source -ArgumentList @('run', 'dev', '--', '--port', [string]$frontendPort, '--strictPort', '--force') -WorkingDirectory $frontend -WindowStyle Hidden -PassThru -RedirectStandardOutput (Join-Path $logDir 'frontend.out.log') -RedirectStandardError (Join-Path $logDir 'frontend.err.log')
    Wait-ForUrl "$frontendUrl/" $frontendProcess 'Frontend'

    Write-Host "Finora disponivel em $frontendUrl" -ForegroundColor Green
    Write-Host "Logs: $logDir"
    if ($env:FINORA_NO_BROWSER -ne '1') { Start-Process $frontendUrl }
    if ($env:FINORA_TEST_MODE -ne '1') {
        Write-Host 'Mantenha esta janela aberta. Pressione Enter para encerrar o sistema.'
        Read-Host | Out-Null
    }
} catch {
    Write-Host ("Falha: " + $_.Exception.Message) -ForegroundColor Red
    Write-Host "Logs: $logDir"
    if ($env:FINORA_TEST_MODE -eq '1') { exit 1 }
    Read-Host 'Pressione Enter para fechar' | Out-Null
} finally {
    Stop-StartedProcess $frontendProcess
    Stop-StartedProcess $backendProcess
}

