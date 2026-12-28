; GORILLAGEAR Studio for Windows in one Setup file: the hub, and whichever of its parts the person ticks.
; Run by packaging/build.py, which says where the parts' own Setup files are and which versions they hold.
;
; Each part is a program of its own, and its own Setup is inside and runs quietly. What the person sees is one app: the parts get no
; icons and no lines in Windows' list of apps, and are updated and removed with Studio. A part that is newer already is left alone,
; and nothing is changed while one is recording, copying or uploading. For one person, so no administrator is asked for.
;
; Studio's Update button runs this with /SILENT /RELAUNCH=1, and /GOBACK=1 to put an older version back.

#define AppName "GORILLAGEAR Studio"
#define AppExe "gorillagear-studio.exe"
#define Premiere "{localappdata}\GorillaGear\Studio\premiere"
#define Panel "{userappdata}\Adobe\CEP\extensions\uk.gorillagear.studio.premiere"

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
; has Windows draw icons again, or it goes on showing the ones of the version before
ChangesAssociations=yes
VersionInfoVersion={#HubVersion}
VersionInfoProductName={#AppName}

[Messages]
WizardSelectComponents=Which parts do you want?
SelectComponentsDesc=You can run this again later to add another.
SelectComponentsLabel2=They all open inside GORILLAGEAR Studio. Any you have already are updated, and keep their settings and recordings. Unticking one doesn't remove it.
FinishedHeadingLabel=GORILLAGEAR Studio is ready
FinishedLabelNoIcons=You'll find it in the Start menu. Everything you picked is inside it.
FinishedLabel=You'll find it in the Start menu. Everything you picked is inside it.
ConfirmUninstall=Remove %1 and all its parts? Your scripts, recordings, projects and settings are kept.

[Types]
Name: "apps"; Description: "Parts"; Flags: iscustom

[Components]
Name: "hub"; Description: "GORILLAGEAR Studio {#HubVersion}"; Types: apps; Flags: fixed
Name: "piprompter"; Description: "Prompter (PiPrompter {#PiPrompterVersion}): a teleprompter that follows your voice"; Types: apps; ExtraDiskSpaceRequired: 450000000
Name: "multicam"; Description: "Cameras and Lights (Multicam {#MulticamVersion}): see, record and switch all your cameras"; Types: apps; ExtraDiskSpaceRequired: 100000000
Name: "anysync"; Description: "Sync (AnySync {#AnySyncVersion}): lines up your footage and sound"; Types: apps; ExtraDiskSpaceRequired: 500000000
; no Types, so it starts unticked
Name: "premiere"; Description: "Editing in Premiere Pro: lets an AI you connect edit a copy of your timeline, after your yes"

[Tasks]
Name: "desktopicon"; Description: "Put GORILLAGEAR Studio on the desktop"; Flags: unchecked

[Files]
Source: "..\dist\gorillagear-studio.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\LICENSE"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\NOTICE.md"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\internal\hub\web\fonts\*.txt"; DestDir: "{app}\fonts"; Flags: ignoreversion
; what each part says about itself, copied to {app}\Parts once it is in (see Tidy)
Source: "..\dist\parts\*.json"; Flags: dontcopy
; the parts' own Setup files: unpacked one at a time, and only for a part that was ticked
Source: "{#PiPrompterSetup}"; DestName: "piprompter-setup.exe"; Flags: dontcopy nocompression
Source: "{#MulticamSetup}"; DestName: "multicam-setup.exe"; Flags: dontcopy nocompression
Source: "{#AnySyncSetup}"; DestName: "anysync-setup.exe"; Flags: dontcopy nocompression
; the program that talks to Premiere, and Studio's panel in Premiere. The panel is signed, so Adobe's own settings are left alone,
; and nothing may be added to it or changed
Source: "..\dist\premiere\program\*"; DestDir: "{#Premiere}"; Components: premiere; Flags: ignoreversion recursesubdirs
Source: "..\dist\premiere\panel\*"; DestDir: "{#Panel}"; Components: premiere; Flags: ignoreversion recursesubdirs

[InstallDelete]
Type: filesandordirs; Name: "{#Premiere}"; Components: premiere
Type: filesandordirs; Name: "{#Panel}"; Components: premiere

[Icons]
; the ID is the one Studio gives its windows (internal/hub/hub.go), so the taskbar shows them as this app and not as the browser
Name: "{autoprograms}\{#AppName}"; Filename: "{app}\{#AppExe}"; Parameters: "--installed"; AppUserModelID: "GORILLAGEAR.Studio"
Name: "{autodesktop}\{#AppName}"; Filename: "{app}\{#AppExe}"; Parameters: "--installed"; AppUserModelID: "GORILLAGEAR.Studio"; Tasks: desktopicon

[Run]
Filename: "{app}\{#AppExe}"; Parameters: "--installed"; Description: "Open {#AppName}"; Flags: nowait postinstall skipifsilent

[UninstallRun]
Filename: "{sys}\taskkill.exe"; Parameters: "/F /IM {#AppExe}"; Flags: runhidden; RunOnceId: "Close"

[UninstallDelete]
; what passes between the two. The titles it made stay, in "premiere titles": the person's projects use them
Type: filesandordirs; Name: "{%USERPROFILE}\.gorillagear-premiere"
Type: filesandordirs; Name: "{app}\Parts"
Type: filesandordirs; Name: "{localappdata}\GorillaGear\Studio\update"
Type: files; Name: "{localappdata}\GorillaGear\Studio\apps\hub.json"
Type: files; Name: "{localappdata}\GorillaGear\Studio\running\hub.json"

[Code]
const
  Uninstalls = 'Software\Microsoft\Windows\CurrentVersion\Uninstall';
  StillBusy = 'A part of GORILLAGEAR Studio is in the middle of something: recording, running a script, copying or uploading. Nothing was changed. Try again once it has finished.';

var
  Problems: String;

{ Where Windows keeps its line for an app, by the name it is listed under ('' if it isn't) }
function Listed(Name: String): String;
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
          Result := Uninstalls + '\' + Keys[I];
end;

function InstalledVersion(Name: String): String;
begin
  Result := '';
  if Listed(Name) <> '' then
    RegQueryStringValue(HKEY_CURRENT_USER, Listed(Name), 'DisplayVersion', Result);
end;

function Asked(Name: String): Boolean;
begin
  Result := ExpandConstant('{param:' + Name + '|0}') = '1';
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

{ A part that is in belongs to Studio: no icon or line in Windows' list of its own }
procedure Tidy(Component, ListedAs: String);
begin
  DeleteFile(ExpandConstant('{userprograms}\') + ListedAs + '.lnk');
  DeleteFile(ExpandConstant('{userdesktop}\') + ListedAs + '.lnk');
  if Listed(ListedAs) <> '' then
    RegWriteDWordValue(HKEY_CURRENT_USER, Listed(ListedAs), 'SystemComponent', 1);
  ExtractTemporaryFile(Component + '.json');
  ForceDirectories(ExpandConstant('{app}\Parts'));
  if not FileCopy(ExpandConstant('{tmp}\') + Component + '.json', ExpandConstant('{app}\Parts\') + Component + '.json', False) then
    Log(Component + '.json could not be put in Parts');
end;

procedure Install(Component, Name, ListedAs, Version, Arguments: String);
var
  Has, Setup: String;
  Code: Integer;
begin
  if not WizardIsComponentSelected(Component) then
    Exit;
  Has := InstalledVersion(ListedAs);
  if (Has <> '') and ((IsNewer(Has, Version) and not Asked('GOBACK')) or (WizardSilent and (Has = Version))) then
  begin
    Log(Name + ' ' + Has + ' is there already, and this has ' + Version + ': left alone');
    Tidy(Component, ListedAs);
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
    Problems := Problems + #13#10 + Name + ' was not installed (code ' + IntToStr(Code) + '). If you had it already, it is as it was.'
  else
    Tidy(Component, ListedAs);
  Log(Name + ' ' + Version + ': code ' + IntToStr(Code));
  DeleteFile(Setup);
end;

{ The hub holds nothing that could be lost, so an open one is simply ended, with its program for Premiere. It goes first, or it would start its parts again }
procedure EndHub;
var
  Code: Integer;
begin
  Exec(ExpandConstant('{sys}\taskkill.exe'), '/F /IM {#AppExe} /IM studio-premiere.exe', '', SW_HIDE, ewWaitUntilTerminated, Code);
  Sleep(500);
end;

{ An update came from a page that is still open: this gives it a hub again, without a second window }
procedure StartHub;
var
  Code: Integer;
begin
  if FileExists(ExpandConstant('{app}\{#AppExe}')) then
    Exec(ExpandConstant('{app}\{#AppExe}'), '--installed --updated=-1', '', SW_SHOWNORMAL, ewNoWait, Code);
end;

{ Asks the parts that are open to close. False if one is in the middle of something: then all of them are as they were. One from
  before Studio could ask is left for the person to close (see Install) }
function PartsClosed(Program_: String): Boolean;
var
  Code: Integer;
begin
  Result := not Exec(Program_, '--close-parts', '', SW_HIDE, ewWaitUntilTerminated, Code) or (Code <> 3);
  Log('closing the parts: code ' + IntToStr(Code));
end;

function PrepareToInstall(var NeedsRestart: Boolean): String;
begin
  Result := '';
  if FileExists(ExpandConstant('{app}\{#AppExe}')) then
    EndHub;
  ExtractTemporaryFile('{#AppExe}');
  if PartsClosed(ExpandConstant('{tmp}\{#AppExe}')) then
    Exit;
  Result := StillBusy;
  if not Asked('RELAUNCH') then
    StartHub;
end;

{ However it went, there is a Studio to come back to }
procedure DeinitializeSetup();
begin
  if Asked('RELAUNCH') then
    StartHub;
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
    MsgBox('GORILLAGEAR Studio is installed, but not everything you picked:' + #13#10 + Problems + #13#10#13#10 + 'Run this Setup again to try once more.', mbInformation, MB_OK);
end;

function InitializeUninstall(): Boolean;
begin
  EndHub;
  Result := PartsClosed(ExpandConstant('{app}\{#AppExe}'));
  if not Result and not UninstallSilent then
    MsgBox(StillBusy, mbInformation, MB_OK);
end;

{ The parts go with Studio, each by its own uninstaller, which keeps what the person made }
procedure Remove(Component, ListedAs, Quiet: String);
var
  Command: String;
  Code: Integer;
begin
  if not FileExists(ExpandConstant('{app}\Parts\') + Component + '.json') or (Listed(ListedAs) = '') then
    Exit;
  if RegQueryStringValue(HKEY_CURRENT_USER, Listed(ListedAs), 'UninstallString', Command) then
    Exec('>', Command + ' ' + Quiet, '', SW_HIDE, ewWaitUntilTerminated, Code);
  Log(ListedAs + ' removed: code ' + IntToStr(Code));
end;

procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
begin
  if CurUninstallStep = usUninstall then
  begin
    Remove('piprompter', 'PiPrompter', '/VERYSILENT /SUPPRESSMSGBOXES /NORESTART');
    Remove('multicam', 'Multicam Viewer', '/VERYSILENT /SUPPRESSMSGBOXES /NORESTART');
    Remove('anysync', 'AnySync', '/S');
  end
  else if (CurUninstallStep = usPostUninstall) and not UninstallSilent then
    MsgBox('GORILLAGEAR Studio and its parts are removed. Everything you made is still here: your scripts, recordings, projects and settings.', mbInformation, MB_OK);
end;
