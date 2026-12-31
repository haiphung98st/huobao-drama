# Windows Standalone Setup (`feature/windows-support`)

Run Huobao Drama independently on Windows 10/11 without needing macOS.

## 1. Install Required Tools
Open **PowerShell** and install (restart terminal afterwards so `PATH` updates):
```powershell
winget install GoLang.Go
winget install OpenJS.NodeJS.LTS
winget install Python.Python.3.12
winget install Gyan.FFmpeg
winget install Google.Chrome
```

Optional tools (only needed if you use those specific tabs):
- **Blender 2.5D tab:** `winget install BlenderFoundation.Blender`
- **C++ 3D Styles tab:** install `LLVM/Clang` (`clang++`) or `MSYS2/MinGW` (`g++`) and add it to `PATH`.

## 2. Clone the Windows Branch
```powershell
mkdir C:\FilmMaker
cd C:\FilmMaker
git clone -b feature/windows-support https://github.com/haiphung98st/huobao-drama.git
cd huobao-drama
```

## 3. Optional Third-Party Sibling Folders
Place any of these folders **beside** `huobao-drama\` (inside `C:\FilmMaker\`) to enable their tabs:
- `cartoon-cast-studio\` — required for `Cartoon Cast` tab (167 chars + 131 CC0 SFX)
- `blender-25d-scripts\` — optional for `Blender 2.5D` tab
- `cpp-3d-styles\` — optional for `C++ 3D (630)` tab
- `omnivoice-local\` — optional local offline TTS (note: on Intel 8th-gen U-series / 8 GB RAM, `edge-tts` voices `Hoài My` / `Nam Minh` are much faster)

## 4. Run Automated Setup
```powershell
powershell -ExecutionPolicy Bypass -File .\setup_windows.ps1
```
This verifies all tools, creates `.venv-tts` with `edge-tts` + `numpy`, builds `web/dist`, and compiles `huobao-drama.exe`.

## 5. Launch
Double-click **`start_windows.bat`**. The server starts on `http://localhost:5678` and opens in your default browser automatically.

## Voice Notes on Windows
- `vi-VN-HoaiMyNeural` and `vi-VN-NamMinhNeural` (`edge-tts`, 0đ) work natively on Windows.
- `macos:Linh` automatically falls back to `vi-VN-HoaiMyNeural` on non-macOS systems.
