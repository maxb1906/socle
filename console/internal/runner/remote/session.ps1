# Géomètre - session distante d'une cible (PowerShell Remoting / WinRM).
#
# Lancé par la console : un processus powershell.exe par cible. Le script
# lit des commandes JSON sur l'entrée standard, une par ligne, et répond par
# des lignes « @@G <json> » sur la sortie standard ; les événements NDJSON
# des outils sont relayés tels quels, préfixés par « @@T ».
#
# Aucune activation de WinRM, aucun service, aucune remédiation : préflight,
# copie des exécutables dans un dossier de travail fixe, exécution de
# « <outil> suite run », rapatriement, nettoyage. Pas de CredSSP. Les
# identifiants explicites éventuels arrivent par l'entrée standard et ne
# sont jamais écrits.
#
# Compatible Windows PowerShell 5.1.

param(
    [Parameter(Mandatory = $true)][string]$Computer,
    [Parameter(Mandatory = $true)][string]$RunId,
    [string]$RemoteRoot = 'C:\ProgramData\Geometre',
    [switch]$AllowNTLM,
    [switch]$HttpsOnly,
    [switch]$KeepRemote,
    [int]$ConnectTimeoutSec = 5
)

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
[Console]::OutputEncoding = New-Object System.Text.UTF8Encoding($false)
[Console]::InputEncoding = New-Object System.Text.UTF8Encoding($false)

$script:Session = $null
$script:Cred = $null
$script:RunDir = Join-Path $RemoteRoot ('run-' + $RunId)

# Trace de diagnostic sur la sortie d'erreur (conservée par la console dans
# geometre-data/travail/session-<cible>.log) : étapes et durées, jamais de secret.
function Trace([string]$msg) {
    [Console]::Error.WriteLine((Get-Date).ToUniversalTime().ToString('HH:mm:ss.fff') + ' ' + $msg)
    [Console]::Error.Flush()
}

function Send([string]$op, $data) {
    if ($null -eq $data) { $data = @{} }
    $data['op'] = $op
    $json = ConvertTo-Json -InputObject $data -Compress -Depth 6
    [Console]::Out.WriteLine('@@G ' + $json)
    [Console]::Out.Flush()
}

function Fail([string]$op, [string]$key, [string]$detail) {
    Send $op @{ ok = $false; key = $key; detail = $detail }
}

function Test-Port([string]$hostName, [int]$port) {
    $client = New-Object System.Net.Sockets.TcpClient
    try {
        $ar = $client.BeginConnect($hostName, $port, $null, $null)
        if (-not $ar.AsyncWaitHandle.WaitOne($ConnectTimeoutSec * 1000, $false)) { return $false }
        $client.EndConnect($ar)
        return $true
    } catch {
        return $false
    } finally {
        $client.Close()
    }
}

function New-TargetSession([bool]$ssl) {
    $auth = 'Kerberos'
    if ($AllowNTLM) { $auth = 'Negotiate' }
    $opt = New-PSSessionOption -OpenTimeout 20000 -OperationTimeout 0 -NoMachineProfile
    $p = @{ ComputerName = $Computer; Authentication = $auth; SessionOption = $opt; ErrorAction = 'Stop' }
    if ($ssl) { $p['UseSSL'] = $true; $p['Port'] = 5986 } else { $p['Port'] = 5985 }
    if ($null -ne $script:Cred) { $p['Credential'] = $script:Cred }
    return New-PSSession @p
}

