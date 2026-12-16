; Installer Shikigami untuk Windows (Inno Setup 6), per-user tanpa admin.
; Build lewat scripts\package-windows.ps1 (memanggil ISCC dengan /DAppVersion=... /DStageDir=...).
; Data pengguna (%LOCALAPPDATA%\shikigami) tidak pernah dihapus oleh uninstaller.

#ifndef AppVersion
  #define AppVersion "0.0.0"
#endif
#ifndef StageDir
  #error StageDir wajib diisi (folder berisi shikigami.exe, shikigamid.exe, shikigamictl.exe)
#endif
#ifndef OutDir
  #define OutDir "."
#endif
#ifndef RepoRoot
  #define RepoRoot "."
#endif

#define AppName "Shikigami"
#define AppExe "shikigami.exe"

[Setup]
AppId={{6F1C2B7E-3D54-4B0A-9C7A-5A8E1D2F4B93}
AppName={#AppName}
AppVersion={#AppVersion}
AppPublisher=NooBeeID
AppPublisherURL=https://github.com/NooBeeID/shikigami
AppSupportURL=https://github.com/NooBeeID/shikigami/issues
DefaultDirName={autopf}\{#AppName}
DefaultGroupName={#AppName}
DisableProgramGroupPage=yes
PrivilegesRequired=lowest
PrivilegesRequiredOverridesAllowed=dialog
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
OutputDir={#OutDir}
OutputBaseFilename=Shikigami-{#AppVersion}-windows-x64-setup
SetupIconFile={#RepoRoot}\assets\icon\shikigami.ico
UninstallDisplayIcon={app}\{#AppExe}
UninstallDisplayName={#AppName}
Compression=lzma2/ultra64
SolidCompression=yes
WizardStyle=modern
CloseApplications=yes
RestartApplications=no
ChangesEnvironment=yes
VersionInfoVersion={#AppVersion}
VersionInfoProductName={#AppName}
VersionInfoCompany=NooBeeID
#ifexist "{#RepoRoot}\LICENSE"
LicenseFile={#RepoRoot}\LICENSE
#endif

[Languages]
Name: "english"; MessagesFile: "compiler:Default.isl"

[Tasks]
Name: "desktopicon"; Description: "{cm:CreateDesktopIcon}"; GroupDescription: "{cm:AdditionalIcons}"; Flags: unchecked
Name: "addtopath"; Description: "Tambahkan shikigamictl ke PATH (terminal baru)"; GroupDescription: "Lainnya:"

[Files]
Source: "{#StageDir}\shikigami.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#StageDir}\shikigamid.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#StageDir}\shikigamictl.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#StageDir}\remote\*"; DestDir: "{app}\remote"; Flags: ignoreversion recursesubdirs createallsubdirs skipifsourcedoesntexist

[Icons]
Name: "{autoprograms}\{#AppName}"; Filename: "{app}\{#AppExe}"
Name: "{autodesktop}\{#AppName}"; Filename: "{app}\{#AppExe}"; Tasks: desktopicon

[Run]
Filename: "{app}\{#AppExe}"; Description: "{cm:LaunchProgram,{#AppName}}"; Flags: nowait postinstall skipifsilent

[UninstallRun]
Filename: "{sys}\taskkill.exe"; Parameters: "/F /IM shikigamid.exe"; Flags: runhidden; RunOnceId: "KillDaemon"

[Code]
const
  EnvKey = 'Environment';

function NeedsPath(Dir: string): Boolean;
var
  Cur: string;
begin
  if not RegQueryStringValue(HKEY_CURRENT_USER, EnvKey, 'Path', Cur) then
  begin
    Result := True;
    Exit;
  end;
  Result := Pos(';' + Lowercase(Dir) + ';', ';' + Lowercase(Cur) + ';') = 0;
end;

procedure AddToPath(Dir: string);
var
  Cur: string;
begin
  if not NeedsPath(Dir) then Exit;
  if not RegQueryStringValue(HKEY_CURRENT_USER, EnvKey, 'Path', Cur) then Cur := '';
  if (Cur <> '') and (Cur[Length(Cur)] <> ';') then Cur := Cur + ';';
  RegWriteExpandStringValue(HKEY_CURRENT_USER, EnvKey, 'Path', Cur + Dir);
end;

procedure RemoveFromPath(Dir: string);
var
  Cur, Padded: string;
  P: Integer;
begin
  if not RegQueryStringValue(HKEY_CURRENT_USER, EnvKey, 'Path', Cur) then Exit;
  Padded := ';' + Cur + ';';
  P := Pos(';' + Lowercase(Dir) + ';', Lowercase(Padded));
  if P = 0 then Exit;
  Delete(Padded, P, Length(Dir) + 1);
  if (Length(Padded) > 0) and (Padded[1] = ';') then Delete(Padded, 1, 1);
  if (Length(Padded) > 0) and (Padded[Length(Padded)] = ';') then Delete(Padded, Length(Padded), 1);
  RegWriteExpandStringValue(HKEY_CURRENT_USER, EnvKey, 'Path', Padded);
end;

procedure CurStepChanged(CurStep: TSetupStep);
begin
  if (CurStep = ssPostInstall) and WizardIsTaskSelected('addtopath') then
    AddToPath(ExpandConstant('{app}'));
end;

procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
begin
  if CurUninstallStep = usPostUninstall then
    RemoveFromPath(ExpandConstant('{app}'));
end;

// Peringatan bila WebView2 Runtime belum ada (Windows 11 sudah bawaan).
function InitializeSetup(): Boolean;
var
  V: string;
begin
  Result := True;
  if not (RegQueryStringValue(HKLM32, 'SOFTWARE\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}', 'pv', V) or
          RegQueryStringValue(HKLM64, 'SOFTWARE\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}', 'pv', V) or
          RegQueryStringValue(HKCU, 'SOFTWARE\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}', 'pv', V)) then
    if not WizardSilent then
      MsgBox('WebView2 Runtime tidak terdeteksi. Bila Shikigami tidak mau terbuka, pasang dari ' +
             'https://developer.microsoft.com/microsoft-edge/webview2/', mbInformation, MB_OK);
end;
