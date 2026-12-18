$ErrorActionPreference = 'Stop'
Push-Location (Join-Path $PSScriptRoot '..')
$old = @{}
foreach ($key in 'PATH','GOOS','GOARCH','CGO_ENABLED','KIMI_CLONE_BIN','GOFLAGS') {
    $old[$key] = [Environment]::GetEnvironmentVariable($key)
}
try {
    $goExe = (Get-Command go).Source
    $env:CGO_ENABLED = '0'
    $env:GOFLAGS = '-buildvcs=false'
    $env:KIMI_CLONE_BIN = (Resolve-Path bin/slim-kimi.exe).Path
    foreach ($target in 'linux-amd64','linux-arm64','darwin-amd64','darwin-arm64','windows-amd64') {
        $env:GOOS,$env:GOARCH = $target.Split('-')
        Write-Output "Checking $target"
        & $goExe vet ./...
        if ($LASTEXITCODE) { throw "vet failed on $target" }
        if ($env:GOOS -ne 'windows') {
            $out = New-Item -ItemType Directory -Path ".build/$target" -Force
            & $goExe test -c -o $out.FullName ./...
            if ($LASTEXITCODE) { throw "test compile failed on $target" }
            & $goExe build -trimpath -ldflags="-s -w" -o ".build/$target/slim-kimi" ./cmd/slim-kimi
            if ($LASTEXITCODE) { throw "build failed on $target" }
        }
    }
    foreach ($pathMode in 'normal','restricted') {
        if ($pathMode -eq 'restricted') { $env:PATH = "$env:SystemRoot\System32;$env:SystemRoot" }
        $env:GOFLAGS = '-buildvcs=false -v'
        $results = & $goExe test -count=1 ./...
        $status = $LASTEXITCODE
        $results | Write-Output
        $skips = @($results | Select-String -Pattern '--- SKIP:').Count
        $passed = @($results | Select-String -Pattern '--- PASS:').Count
        Write-Output "$pathMode passed=$passed skipped=$skips"
        if ($status -or $skips -or !$passed) { throw "native test failed with $pathMode PATH" }
    }
} finally {
    foreach ($key in $old.Keys) { [Environment]::SetEnvironmentVariable($key,$old[$key]) }
    Pop-Location
}