function Invoke-Preflight {
    $checks = New-Object System.Collections.ArrayList
    $r = @{ host = $Computer; checks = $checks; ok = $false }
    # 1. Résolution du nom.
    try {
        $addr = [System.Net.Dns]::GetHostAddresses($Computer) | Select-Object -First 1
        $r['address'] = $addr.IPAddressToString
        [void]$checks.Add(@{ id = 'resolve'; ok = $true; key = 'preflight.resolve.ok'; detail = $r['address'] })
    } catch {
        [void]$checks.Add(@{ id = 'resolve'; ok = $false; key = 'preflight.resolve.fail'; detail = $_.Exception.Message })
        Send 'preflight' $r
        return
    }
    # 2. Port WinRM (HTTPS préféré).
    $https = Test-Port $Computer 5986
    $http = $false
    if (-not $https) { $http = Test-Port $Computer 5985 }
    if ($https) {
        [void]$checks.Add(@{ id = 'port'; ok = $true; key = 'preflight.port.https' })
    } elseif ($http -and -not $HttpsOnly) {
        [void]$checks.Add(@{ id = 'port'; ok = $true; warn = $true; key = 'preflight.port.http' })
    } elseif ($http) {
        [void]$checks.Add(@{ id = 'port'; ok = $false; key = 'preflight.port.https_only' })
        Send 'preflight' $r
        return
    } else {
        [void]$checks.Add(@{ id = 'port'; ok = $false; key = 'preflight.port.closed' })
        Send 'preflight' $r
        return
    }
    # 3. Authentification (Kerberos de la session courante, ou identifiants explicites).
    #    HTTPS d'abord ; si la session HTTPS échoue (certificat non approuvé…)
    #    et que HTTP répond, repli sur HTTP (sauf https_only), signalé.
    $useSSL = $https
    try {
        try {
            $script:Session = New-TargetSession $useSSL
        } catch {
            if (-not ($useSSL -and -not $HttpsOnly -and (Test-Port $Computer 5985))) { throw }
            $httpsError = $_.Exception.Message
            $useSSL = $false
            $script:Session = New-TargetSession $false
            [void]$checks.Add(@{ id = 'https'; ok = $true; warn = $true; key = 'preflight.auth.https_fallback'; detail = $httpsError })
        }
        $r['transport'] = $(if ($useSSL) { 'https' } else { 'http' })
        $r['auth'] = $(if ($AllowNTLM) { 'negotiate' } else { 'kerberos' })
        [void]$checks.Add(@{ id = 'auth'; ok = $true; key = 'preflight.auth.ok'; detail = ($r['auth'] + ', ' + $r['transport']) })
    } catch {
        $msg = $_.Exception.Message
        $key = 'preflight.auth.fail'
        if ($msg -match 'Access is denied|Accès refusé|0x80070005') { $key = 'preflight.auth.denied' }
        elseif ($msg -match 'Kerberos|0x8009030e|0x80090311|TrustedHosts') { $key = 'preflight.auth.kerberos' }
        elseif ($msg -match 'certificate|certificat|CA ') { $key = 'preflight.auth.certificate' }
        [void]$checks.Add(@{ id = 'auth'; ok = $false; key = $key; detail = $msg })
        Send 'preflight' $r
        return
    }
    # 4. Droits, système, architecture, espace libre, politiques bloquantes, outils présents.
    try {
        $info = Invoke-Command -Session $script:Session -ArgumentList $RemoteRoot -ScriptBlock {
            param($root)
            $id = [Security.Principal.WindowsIdentity]::GetCurrent()
            $admin = (New-Object Security.Principal.WindowsPrincipal($id)).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
            $os = Get-CimInstance Win32_OperatingSystem
            $arch = $env:PROCESSOR_ARCHITECTURE
            if ($env:PROCESSOR_ARCHITEW6432) { $arch = $env:PROCESSOR_ARCHITEW6432 }
            $drive = Get-PSDrive -Name ($root.Substring(0, 1)) -ErrorAction SilentlyContinue
            $applocker = $false
            try {
                $pol = Get-AppLockerPolicy -Effective -ErrorAction Stop
                foreach ($c in $pol.RuleCollections) {
                    if ($c.RuleCollectionType -eq 'Exe' -and $c.EnforcementMode -eq 'Enabled' -and $c.Count -gt 0) { $applocker = $true }
                }
            } catch { }
            $wdac = $false
            try {
                $dg = Get-CimInstance -Namespace root\Microsoft\Windows\DeviceGuard -ClassName Win32_DeviceGuard -ErrorAction Stop
                if ($dg.CodeIntegrityPolicyEnforcementStatus -eq 2) { $wdac = $true }
            } catch { }
            $leftovers = @()
            if (Test-Path -LiteralPath $root) {
                $leftovers = @(Get-ChildItem -LiteralPath $root -Directory -Filter 'run-*' -ErrorAction SilentlyContinue | ForEach-Object { $_.Name })
            }
            $present = @()
            foreach ($n in 'arpent', 'aplomb', 'jalon', 'releve', 'cadastre', 'rodage-cli', 'tamis', 'scelle', 'trousseau') {
                if (Get-Command ($n + '.exe') -ErrorAction SilentlyContinue) { $present += $n }
            }
            [pscustomobject]@{
                Admin     = $admin
                User      = $id.Name
                OS        = ($os.Caption + ' ' + $os.Version)
                Arch      = $arch
                FreeMB    = $(if ($drive) { [int64]($drive.Free / 1MB) } else { -1 })
                AppLocker = $applocker
                WDAC      = $wdac
                Leftovers = $leftovers
                Present   = $present
            }
        }
        $r['admin'] = [bool]$info.Admin
        $r['os'] = [string]$info.OS
        $a = ([string]$info.Arch).ToUpperInvariant()
        $r['arch'] = $(if ($a -eq 'ARM64') { 'arm64' } elseif ($a -eq 'AMD64') { 'amd64' } else { $a.ToLowerInvariant() })
        $r['free_mb'] = [int64]$info.FreeMB
        $r['present'] = [string[]]@($info.Present | ForEach-Object { [string]$_ })
        if ($info.Admin) {
            [void]$checks.Add(@{ id = 'admin'; ok = $true; key = 'preflight.admin.ok'; detail = [string]$info.User })
        } else {
            [void]$checks.Add(@{ id = 'admin'; ok = $true; warn = $true; key = 'preflight.admin.no'; detail = [string]$info.User })
        }
        if ($r['arch'] -eq 'amd64' -or $r['arch'] -eq 'arm64') {
            [void]$checks.Add(@{ id = 'arch'; ok = $true; key = 'preflight.arch.ok'; detail = ($r['os'] + ' - ' + $r['arch']) })
        } else {
            [void]$checks.Add(@{ id = 'arch'; ok = $false; key = 'preflight.arch.unsupported'; detail = $r['arch'] })
        }
        if ($info.FreeMB -ge 0 -and $info.FreeMB -lt 500) {
            [void]$checks.Add(@{ id = 'space'; ok = $false; key = 'preflight.space.low'; detail = ([string]$info.FreeMB + ' MB') })
        } else {
            [void]$checks.Add(@{ id = 'space'; ok = $true; key = 'preflight.space.ok'; detail = ([string]$info.FreeMB + ' MB') })
        }
        if ($info.AppLocker) { [void]$checks.Add(@{ id = 'applocker'; ok = $true; warn = $true; key = 'preflight.policy.applocker' }) }
        if ($info.WDAC) { [void]$checks.Add(@{ id = 'wdac'; ok = $true; warn = $true; key = 'preflight.policy.wdac' }) }
        if (@($info.Leftovers).Count -gt 0) {
            [void]$checks.Add(@{ id = 'leftovers'; ok = $true; warn = $true; key = 'preflight.leftovers'; detail = [string]((@($info.Leftovers) | ForEach-Object { [string]$_ }) -join ', ') })
        }
        $r['ok'] = $true
        foreach ($c in $checks) { if (-not $c.ok) { $r['ok'] = $false } }
    } catch {
        [void]$checks.Add(@{ id = 'remote'; ok = $false; key = 'preflight.remote.fail'; detail = $_.Exception.Message })
    }
    Send 'preflight' $r
}

