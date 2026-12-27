# Missu 桌面端构建、检查与打包入口（Windows 11 / MyGo + Pure Go）。
# 位置：  scripts\build-desktop.ps1（仓库根 = 本文件的父目录）
# 用法：  .\scripts\build-desktop.ps1                    （默认 build：构建 .local\desktop\Missu.exe 并同步 data 资产）
#         .\scripts\build-desktop.ps1 build              （同默认）
#         .\scripts\build-desktop.ps1 -Install           （构建并安装到 %LOCALAPPDATA%\Programs\Missu\Missu.exe）
#         .\scripts\build-desktop.ps1 install            （同 -Install）
#         .\scripts\build-desktop.ps1 -Shortcut          （安装 Medium-IL 二进制并创建开始菜单快捷方式 Missu.lnk）
#         .\scripts\build-desktop.ps1 -Run               （构建后启动 Missu.exe）
#         .\scripts\build-desktop.ps1 -KillRunning       （替换二进制前先结束运行中的 Missu.exe）
#         .\scripts\build-desktop.ps1 dev                （或 -Dev：在 desktop 目录以 MYGO_DEV=1 运行 go run .）
#         .\scripts\build-desktop.ps1 check              （或 -Check：运行 core-go 与 desktop 的 vet / mygo vet / test）
#         .\scripts\build-desktop.ps1 selftest           （或 -SelfTest：按需构建并执行 Missu.exe --self-test）
# NOTE: 本文件必须保存为 UTF-8 **带 BOM（EF BB BF）**——Windows PowerShell 5.1 对无 BOM 的 UTF-8 按 ANSI 解码，
#       中文注释与提示会乱码甚至吞掉行尾换行导致语法错误。
param(
    [Parameter(Position = 0)]
    [ValidateSet('', 'build', 'dev', 'check', 'selftest', 'install', 'run')]
    [string]$Task = '',
    [switch]$Dev,
    [switch]$Check,
    [switch]$SelfTest,
    [switch]$Install,
    [switch]$Run,
    [switch]$Shortcut,
    [switch]$KillRunning
)

$ErrorActionPreference = 'Stop'

$scriptDir = Split-Path -Parent $MyInvocation.MyCommand.Path
$repoRoot = (Resolve-Path -LiteralPath (Split-Path -Parent $scriptDir)).Path
$coreGoDir = Join-Path $repoRoot 'core-go'
$desktopDir = Join-Path $repoRoot 'desktop'
$assetsDir = Join-Path $repoRoot 'app\src\main\assets'

$localDir = Join-Path $repoRoot '.local\desktop'
$localExe = Join-Path $localDir 'Missu.exe'

$installDir = Join-Path $env:LOCALAPPDATA 'Programs\Missu'
$installExe = Join-Path $installDir 'Missu.exe'

if (Test-Path -LiteralPath 'C:\Program Files\Go\bin') {
    $env:Path = "C:\Program Files\Go\bin;$env:USERPROFILE\go\bin;" + $env:Path
}
if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
    throw '找不到 Go 工具链（go.exe），请先安装 Go 并确认其位于 PATH 或 C:\Program Files\Go\bin。'
}

$env:CGO_ENABLED = '0'
Remove-Item Env:GOFLAGS -ErrorAction SilentlyContinue

$normalizedTask = $Task.ToLowerInvariant()
$doDev = $Dev.IsPresent -or ($normalizedTask -eq 'dev')
$doCheck = $Check.IsPresent -or ($normalizedTask -eq 'check')
$doSelfTest = $SelfTest.IsPresent -or ($normalizedTask -eq 'selftest')
$doShortcut = $Shortcut.IsPresent
# NOTE: 开始菜单快捷方式固定指向安装目录中的 Medium-IL Missu.exe，启用 -Shortcut 时自动同步安装。
$doInstall = $Install.IsPresent -or $doShortcut -or ($normalizedTask -eq 'install')
$doRun = $Run.IsPresent -or ($normalizedTask -eq 'run')
$explicitBuild = ($normalizedTask -in @('build', 'install', 'run')) -or $doInstall -or $doRun -or $KillRunning.IsPresent
$doBuild = $explicitBuild -or (-not $doDev -and -not $doCheck -and -not $doSelfTest)

