# Standalone Windows Setup Script for Huobao Drama
# Run in PowerShell from the huobao-drama repository root:
#   powershell -ExecutionPolicy Bypass -File .\setup_windows.ps1

$ErrorActionPreference = "Stop"

Write-Host "=== Huobao Drama - Windows Standalone Setup ===" -ForegroundColor Cyan

function Check-Tool($name, $hint) {
    if (Get-Command $name -ErrorAction SilentlyContinue) {
        $ver = (& $name --version 2>&1 | Select-Object -First 1)
        Write-Host "[OK]   $name ($ver)" -ForegroundColor Green
        return $true
    } else {
        Write-Host "[MISS] $name -> $hint" -ForegroundColor Yellow
        return $false
    }
}

$okGo = Check-Tool "go" "Install Go 1.22+: winget install GoLang.Go"
$okNode = Check-Tool "node" "Install Node.js LTS: winget install OpenJS.NodeJS.LTS"
$okPy = Check-Tool "python" "Install Python 3.10+: winget install Python.Python.3.12"
$okFF = Check-Tool "ffmpeg" "Install FFmpeg: winget install Gyan.FFmpeg"

# Optional tools
Check-Tool "blender" "Optional (Blender 2.5D tab): winget install BlenderFoundation.Blender" | Out-Null
$hasCpp = (Get-Command "clang++" -ErrorAction SilentlyContinue) -or (Get-Command "g++" -ErrorAction SilentlyContinue)
if ($hasCpp) {
    Write-Host "[OK]   C++ compiler found (C++ 3D Styles tab)" -ForegroundColor Green
} else {
    Write-Host "[INFO] Optional: clang++/g++ not found (only needed for C++ 3D Styles tab)" -ForegroundColor DarkGray
}

# Check sibling third-party folders
$parentDir = Split-Path -Parent (Get-Location)
foreach ($folder in @("cartoon-cast-studio", "blender-25d-scripts", "cpp-3d-styles", "omnivoice-local")) {
    $path = Join-Path $parentDir $folder
    if (Test-Path $path) {
        Write-Host "[OK]   Found sibling folder: $path" -ForegroundColor Green
    } else {
        Write-Host "[INFO] Optional sibling folder missing: $path" -ForegroundColor DarkGray
    }
}

if (-not ($okGo -and $okNode -and $okPy -and $okFF)) {
    Write-Host ""
    Write-Host "Please install the [MISS] required tools above, reopen PowerShell, and re-run this script." -ForegroundColor Red
    exit 1
}

Write-Host ""
Write-Host "=== Step 1/3: Creating Python TTS virtual environment (.venv-tts) ===" -ForegroundColor Cyan
if (-not (Test-Path ".\.venv-tts\Scripts\python.exe")) {
    python -m venv .venv-tts
}
& .\.venv-tts\Scripts\python.exe -m pip install --upgrade pip
& .\.venv-tts\Scripts\python.exe -m pip install edge-tts numpy

Write-Host ""
Write-Host "=== Step 2/3: Building frontend (web/dist) ===" -ForegroundColor Cyan
Push-Location .\web
npm install
npm run build
Pop-Location

Write-Host ""
Write-Host "=== Step 3/3: Building Go server (huobao-drama.exe) ===" -ForegroundColor Cyan
go build -o .\huobao-drama.exe .

Write-Host ""
Write-Host "=== SETUP COMPLETE ===" -ForegroundColor Green
Write-Host "Double-click start_windows.bat (or run .\start_windows.bat) to launch http://localhost:5678" -ForegroundColor Cyan
