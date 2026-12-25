; GORILLAGEAR Studio for Windows in one Setup file: the hub, and whichever of the apps the person ticks.
; Run by packaging/build.py, which says where the apps' own Setup files are and which versions they hold.
;
; Each app's own Setup is inside and runs quietly, so every app can still be updated and removed by itself. An app that is
; newer already is left alone, and so is one that is open: it may be recording. For one person, so no administrator is asked for.

#define AppName "GORILLAGEAR Studio"
#define AppExe "gorillagear-studio.exe"

[Setup]
AppId={{8E9A3D52-41C7-4F7B-9D0E-0B7C5E1F2A64}
AppName={#AppName}
AppVersion={#HubVersion}
AppVerName={#AppName} {#HubVersion}
AppPublisher=GORILLAGEAR
AppPublisherURL=https://github.com/sleeypyshoes/gorillagear-studio
DefaultDirName={localappdata}\Programs\{#AppName}
DisableDirPage=yes
DisableProgramGroupPage=yes
DisableReadyPage=yes
AlwaysShowComponentsList=yes
PrivilegesRequired=lowest
OutputDir=..\dist
OutputBaseFilename=GORILLAGEAR-Studio-Setup-{#HubVersion}
SetupIconFile=studio.ico
UninstallDisplayIcon={app}\{#AppExe}
UninstallDisplayName={#AppName}
Compression=lzma2/max
WizardStyle=modern
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
CloseApplications=no
VersionInfoVersion={#HubVersion}
VersionInfoProductName={#AppName}

[Messages]
WizardSelectComponents=Which apps do you want?
SelectComponentsDesc=You can run this again later to add another.
SelectComponentsLabel2=GORILLAGEAR Studio finds your apps and opens them. Tick the apps to install with it. Unticking one doesn't remove it if you have it already.
FinishedHeadingLabel=GORILLAGEAR Studio is ready
FinishedLabelNoIcons=You'll find it, and each app, in the Start menu.
FinishedLabel=You'll find it, and each app, in the Start menu.

[Types]
Name: "apps"; Description: "Apps"; Flags: iscustom

[Components]
Name: "hub"; Description: "GORILLAGEAR Studio {#HubVersion}"; Types: apps; Flags: fixed
Name: "piprompter"; Description: "PiPrompter {#PiPrompterVersion}: a teleprompter that follows your voice"; Types: apps; ExtraDiskSpaceRequired: 450000000
Name: "multicam"; Description: "Multicam {#MulticamVersion}: see, record and switch all your cameras"; Types: apps; ExtraDiskSpaceRequired: 100000000
Name: "anysync"; Description: "AnySync {#AnySyncVersion}: lines up your footage and sound"; Types: apps; ExtraDiskSpaceRequired: 500000000

[Tasks]
Name: "desktopicon"; Description: "Put GORILLAGEAR Studio on the desktop"; Flags: unchecked

[Files]
Source: "..\dist\gorillagear-studio.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\LICENSE"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\NOTICE.md"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\internal\hub\web\fonts\*.txt"; DestDir: "{app}\fonts"; Flags: ignoreversion
; the apps' own Setup files: unpacked one at a time, and only for an app that was ticked
Source: "{#PiPrompterSetup}"; DestName: "piprompter-setup.exe"; Flags: dontcopy nocompression
Source: "{#MulticamSetup}"; DestName: "multicam-setup.exe"; Flags: dontcopy nocompression
Source: "{#AnySyncSetup}"; DestName: "anysync-setup.exe"; Flags: dontcopy nocompression

[Icons]
Name: "{autoprograms}\{#AppName}"; Filename: "{app}\{#AppExe}"; Parameters: "--installed"
Name: "{autodesktop}\{#AppName}"; Filename: "{app}\{#AppExe}"; Parameters: "--installed"; Tasks: desktopicon

[Run]
Filename: "{app}\{#AppExe}"; Parameters: "--installed"; Description: "Open {#AppName}"; Flags: nowait postinstall skipifsilent

[UninstallRun]
Filename: "{sys}\taskkill.exe"; Parameters: "/F /IM {#AppExe}"; Flags: runhidden; RunOnceId: "Close"

[UninstallDelete]
Type: files; Name: "{localappdata}\GorillaGear\Studio\apps\hub.json"
Type: files; Name: "{localappdata}\GorillaGear\Studio\running\hub.json"

[Code]
const
  Uninstalls = 'Software\Microsoft\Windows\CurrentVersion\Uninstall';

var
  Problems: String;

{ The version of an app that is installed, by the name Windows lists it under ('' if it isn't) }
function InstalledVersion(Name: String): String;
var
  Keys: TArrayOfString;
  I: Integer;
  Shown: String;
begin
  Result := '';
  if RegGetSubkeyNames(HKEY_CURRENT_USER, Uninstalls, Keys) then
    for I := 0 to GetArrayLength(Keys) - 1 do
      if RegQueryStringValue(HKEY_CURRENT_USER, Uninstalls + '\' + Keys[I], 'DisplayName', Shown) then
        if (Shown = Name) or (Pos(Name + ' ', Shown) = 1) then
          RegQueryStringValue(HKEY_CURRENT_USER, Uninstalls + '\' + Keys[I], 'DisplayVersion', Result);
end;

function IsNewer(Has, Ours: String): Boolean;
var
  A, B: Int64;
begin
  Result := StrToVersion(Has, A) and StrToVersion(Ours, B) and (ComparePackedVersion(A, B) > 0);
end;

function IsOpen(Component: String): Boolean;
begin
  if Component = 'piprompter' then
    Result := CheckForMutexes('PiPrompterRunning')
  else if Component = 'multicam' then
    Result := CheckForMutexes('MulticamViewerRunning')
  else
    Result := FindWindowByWindowName('AnySync') <> 0;
end;

procedure Install(Component, Name, ListedAs, Version, Arguments: String);
var
  Has, Setup: String;
  Code: Integer;
begin
  if not WizardIsComponentSelected(Component) then
    Exit;
  Has := InstalledVersion(ListedAs);
  if (Has <> '') and IsNewer(Has, Version) then
  begin
    Log(Name + ' ' + Has + ' is newer than ' + Version + ': left alone');
    Exit;
  end;
  while IsOpen(Component) do
    if WizardSilent or (MsgBox(Name + ' is open. Close it, then press OK. Cancel leaves it as it is.', mbInformation, MB_OKCANCEL) = IDCANCEL) then
    begin
      Log(Name + ' is open: left alone');
      Problems := Problems + #13#10 + Name + ' was open, so it was left as it is.';
      Exit;
    end;
  WizardForm.StatusLabel.Caption := 'Installing ' + Name + '. This can take a minute.';
  WizardForm.FilenameLabel.Caption := '';
  WizardForm.Refresh;
  Setup := Component + '-setup.exe';
  ExtractTemporaryFile(Setup);
  Setup := ExpandConstant('{tmp}\') + Setup;
  if not Exec(Setup, Arguments, '', SW_SHOWNORMAL, ewWaitUntilTerminated, Code) then
    Problems := Problems + #13#10 + Name + ' could not be installed: ' + SysErrorMessage(Code)
  else if Code <> 0 then
    Problems := Problems + #13#10 + Name + ' was not installed (code ' + IntToStr(Code) + '). If you had it already, it is as it was.';
  Log(Name + ' ' + Version + ': code ' + IntToStr(Code));
  DeleteFile(Setup);
end;

{ The hub holds nothing that could be lost, so an open one is simply ended }
function PrepareToInstall(var NeedsRestart: Boolean): String;
var
  Code: Integer;
begin
  Result := '';
  if FileExists(ExpandConstant('{app}\{#AppExe}')) then
  begin
    Exec(ExpandConstant('{sys}\taskkill.exe'), '/F /IM {#AppExe}', '', SW_HIDE, ewWaitUntilTerminated, Code);
    Sleep(500);
  end;
end;

procedure CurStepChanged(CurStep: TSetupStep);
var
  Quiet: String;
begin
  if CurStep <> ssPostInstall then
    Exit;
  Quiet := '/VERYSILENT /SUPPRESSMSGBOXES /NORESTART';
  Install('piprompter', 'PiPrompter', 'PiPrompter', '{#PiPrompterVersion}', Quiet);
  Install('multicam', 'Multicam', 'Multicam Viewer', '{#MulticamVersion}', Quiet + ' /NOLAUNCH=1');
  Install('anysync', 'AnySync', 'AnySync', '{#AnySyncVersion}', '/S');
  if (Problems <> '') and not WizardSilent then
    MsgBox('GORILLAGEAR Studio is installed, but not everything you ticked:' + #13#10 + Problems + #13#10#13#10 + 'Run this Setup again to try once more.', mbInformation, MB_OK);
end;

procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
begin
  if (CurUninstallStep = usPostUninstall) and not UninstallSilent then
    MsgBox('Your apps are still here, with everything you made in them. Windows Settings, Apps removes each one by itself.', mbInformation, MB_OK);
end;
