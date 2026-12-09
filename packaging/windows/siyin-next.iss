; Siyin-Next Windows Installer Script (Inno Setup 6)
; Builds a per-user (no UAC required by default) graphical setup wizard that installs
; Siyin-Next GUI, CLI, and Python text sidecar while storing user data/models in
; %LocalAppData%\Siyin-Next (never wiped automatically on upgrade/uninstall).

#ifndef AppVersion
  #define AppVersion "0.1.1"
#endif
#ifndef StageDir
  #define StageDir "..\..\dist\stage-windows-setup"
#endif
#ifndef OutputDir
  #define OutputDir "..\..\dist"
#endif
#ifndef OutputBaseName
  #define OutputBaseName "Siyin-Next-Setup-windows-amd64"
#endif
#ifndef RepoRoot
  #define RepoRoot "..\.."
#endif

[Setup]
AppId={{B3D92E8A-4F7C-4C1E-9A61-7C3F9D52E104}
AppName=Siyin-Next
AppVersion={#AppVersion}
AppVerName=Siyin-Next {#AppVersion}
AppPublisher=VOfficial404 (Unofficial Mod of Arutoria2024/Siyin)
AppPublisherURL=https://github.com/VOfficial404/Siyin-Next
AppSupportURL=https://github.com/VOfficial404/Siyin-Next/issues
AppUpdatesURL=https://github.com/VOfficial404/Siyin-Next/releases
DefaultDirName={autopf}\Siyin-Next
DefaultGroupName=Siyin-Next
AllowNoIcons=yes
LicenseFile={#RepoRoot}\LICENSE
OutputDir={#OutputDir}
OutputBaseFilename={#OutputBaseName}
SetupIconFile={#RepoRoot}\assets\icons\si-voice.ico
UninstallDisplayIcon={app}\siyin-app.exe
UninstallDisplayName=Siyin-Next {#AppVersion}
Compression=lzma2/max
SolidCompression=yes
WizardStyle=modern
PrivilegesRequired=lowest
PrivilegesRequiredOverridesAllowed=dialog
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
ChangesEnvironment=yes
CloseApplications=yes
RestartApplications=no

[Languages]
Name: "english"; MessagesFile: "compiler:Default.isl"

[Tasks]
Name: "desktopicon"; Description: "Create a desktop shortcut (Siyin-Next)"; GroupDescription: "Additional shortcuts:"
Name: "addtopath"; Description: "Add siyin CLI to PATH environment variable"; GroupDescription: "Command-line tools:"

[Files]
Source: "{#StageDir}\siyin-app.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#StageDir}\siyin.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#StageDir}\LICENSE"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#StageDir}\DISCLAIMER.md"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#StageDir}\THIRD-PARTY-NOTICES.md"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#StageDir}\sidecar\*"; DestDir: "{app}\sidecar"; Flags: ignoreversion recursesubdirs createallsubdirs

[Icons]
Name: "{group}\Siyin-Next"; Filename: "{app}\siyin-app.exe"; IconFilename: "{app}\siyin-app.exe"
Name: "{group}\Uninstall Siyin-Next"; Filename: "{uninstallexe}"
Name: "{autodesktop}\Siyin-Next"; Filename: "{app}\siyin-app.exe"; IconFilename: "{app}\siyin-app.exe"; Tasks: desktopicon

[Run]
Filename: "{app}\siyin-app.exe"; Description: "Launch Siyin-Next"; Flags: nowait postinstall skipifsilent

[Code]
function EnvRootKey: Integer;
begin
  if IsAdminInstallMode then
    Result := HKEY_LOCAL_MACHINE
  else
    Result := HKEY_CURRENT_USER;
end;

function EnvSubKey: string;
begin
  if IsAdminInstallMode then
    Result := 'SYSTEM\CurrentControlSet\Control\Session Manager\Environment'
  else
    Result := 'Environment';
end;

procedure EnvAddPath(PathToAdd: string);
var
  Paths: string;
  CheckPaths: string;
  CheckTarget: string;
begin
  if not RegQueryStringValue(EnvRootKey, EnvSubKey, 'Path', Paths) then
    Paths := '';
  CheckPaths := ';' + Uppercase(Paths) + ';';
  CheckTarget := ';' + Uppercase(PathToAdd) + ';';
  if Pos(CheckTarget, CheckPaths) > 0 then
    Exit;
  if (Paths <> '') and (Paths[Length(Paths)] <> ';') then
    Paths := Paths + ';';
  Paths := Paths + PathToAdd;
  RegWriteExpandStringValue(EnvRootKey, EnvSubKey, 'Path', Paths);
end;

procedure EnvRemovePath(PathToRemove: string);
var
  Paths: string;
  UpperPaths: string;
  UpperTarget: string;
  P: Integer;
begin
  if not RegQueryStringValue(EnvRootKey, EnvSubKey, 'Path', Paths) then
    Exit;
  UpperPaths := ';' + Uppercase(Paths) + ';';
  UpperTarget := ';' + Uppercase(PathToRemove) + ';';
  P := Pos(UpperTarget, UpperPaths);
  if P = 0 then
    Exit;
  Delete(Paths, P, Length(PathToRemove) + 1);
  if (Length(Paths) > 0) and (Paths[Length(Paths)] = ';') then
    Delete(Paths, Length(Paths), 1);
  if (Length(Paths) > 0) and (Paths[1] = ';') then
    Delete(Paths, 1, 1);
  RegWriteExpandStringValue(EnvRootKey, EnvSubKey, 'Path', Paths);
end;

procedure CurStepChanged(CurStep: TSetupStep);
begin
  if (CurStep = ssPostInstall) and WizardIsTaskSelected('addtopath') then
    EnvAddPath(ExpandConstant('{app}'));
end;

procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
begin
  if CurUninstallStep = usPostUninstall then
    EnvRemovePath(ExpandConstant('{app}'));
end;
