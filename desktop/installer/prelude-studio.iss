; Installer for Prelude Studio. Build it with scripts/build-installer.ps1,
; which compiles the release binary first and passes AppVersion.

#ifndef AppVersion
  #define AppVersion "0.0.0"
#endif

[Setup]
AppId={{EEF8EC29-C58B-4289-BDFE-95FE49B8CAB8}
AppName=Prelude Studio
AppVersion={#AppVersion}
AppPublisher=PreludeHealth
DefaultDirName={localappdata}\Programs\Prelude Studio
DefaultGroupName=Prelude Studio
DisableProgramGroupPage=yes
; Per-user install: no administrator rights, no UAC prompt.
PrivilegesRequired=lowest
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
; GPUI needs DirectX 11 and the ICU that ships with Windows 10 1903 and later.
MinVersion=10.0.18362
OutputDir=..\target\installer
OutputBaseFilename=PreludeStudio-Setup-{#AppVersion}
SetupIconFile=..\assets\brand\app.ico
UninstallDisplayIcon={app}\prelude-desktop.exe
UninstallDisplayName=Prelude Studio
Compression=lzma2/max
SolidCompression=yes
WizardStyle=modern

[Files]
Source: "..\target\release\prelude-desktop.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\target\llama-bundle\*"; DestDir: "{app}\llama"; Flags: ignoreversion
Source: "..\ocr-worker\run_ocr.py"; DestDir: "{app}\ocr-worker"; Flags: ignoreversion
Source: "..\ocr-worker\requirements.txt"; DestDir: "{app}\ocr-worker"; Flags: ignoreversion
Source: "..\ocr-worker\locks\*.txt"; DestDir: "{app}\ocr-worker\locks"; Flags: ignoreversion

[Tasks]
Name: "desktopicon"; Description: "Tạo biểu tượng trên Desktop"; Flags: unchecked

[Icons]
Name: "{autoprograms}\Prelude Studio"; Filename: "{app}\prelude-desktop.exe"
Name: "{autodesktop}\Prelude Studio"; Filename: "{app}\prelude-desktop.exe"; Tasks: desktopicon

[Run]
Filename: "{app}\prelude-desktop.exe"; Description: "Mở Prelude Studio"; Flags: nowait postinstall skipifsilent

[UninstallDelete]
; The uv toolchain, Python 3.12 runtime, venv, and shared drafts built for PaddleOCR-VL.
Type: filesandordirs; Name: "{localappdata}\Prelude Studio"
Type: filesandordirs; Name: "{app}\ocr-worker\__pycache__"