function Stop-RunningMissu {
    $procs = @(Get-Process -Name 'Missu' -ErrorAction SilentlyContinue)
    if ($procs.Count -gt 0) {
        Write-Host ("[desktop] 正在结束运行中的 Missu 进程（{0} 个）..." -f $procs.Count)
        $procs | Stop-Process -Force
        Start-Sleep -Milliseconds 350
    }
}

function Sync-DesktopAssets {
    param(
        [Parameter(Mandatory = $true)]
        [string]$TargetDir
    )

    $assetFiles = @('literature-core.db', 'literature-pack.json', 'articles.json')
    $dataDir = Join-Path $TargetDir 'data'
    New-Item -ItemType Directory -Force -Path $dataDir | Out-Null

    foreach ($name in $assetFiles) {
        $src = Join-Path $assetsDir $name
        if (-not (Test-Path -LiteralPath $src)) {
            throw "找不到内置静态资产：$src"
        }

        $dst = Join-Path $dataDir $name
        $srcInfo = Get-Item -LiteralPath $src
        $needCopy = $true

        if (Test-Path -LiteralPath $dst) {
            $dstInfo = Get-Item -LiteralPath $dst
            if ($dstInfo.Length -eq $srcInfo.Length -and $dstInfo.LastWriteTimeUtc -eq $srcInfo.LastWriteTimeUtc) {
                $needCopy = $false
            }
        }

        if ($needCopy) {
            Write-Host ("[desktop] 同步静态资产：{0} -> {1}（{2:N2} MB）" -f $name, $dst, ($srcInfo.Length / 1MB))
            Copy-Item -LiteralPath $src -Destination $dst -Force
            # NOTE: 显式对齐 LastWriteTimeUtc，避免后续构建重复复制 73 MB 诗文库。
            (Get-Item -LiteralPath $dst).LastWriteTimeUtc = $srcInfo.LastWriteTimeUtc
        }
    }
}

function Test-DesktopBuildNeeded {
    param(
        [Parameter(Mandatory = $true)]
        [string]$ExePath
    )

    if (-not (Test-Path -LiteralPath $ExePath)) {
        return $true
    }

    $exeTime = (Get-Item -LiteralPath $ExePath).LastWriteTimeUtc
    $sourceRoots = @($coreGoDir, $desktopDir)
    foreach ($dir in $sourceRoots) {
        if (-not (Test-Path -LiteralPath $dir)) {
            continue
        }
        $newer = Get-ChildItem -LiteralPath $dir -Recurse -File -ErrorAction SilentlyContinue |
            Where-Object {
                $_.Extension -in @('.go', '.mod', '.sum', '.json', '.html', '.js', '.png', '.svg') -and
                $_.LastWriteTimeUtc -gt $exeTime
            } |
            Select-Object -First 1
        if ($newer) {
            return $true
        }
    }

    return $false
}

