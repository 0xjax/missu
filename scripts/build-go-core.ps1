# 编译 Android 端 Go + JNI 动态库（libmissucore.so），输出到 app\src\main\jniLibs\<abi>\。
# 用法：  .\scripts\build-go-core.ps1                          （默认构建 arm64-v8a + x86_64）
#         .\scripts\build-go-core.ps1 -Release                 （仅构建 arm64-v8a）
#         .\scripts\build-go-core.ps1 -Abis @("arm64-v8a")     （自定义 ABI 列表）
# NOTE: 本文件必须保存为 UTF-8 **带 BOM（EF BB BF）**——Windows PowerShell 5.1 对无 BOM 的 UTF-8 按 ANSI 解码，
#       中文全角字符会吞掉行尾换行导致语法错误。
param(
    [string[]]$Abis,
    [switch]$Release,
    [string]$NdkPath,
    [int]$ApiLevel = 26
)

$ErrorActionPreference = 'Stop'

$root = Split-Path -Parent (Split-Path -Parent $MyInvocation.MyCommand.Path)
$bridgeDir = Join-Path $root 'bridge-android'
$jniLibsRoot = Join-Path $root 'app\src\main\jniLibs'

if (-not (Test-Path $bridgeDir)) {
    throw "找不到 Go 桥接模块目录：$bridgeDir"
}

$goCmd = Get-Command go.exe -ErrorAction SilentlyContinue
if (-not $goCmd) {
    throw '找不到 go.exe，请确认 Go 工具链已加入 PATH'
}

if (-not $Abis -or $Abis.Count -eq 0) {
    $Abis = if ($Release) { @('arm64-v8a') } else { @('arm64-v8a', 'x86_64') }
}

$abiMap = @{
    'arm64-v8a' = @{
        GoArch  = 'arm64'
        Clang   = "aarch64-linux-android$ApiLevel-clang.cmd"
        ClangPP = "aarch64-linux-android$ApiLevel-clang++.cmd"
    }
    'x86_64'    = @{
        GoArch  = 'amd64'
        Clang   = "x86_64-linux-android$ApiLevel-clang.cmd"
        ClangPP = "x86_64-linux-android$ApiLevel-clang++.cmd"
    }
}

foreach ($abi in $Abis) {
    if (-not $abiMap.ContainsKey($abi)) {
        throw "不支持的 ABI：$abi（支持：$($abiMap.Keys -join ', ')）"
    }
}

function Resolve-AndroidNdk {
    param([string]$ExplicitNdkPath, [string]$SdkRoot)

    $llvmRel = 'toolchains\llvm\prebuilt\windows-x86_64\bin'
    if ($ExplicitNdkPath) {
        if (-not (Test-Path (Join-Path $ExplicitNdkPath $llvmRel))) {
            throw "指定的 NDK 缺少 Windows LLVM 工具链：$ExplicitNdkPath"
        }
        return $ExplicitNdkPath
    }

    $ndkRoot = Join-Path $SdkRoot 'ndk'
    if (-not (Test-Path $ndkRoot)) {
        throw "找不到 Android NDK 目录：$ndkRoot"
    }

    $preferred = Join-Path $ndkRoot '27.3.13750724'
    $candidates = @(
        Get-ChildItem -LiteralPath $ndkRoot -Directory -ErrorAction SilentlyContinue |
            Where-Object { Test-Path (Join-Path $_.FullName $llvmRel) }
    )
    if ($candidates.Count -eq 0) {
        throw "在 $ndkRoot 下未找到可用的 Android NDK（缺少 $llvmRel）"
    }

    $sorted = @(
        $candidates | Sort-Object -Property @(
            @{
                Expression = {
                    $ver = $null
                    if ([version]::TryParse($_.Name, [ref]$ver)) { $ver } else { [version]'0.0.0.0' }
                }
                Descending = $true
            },
            @{
                Expression = { $_.FullName -eq $preferred }
                Descending = $true
            },
            @{
                Expression = { $_.Name }
                Descending = $true
            }
        )
    )
    return $sorted[0].FullName
}

$sdkRoot = if ($env:ANDROID_HOME) { $env:ANDROID_HOME } else { 'D:\Android\Sdk' }
$resolvedNdk = Resolve-AndroidNdk -ExplicitNdkPath $NdkPath -SdkRoot $sdkRoot
$llvmBin = Join-Path $resolvedNdk 'toolchains\llvm\prebuilt\windows-x86_64\bin'

Write-Host "NDK: $resolvedNdk"
Write-Host "ABIs: $($Abis -join ', ')"

$savedEnv = @{
    GOOS        = $env:GOOS
    GOARCH      = $env:GOARCH
    CGO_ENABLED = $env:CGO_ENABLED
    CC          = $env:CC
    CXX         = $env:CXX
    CGO_LDFLAGS = $env:CGO_LDFLAGS
    GOWORK      = $env:GOWORK
}

$builtOutputs = @()

Push-Location $bridgeDir
try {
    foreach ($abi in $Abis) {
        $spec = $abiMap[$abi]
        $cc = Join-Path $llvmBin $spec.Clang
        $cxx = Join-Path $llvmBin $spec.ClangPP
        if (-not (Test-Path $cc)) {
            throw "找不到 $abi 对应的 NDK Clang：$cc"
        }

        $outDir = Join-Path $jniLibsRoot $abi
        New-Item -ItemType Directory -Force $outDir | Out-Null
        $outSo = Join-Path $outDir 'libmissucore.so'
        $outHeader = Join-Path $outDir 'libmissucore.h'

        $env:GOOS = 'android'
        $env:GOARCH = $spec.GoArch
        $env:CGO_ENABLED = '1'
        $env:CC = $cc
        $env:CXX = $cxx
        # CRITICAL: Android 16/17 16KB 页大小设备与模拟器要求 ELF LOAD 段按 16384 字节对齐。
        $env:CGO_LDFLAGS = '-Wl,-z,max-page-size=16384'
        $env:GOWORK = 'off'

        Write-Host "Building $abi (GOARCH=$($spec.GoArch)) -> $outSo"
        & $goCmd.Source build -buildmode=c-shared -trimpath -ldflags '-s -w' -o $outSo .
        if ($LASTEXITCODE -ne 0) {
            throw "编译 $abi 失败，go build 退出码：$LASTEXITCODE"
        }

        if (Test-Path $outHeader) {
            Remove-Item -LiteralPath $outHeader -Force -ErrorAction SilentlyContinue
        }

        $item = Get-Item -LiteralPath $outSo
        $builtOutputs += [pscustomobject]@{
            ABI    = $abi
            Path   = $outSo
            SizeMB = [math]::Round($item.Length / 1MB, 2)
            Bytes  = $item.Length
        }
    }
} finally {
    Pop-Location
    foreach ($key in $savedEnv.Keys) {
        $val = $savedEnv[$key]
        if ($null -eq $val) {
            Remove-Item -Path "Env:$key" -ErrorAction SilentlyContinue
        } else {
            Set-Item -Path "Env:$key" -Value $val
        }
    }
}

Write-Host ''
Write-Host 'Built libmissucore.so artifacts:'
foreach ($entry in $builtOutputs) {
    Write-Host ("  [{0}] {1} ({2:N2} MB / {3:N0} bytes)" -f $entry.ABI, $entry.Path, $entry.SizeMB, $entry.Bytes)
}