function Invoke-Push($cmd) {
    Trace ('push ' + $cmd.dst)
    try {
        Invoke-Command -Session $script:Session -ArgumentList $script:RunDir -ScriptBlock {
            param($dir)
            foreach ($d in 'bin', 'out', 'data', 'params') {
                New-Item -ItemType Directory -Force -Path (Join-Path $dir $d) | Out-Null
            }
        }
        $dst = Join-Path $script:RunDir ($cmd.dst -replace '/', '\')
        Copy-Item -LiteralPath $cmd.src -Destination $dst -ToSession $script:Session -Force
        Trace ('copied ' + $dst)
        Trace 'hash'
        # Empreinte en .NET (sans Get-FileHash ni chargement de module).
        # [string] : une chaîne revenue d'Invoke-Command porte PSComputerName… et
        # serait sérialisée en objet JSON par ConvertTo-Json (PowerShell 5.1).
        $hash = [string](Invoke-Command -Session $script:Session -ArgumentList $dst -ScriptBlock {
            param($p)
            $sha = [System.Security.Cryptography.SHA256]::Create()
            $fs = [System.IO.File]::OpenRead($p)
            try { $h = $sha.ComputeHash($fs) } finally { $fs.Dispose(); $sha.Dispose() }
            ([System.BitConverter]::ToString($h) -replace '-', '').ToLowerInvariant()
        })
        Trace ('hash ' + $hash)
        if ($hash -ne ([string]$cmd.sha256).ToLowerInvariant()) {
            Invoke-Command -Session $script:Session -ArgumentList $dst -ScriptBlock { param($p) Remove-Item -LiteralPath $p -Force }
            Fail 'pushed' 'job.err.push_hash' ($cmd.dst + ' ' + $hash)
            return
        }
        Send 'pushed' @{ ok = $true; path = [string]$dst; sha256 = $hash; at = (Get-Date).ToUniversalTime().ToString('o') }
    } catch {
        Fail 'pushed' 'job.err.push' $_.Exception.Message
    }
}

function Invoke-Run($cmd) {
    try {
        $paramsPath = ''
        if ($cmd.params) {
            $paramsPath = Join-Path $script:RunDir ('params\' + $cmd.key + '.json')
            Invoke-Command -Session $script:Session -ArgumentList $paramsPath, ([string]$cmd.params) -ScriptBlock {
                param($p, $content)
                [IO.File]::WriteAllText($p, $content, (New-Object System.Text.UTF8Encoding($false)))
            }
        }
        $exe = Join-Path $script:RunDir ($cmd.exe -replace '/', '\')
        $out = Join-Path $script:RunDir ('out\' + $cmd.key)
        $data = Join-Path $script:RunDir ('data\' + $cmd.tool)
        $argv = @()
        foreach ($a in $cmd.args) {
            if ($a -eq '{{params}}') { $argv += $paramsPath } else { $argv += [string]$a }
        }
        $argv += @('--out', $out, '--data', $data)
        Send 'started' @{ ok = $true; out = [string]$out }
        Trace ('run ' + $exe + ' ' + ($argv -join ' '))
        Invoke-Command -Session $script:Session -ArgumentList $exe, $argv, $out, $data -ScriptBlock {
            param($exe, $argv, $out, $data)
            New-Item -ItemType Directory -Force -Path $out, $data | Out-Null
            # Processus lancé directement : sortie lue en UTF-8 ligne à ligne
            # (pas de console dans une session distante, la page de codes OEM
            # abîmerait les accents), attente garantie même pour un exe graphique.
            $quoted = foreach ($a in $argv) {
                if ($a -match '[\s"]' -or $a -eq '') { '"' + ($a -replace '"', '\"') + '"' } else { $a }
            }
            $psi = New-Object System.Diagnostics.ProcessStartInfo
            $psi.FileName = $exe
            $psi.Arguments = ($quoted -join ' ')
            $psi.UseShellExecute = $false
            $psi.CreateNoWindow = $true
            $psi.RedirectStandardOutput = $true
            $psi.RedirectStandardError = $true
            $psi.StandardOutputEncoding = New-Object System.Text.UTF8Encoding($false)
            $proc = [System.Diagnostics.Process]::Start($psi)
            $null = $proc.StandardError.ReadToEndAsync()
            while ($null -ne ($line = $proc.StandardOutput.ReadLine())) { '@@T ' + $line }
            $proc.WaitForExit()
            '@@EXIT ' + $proc.ExitCode
        } | ForEach-Object {
            if (([string]$_).StartsWith('@@EXIT')) { Trace ([string]$_) }
            [Console]::Out.WriteLine([string]$_)
            [Console]::Out.Flush()
        }
        Trace 'run finished'
        Send 'ran' @{ ok = $true }
    } catch {
        Fail 'ran' 'job.err.remote_run' $_.Exception.Message
    }
}

function Invoke-Fetch($cmd) {
    Trace ('fetch ' + $cmd.key)
    try {
        $src = Join-Path $script:RunDir ('out\' + $cmd.key)
        New-Item -ItemType Directory -Force -Path $cmd.dst | Out-Null
        Copy-Item -Path (Join-Path $src '*') -Destination $cmd.dst -FromSession $script:Session -Recurse -Force
        Send 'fetched' @{ ok = $true }
    } catch {
        Fail 'fetched' 'job.err.fetch' $_.Exception.Message
    }
}

function Invoke-Cleanup {
    Trace 'cleanup'
    $removed = $false
    if ($null -ne $script:Session) {
        if (-not $KeepRemote) {
            try {
                Invoke-Command -Session $script:Session -ArgumentList $script:RunDir, $RemoteRoot -ScriptBlock {
                    param($dir, $root)
                    if (Test-Path -LiteralPath $dir) { Remove-Item -LiteralPath $dir -Recurse -Force }
                    # Le dossier racine n'est retiré que s'il est vide (autres exécutions en cours).
                    if ((Test-Path -LiteralPath $root) -and -not (Get-ChildItem -LiteralPath $root -Force)) { Remove-Item -LiteralPath $root -Force }
                }
                $removed = $true
            } catch {
                Fail 'cleaned' 'job.err.cleanup' $_.Exception.Message
                Remove-PSSession $script:Session -ErrorAction SilentlyContinue
                return
            }
        }
        Remove-PSSession $script:Session -ErrorAction SilentlyContinue
        $script:Session = $null
    }
    Send 'cleaned' @{ ok = $true; removed = $removed; kept = [bool]$KeepRemote }
}

# Abandon (annulation, délai dépassé) : depuis une nouvelle session, arrêt des
# outils lancés depuis le dossier de travail, puis nettoyage.
function Invoke-Abort {
    try {
        if ($null -eq $script:Session) {
            $ssl = Test-Port $Computer 5986
            try {
                $script:Session = New-TargetSession $ssl
            } catch {
                if (-not ($ssl -and -not $HttpsOnly)) { throw }
                $script:Session = New-TargetSession $false
            }
        }
        Invoke-Command -Session $script:Session -ArgumentList $script:RunDir -ScriptBlock {
            param($dir)
            Get-Process -ErrorAction SilentlyContinue | Where-Object { $_.Path -and $_.Path.StartsWith($dir, [StringComparison]::OrdinalIgnoreCase) } |
                Stop-Process -Force -ErrorAction SilentlyContinue
            Start-Sleep -Milliseconds 500
        }
    } catch {
        Fail 'aborted' 'job.err.cleanup' $_.Exception.Message
        return
    }
    Invoke-Cleanup
}

Send 'ready' @{ ok = $true; ps = $PSVersionTable.PSVersion.ToString() }
while ($true) {
    $line = [Console]::In.ReadLine()
    if ($null -eq $line) { break }
    if ($line.Trim() -eq '') { continue }
    try { $cmd = ConvertFrom-Json $line } catch { Fail 'error' 'job.err.protocol' $_.Exception.Message; continue }
    switch ($cmd.op) {
        'cred' {
            $sec = ConvertTo-SecureString ([string]$cmd.pass) -AsPlainText -Force
            $script:Cred = New-Object System.Management.Automation.PSCredential([string]$cmd.user, $sec)
            $cmd = $null
            Send 'cred' @{ ok = $true }
        }
        'preflight' { Trace 'preflight'; Invoke-Preflight; Trace 'preflight done' }
        'push' { Invoke-Push $cmd }
        'run' { Invoke-Run $cmd }
        'fetch' { Invoke-Fetch $cmd }
        'cleanup' { Invoke-Cleanup; exit 0 }
        'abort' { Invoke-Abort; exit 0 }
        default { Fail 'error' 'job.err.protocol' ([string]$cmd.op) }
    }
}
Invoke-Cleanup