function Invoke-DesktopBuild {
    param(
        [bool]$InstallToPrograms = $false,
        [bool]$StopExisting = $false
    )

    if (-not (Test-Path -LiteralPath $desktopDir)) {
        throw "找不到桌面端模块目录：$desktopDir"
    }

    # NOTE: 在 %TEMP% 的 Medium-IL 暂存目录执行 mygo build，绕过 Low-IL 工作区的 ACL 与资源锁限制。
    $stageDir = Join-Path $env:TEMP ('missu-desktop-build-' + [Guid]::NewGuid().ToString('N'))
    New-Item -ItemType Directory -Force -Path $stageDir | Out-Null

    Push-Location $desktopDir
    try {
        Write-Host '[desktop] 开始构建 Missu.exe（CGO_ENABLED=0，go tool mygo build -skip-installer）...'
        & go tool mygo build -skip-installer -o $stageDir .
        if ($LASTEXITCODE -ne 0) {
            throw "mygo build 失败，退出码 $LASTEXITCODE"
        }

        $builtExe = Join-Path $stageDir 'windows-amd64\Missu.exe'
        if (-not (Test-Path -LiteralPath $builtExe)) {
            throw "未找到预期的构建产物：$builtExe"
        }

        New-Item -ItemType Directory -Force -Path $localDir | Out-Null
        $localStaging = "$localExe.new"
        Copy-Item -LiteralPath $builtExe -Destination $localStaging -Force

        $installStaging = $null
        if ($InstallToPrograms) {
            New-Item -ItemType Directory -Force -Path $installDir | Out-Null
            $installStaging = "$installExe.new"
            Copy-Item -LiteralPath $builtExe -Destination $installStaging -Force
        }

        if ($StopExisting) {
            Stop-RunningMissu
        }

        Move-Item -LiteralPath $localStaging -Destination $localExe -Force
        Sync-DesktopAssets -TargetDir $localDir
        $exeSizeMb = (Get-Item -LiteralPath $localExe).Length / 1MB
        Write-Host ("[desktop] 已输出本地产物：{0}（{1:N2} MB）" -f $localExe, $exeSizeMb)

        if ($InstallToPrograms -and $installStaging) {
            Move-Item -LiteralPath $installStaging -Destination $installExe -Force
            Sync-DesktopAssets -TargetDir $installDir
            Write-Host "[desktop] 已安装 Medium-IL 二进制：$installExe"
        }
    } finally {
        Pop-Location
        Remove-Item -LiteralPath $stageDir -Recurse -Force -ErrorAction SilentlyContinue
    }
}

function Invoke-DesktopCheck {
    if (-not (Test-Path -LiteralPath $coreGoDir)) {
        throw "找不到 core-go 模块目录：$coreGoDir"
    }
    if (-not (Test-Path -LiteralPath $desktopDir)) {
        throw "找不到 desktop 模块目录：$desktopDir"
    }

    Write-Host '[desktop] 1/2 检查 core-go（go vet + go test）...'
    Push-Location $coreGoDir
    try {
        & go vet ./...
        if ($LASTEXITCODE -ne 0) { throw "core-go go vet 失败，退出码 $LASTEXITCODE" }

        & go test -count=1 ./...
        if ($LASTEXITCODE -ne 0) { throw "core-go go test 失败，退出码 $LASTEXITCODE" }
    } finally {
        Pop-Location
    }

    Write-Host '[desktop] 2/2 检查 desktop（go vet + go tool mygo vet + go test）...'
    Push-Location $desktopDir
    try {
        & go vet ./...
        if ($LASTEXITCODE -ne 0) { throw "desktop go vet 失败，退出码 $LASTEXITCODE" }

        $internalDirs = @(& go list -f '{{.Dir}}' ./internal/...)
        if ($LASTEXITCODE -ne 0) { throw "解析 desktop/internal 包列表失败，退出码 $LASTEXITCODE" }

        $vetTargets = @('.')
        foreach ($dir in $internalDirs) {
            if (-not $dir) { continue }
            $rel = (Resolve-Path -LiteralPath $dir -Relative) -replace '\\', '/'
            if (-not $rel.StartsWith('./')) {
                $rel = "./$rel"
            }
            $vetTargets += $rel
        }

        foreach ($pkg in $vetTargets) {
            Write-Host "[desktop] go tool mygo vet $pkg"
            & go tool mygo vet $pkg
            if ($LASTEXITCODE -ne 0) { throw "go tool mygo vet $pkg 失败，退出码 $LASTEXITCODE" }
        }

        & go test -count=1 ./...
        if ($LASTEXITCODE -ne 0) { throw "desktop go test 失败，退出码 $LASTEXITCODE" }
    } finally {
        Pop-Location
    }

    Write-Host '[desktop] core-go 与 desktop 全部检查通过。'
}

