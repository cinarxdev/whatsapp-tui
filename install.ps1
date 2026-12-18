& {
    $ErrorActionPreference = 'Stop'
    $ProgressPreference = 'SilentlyContinue'
    $repo = 'cinarxdev/whatsapp-tui'
    $dir = if ($env:WATUI_DIR) { $env:WATUI_DIR } else { Join-Path $env:LOCALAPPDATA 'Programs\watui' }
    $dir = [IO.Path]::GetFullPath($dir)

    $native = if ($env:PROCESSOR_ARCHITEW6432) { $env:PROCESSOR_ARCHITEW6432 } else { $env:PROCESSOR_ARCHITECTURE }
    $arch = switch ($native) {
        'AMD64' { 'amd64' }
        'ARM64' { 'arm64' }
        default { throw "watui has no build for $native Windows." }
    }

    $tls = [Net.ServicePointManager]::SecurityProtocol
    $work = Join-Path ([IO.Path]::GetTempPath()) ("watui-" + [Guid]::NewGuid().ToString('N'))
    New-Item -ItemType Directory -Path $work | Out-Null
    try {
        $zip = Join-Path $work 'watui.zip'
        if ($env:WATUI_ARCHIVE) {
            Copy-Item -LiteralPath $env:WATUI_ARCHIVE -Destination $zip
        } else {
            [Net.ServicePointManager]::SecurityProtocol = $tls -bor [Net.SecurityProtocolType]::Tls12
            $name = "watui_windows_$arch.zip"
            $base = if ($env:WATUI_VERSION) {
                "https://github.com/$repo/releases/download/$($env:WATUI_VERSION)"
            } else {
                "https://github.com/$repo/releases/latest/download"
            }
            Write-Host "Downloading $name"
            Invoke-WebRequest -UseBasicParsing -Uri "$base/$name" -OutFile $zip

            $sums = Join-Path $work 'checksums.txt'
            Invoke-WebRequest -UseBasicParsing -Uri "$base/checksums.txt" -OutFile $sums
            $line = Get-Content $sums | Where-Object { $_ -match "\s\*?$([regex]::Escape($name))$" } | Select-Object -First 1
            if (-not $line) { throw "checksums.txt has no entry for $name." }
            $want = ($line -split '\s+')[0].ToLower()
            $got = (Get-FileHash -Algorithm SHA256 -LiteralPath $zip).Hash.ToLower()
            if ($want -ne $got) { throw "Checksum mismatch for $name. Nothing was installed." }
        }

        Expand-Archive -LiteralPath $zip -DestinationPath (Join-Path $work 'x')
        $exe = Get-ChildItem -Path (Join-Path $work 'x') -Recurse -Filter 'watui.exe' | Select-Object -First 1
        if (-not $exe) { throw 'The archive has no watui.exe.' }

        New-Item -ItemType Directory -Force -Path $dir | Out-Null
        $target = Join-Path $dir 'watui.exe'
        $old = "$target.old"
        try {
            Copy-Item -LiteralPath $exe.FullName -Destination $target -Force
        } catch {
            try {
                Remove-Item -LiteralPath $old -Force -ErrorAction SilentlyContinue
                Rename-Item -LiteralPath $target -NewName ([IO.Path]::GetFileName($old))
            } catch {
                throw "Could not replace $target. Close watui if it is running and try again."
            }
            try {
                Copy-Item -LiteralPath $exe.FullName -Destination $target
            } catch {
                Rename-Item -LiteralPath $old -NewName 'watui.exe'
                throw "Could not replace $target. Close watui if it is running and try again."
            }
            Write-Host 'watui is running; the new version starts the next time you open it.'
        }
    } finally {
        [Net.ServicePointManager]::SecurityProtocol = $tls
        Remove-Item -Recurse -Force -LiteralPath $work -ErrorAction SilentlyContinue
    }

    $key = [Microsoft.Win32.Registry]::CurrentUser.OpenSubKey('Environment', $true)
    try {
        $raw = [string]$key.GetValue('Path', '', 'DoNotExpandEnvironmentNames')
        $parts = @($raw -split ';' | Where-Object { $_ })
        $expanded = $parts | ForEach-Object { [Environment]::ExpandEnvironmentVariables($_).TrimEnd('\') }
        if ($expanded -notcontains $dir.TrimEnd('\')) {
            $key.SetValue('Path', (($parts + $dir) -join ';'), 'ExpandString')
            [Environment]::SetEnvironmentVariable('WATUI_INSTALL', '1', 'User')
            [Environment]::SetEnvironmentVariable('WATUI_INSTALL', $null, 'User')
            Write-Host "Added $dir to your PATH."
        }
    } finally {
        $key.Close()
    }
    if (($env:Path -split ';') -notcontains $dir) { $env:Path = "$env:Path;$dir" }

    Write-Host ''
    Write-Host "Installed: $(& $target --version)"
    if (-not (Get-Command wacli -ErrorAction SilentlyContinue)) {
        Write-Host 'watui needs wacli to reach WhatsApp: https://wacli.sh'
    }
    if (-not (Get-Command ffplay -ErrorAction SilentlyContinue)) {
        Write-Host 'Voice messages and videos need ffmpeg: winget install Gyan.FFmpeg'
    }
    Write-Host 'Open a new terminal and type: watui        (or: watui --demo)'
}
