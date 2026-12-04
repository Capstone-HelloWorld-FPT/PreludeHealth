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
; The Python environment the app built for MinerU (about 650 MB).
Type: filesandordirs; Name: "{localappdata}\Prelude Studio"
Type: filesandordirs; Name: "{app}\ocr-worker\__pycache__"

[Code]
const
  PythonDownloadUrl = 'https://www.python.org/downloads/windows/';

{ True when the command exits with 0. Runs through cmd so PATH lookup and the
  `py` launcher behave as they do for the app. }
function CommandSucceeds(const CommandLine: String): Boolean;
var
  ResultCode: Integer;
begin
  Result := Exec(ExpandConstant('{cmd}'), '/C ' + CommandLine, '', SW_HIDE,
    ewWaitUntilTerminated, ResultCode) and (ResultCode = 0);
end;

{ Same search as the app (worker.rs, find_system_python): the py launcher by
  version, then python on PATH, accepting the versions MinerU 4.3 supports.
  The Microsoft Store placeholder python.exe fails these checks. }
function HasSupportedPython(): Boolean;
var
  Check: String;
begin
  Check := ' -c "import sys; sys.exit(0 if sys.version_info[:2] in [(3,11),(3,12),(3,13),(3,14)] else 1)"';
  Result := CommandSucceeds('py -3.12' + Check)
    or CommandSucceeds('py -3.13' + Check)
    or CommandSucceeds('py -3.11' + Check)
    or CommandSucceeds('py -3.14' + Check)
    or CommandSucceeds('python' + Check)
    or CommandSucceeds('python3' + Check);
end;

function InitializeSetup(): Boolean;
var
  ErrorCode: Integer;
begin
  Result := HasSupportedPython();
  if Result then
    Exit;
  if WizardSilent() then
    Exit;
  if MsgBox('Prelude Studio cần Python 3.11–3.14 để chạy MinerU, nhưng máy này chưa có.' + #13#10#13#10 +
            'Hãy cài Python 3.12 từ python.org, nhớ chọn "Add python.exe to PATH", rồi chạy lại bộ cài này.' + #13#10#13#10 +
            'Mở trang tải Python ngay bây giờ?',
            mbError, MB_YESNO) = IDYES then
    ShellExec('open', PythonDownloadUrl, '', '', SW_SHOWNORMAL, ewNoWait, ErrorCode);
end;