function Invoke-DesktopSelfTest {
    param(
        [Parameter(Mandatory = $true)]
        [string]$ExePath
    )

    $exeDir = Split-Path -Parent $ExePath
    Sync-DesktopAssets -TargetDir $exeDir

    $stdoutLog = Join-Path $env:TEMP ('missu-selftest-out-' + [Guid]::NewGuid().ToString('N') + '.log')
    $stderrLog = Join-Path $env:TEMP ('missu-selftest-err-' + [Guid]::NewGuid().ToString('N') + '.log')

    Write-Host "[desktop] 运行自检：$ExePath --self-test"
    try {
        # NOTE: GUI 子系统可执行文件在 PowerShell 中需用 Start-Process -Wait -PassThru 才能可靠等待退出并读取 ExitCode。
        $proc = Start-Process -FilePath $ExePath -ArgumentList '--self-test' -WorkingDirectory $exeDir `
            -Wait -PassThru -RedirectStandardOutput $stdoutLog -RedirectStandardError $stderrLog

        if (Test-Path -LiteralPath $stdoutLog) {
            $stdoutText = [System.IO.File]::ReadAllText($stdoutLog, [System.Text.UTF8Encoding]::new($false))
            if ($stdoutText) { Write-Host $stdoutText.TrimEnd() }
        }
        if (Test-Path -LiteralPath $stderrLog) {
            $stderrText = [System.IO.File]::ReadAllText($stderrLog, [System.Text.UTF8Encoding]::new($false))
            if ($stderrText) { Write-Host $stderrText.TrimEnd() }
        }

        if ($proc.ExitCode -ne 0) {
            throw "Missu.exe --self-test 失败，退出码 $($proc.ExitCode)"
        }
        Write-Host '[desktop] 自检通过（退出码 0）。'
    } finally {
        Remove-Item -LiteralPath $stdoutLog -Force -ErrorAction SilentlyContinue
        Remove-Item -LiteralPath $stderrLog -Force -ErrorAction SilentlyContinue
    }
}

function New-DesktopShortcut {
    param(
        [Parameter(Mandatory = $true)]
        [string]$TargetExe
    )

    if (-not (Test-Path -LiteralPath $TargetExe)) {
        throw "无法创建快捷方式，找不到已安装的二进制：$TargetExe"
    }

    $startMenuDir = [Environment]::GetFolderPath('Programs')
    $lnkPath = Join-Path $startMenuDir 'Missu.lnk'
    $wsh = New-Object -ComObject WScript.Shell
    $sc = $wsh.CreateShortcut($lnkPath)
    $sc.TargetPath = $TargetExe
    $sc.WorkingDirectory = Split-Path -Parent $TargetExe
    $sc.IconLocation = "$TargetExe,0"
    $sc.Description = 'Missu'
    $sc.Save()
    Write-Host "[desktop] 已创建开始菜单快捷方式：$lnkPath"
}

if ($doDev) {
    if (-not (Test-Path -LiteralPath $desktopDir)) {
        throw "找不到桌面端模块目录：$desktopDir"
    }
    Write-Host '[desktop] 以开发模式启动 Missu（MYGO_DEV=1，CGO_ENABLED=0）...'
    $env:MYGO_DEV = '1'
    Push-Location $desktopDir
    try {
        & go run .
        exit $LASTEXITCODE
    } finally {
        Pop-Location
    }
}

if ($doCheck) {
    Invoke-DesktopCheck
}

$targetExe = if ($doInstall) { $installExe } else { $localExe }

if ($doBuild) {
    Invoke-DesktopBuild -InstallToPrograms $doInstall -StopExisting $KillRunning.IsPresent
} elseif ($doSelfTest) {
    if (Test-DesktopBuildNeeded -ExePath $targetExe) {
        Invoke-DesktopBuild -InstallToPrograms $doInstall -StopExisting $KillRunning.IsPresent
    } else {
        Write-Host "[desktop] 二进制已是最新，跳过重复构建：$targetExe"
        Sync-DesktopAssets -TargetDir (Split-Path -Parent $targetExe)
    }
}

if ($doShortcut) {
    New-DesktopShortcut -TargetExe $installExe
}

if ($doSelfTest) {
    Invoke-DesktopSelfTest -ExePath $targetExe
}

if ($doRun) {
    $launchExe = if ($doInstall) { $installExe } else { $localExe }
    $launchDir = Split-Path -Parent $launchExe
    Write-Host "[desktop] 启动 Missu：$launchExe"
    Start-Process -FilePath $launchExe -WorkingDirectory $launchDir
}
