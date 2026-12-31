@echo off
title Huobao Drama Server
cd /d "%~dp0"

if not exist "huobao-drama.exe" (
    echo [ERROR] huobao-drama.exe not found.
    echo Run setup_windows.ps1 first:
    echo   powershell -ExecutionPolicy Bypass -File .\setup_windows.ps1
    pause
    exit /b 1
)

if exist ".venv-tts\Scripts\python.exe" (
    set "EDGE_TTS_PYTHON=%CD%\.venv-tts\Scripts\python.exe"
)

echo Starting Huobao Drama at http://localhost:5678 ...
start "" cmd /c "timeout /t 2 >nul && start http://localhost:5678"
.\huobao-drama.exe
pause
