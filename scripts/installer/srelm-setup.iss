; Srelm B站玩法连接器覆盖式安装脚本（Inno Setup 6）
; 默认打包底座 + 全部 3 个内置插件，并在覆盖升级时严格保留用户登录态、配置与插件数据。

#ifndef AppVersion
  #define AppVersion "1.2.12"
#endif
#ifndef ChainPluginVersion
  #define ChainPluginVersion "1.1.7"
#endif
#ifndef LeafPluginVersion
  #define LeafPluginVersion "1.0.1"
#endif
#ifndef MonopolyPluginVersion
  #define MonopolyPluginVersion "1.0.1"
#endif
#ifndef StageDir
  #define StageDir "..\..\dist\.installer-staging"
#endif
#ifndef OutputDir
  #define OutputDir "..\..\dist"
#endif
#ifndef IconFile
  #define IconFile "..\..\cmd\gui-wails\build\windows\icon.ico"
#endif
#ifndef LicenseFile
  #define LicenseFile "..\..\LICENSE"
#endif
#ifndef ChineseIslFile
  #define ChineseIslFile "ChineseSimplified.isl"
#endif

[Setup]
AppId={{8E4C7A2B-6F91-4D3E-A5C2-1B9E8F74D2A1}
AppName=Srelm B站玩法连接器
AppVersion={#AppVersion}
AppVerName=Srelm B站玩法连接器 v{#AppVersion}
AppPublisher=Srelm
DefaultDirName={autopf}\SrelmB站玩法连接器
DefaultGroupName=Srelm B站玩法连接器
PrivilegesRequired=lowest
UsePreviousAppDir=yes
UsePreviousSetupType=yes
UsePreviousTasks=yes
DisableDirPage=no
DisableProgramGroupPage=yes
DisableReadyPage=no
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
OutputDir={#OutputDir}
OutputBaseFilename=SrelmB站玩法连接器-Setup-v{#AppVersion}
SetupIconFile={#IconFile}
UninstallDisplayIcon={app}\SrelmB站玩法连接器.exe
UninstallDisplayName=Srelm B站玩法连接器 v{#AppVersion}
Compression=lzma2/ultra64
SolidCompression=yes
WizardStyle=modern
CloseApplications=force
CloseApplicationsFilter=*.exe
RestartApplications=no
AllowNoIcons=yes

[Languages]
Name: "chinesesimplified"; MessagesFile: "{#ChineseIslFile}"

[Types]
Name: "full"; Description: "完整安装（底座 + 全部 3 个内置插件，推荐）"
Name: "baseonly"; Description: "仅安装/更新底座（保留现有插件不变）"
Name: "custom"; Description: "自定义安装"; Flags: iscustom

[Components]
Name: "core"; Description: "Srelm 直播底座主程序 (v{#AppVersion})"; Types: full baseonly custom; Flags: fixed
Name: "plugins"; Description: "内置玩法插件"; Types: full
Name: "plugins\chain"; Description: "Srelm 锁链整蛊 (v{#ChainPluginVersion})"; Types: full
Name: "plugins\leaf"; Description: "捡叶子模拟器 (v{#LeafPluginVersion})"; Types: full
Name: "plugins\monopoly"; Description: "直播间大富翁 (v{#MonopolyPluginVersion})"; Types: full

[Tasks]
Name: "desktopicon"; Description: "{cm:CreateDesktopIcon}"; GroupDescription: "{cm:AdditionalIcons}"

[Files]
; 底座核心程序与配套文档（覆盖更新）
Source: "{#StageDir}\SrelmB站玩法连接器.exe"; DestDir: "{app}"; Components: core; Flags: ignoreversion
Source: "{#StageDir}\README.md"; DestDir: "{app}"; Components: core; Flags: ignoreversion
Source: "{#StageDir}\LICENSE"; DestDir: "{app}"; Components: core; Flags: ignoreversion
Source: "{#StageDir}\OFL.txt"; DestDir: "{app}"; Components: core; Flags: ignoreversion
Source: "{#StageDir}\contracts\*"; DestDir: "{app}\contracts"; Components: core; Flags: ignoreversion recursesubdirs createallsubdirs
Source: "{#StageDir}\docs\*"; DestDir: "{app}\docs"; Components: core; Flags: ignoreversion recursesubdirs createallsubdirs
Source: "{#StageDir}\assets\*"; DestDir: "{app}\assets"; Components: core; Flags: ignoreversion recursesubdirs createallsubdirs
Source: "{#StageDir}\plugins\README.txt"; DestDir: "{app}\plugins"; Components: core; Flags: onlyifdoesntexist

; 首次安装默认开启全部 3 个插件；覆盖升级绝不覆盖用户已有 config.json
Source: "{#StageDir}\config.json"; DestDir: "{app}"; Components: core; Flags: onlyifdoesntexist

; 3 个内置插件（按组件安装或升级，绝不触碰 plugin-data、logs、session.dat 与第三方插件）
Source: "{#StageDir}\plugins\Srelm锁链整蛊\*"; DestDir: "{app}\plugins\Srelm锁链整蛊"; Components: plugins\chain; Flags: ignoreversion recursesubdirs createallsubdirs
Source: "{#StageDir}\plugins\捡叶子模拟器\*"; DestDir: "{app}\plugins\捡叶子模拟器"; Components: plugins\leaf; Flags: ignoreversion recursesubdirs createallsubdirs
Source: "{#StageDir}\plugins\srelm-monopoly\*"; DestDir: "{app}\plugins\srelm-monopoly"; Components: plugins\monopoly; Flags: ignoreversion recursesubdirs createallsubdirs

[Icons]
Name: "{autoprograms}\Srelm B站玩法连接器"; Filename: "{app}\SrelmB站玩法连接器.exe"
Name: "{autodesktop}\Srelm B站玩法连接器"; Filename: "{app}\SrelmB站玩法连接器.exe"; Tasks: desktopicon

[Run]
Filename: "{app}\SrelmB站玩法连接器.exe"; Description: "{cm:LaunchProgram,Srelm B站玩法连接器}"; Flags: nowait postinstall skipifsilent

[Code]
function IsImageRunning(const ImageName: string): Boolean;
var
  ResultCode: Integer;
begin
  Result := False;
  if Exec(
    ExpandConstant('{cmd}'),
    '/C tasklist /FO CSV /NH /FI "IMAGENAME eq ' + ImageName + '" 2>NUL | find /I "' + ImageName + '" >NUL',
    '',
    SW_HIDE,
    ewWaitUntilTerminated,
    ResultCode
  ) then
  begin
    Result := (ResultCode = 0);
  end;
end;

function AnyTargetProcessRunning(): Boolean;
begin
  Result :=
    IsImageRunning('SrelmB站玩法连接器.exe') or
    IsImageRunning('Srelm锁链整蛊.exe') or
    IsImageRunning('捡叶子模拟器.exe') or
    IsImageRunning('srelm-monopoly.exe');
end;

procedure KillTargetProcess(const ImageName: string);
var
  ResultCode: Integer;
begin
  Exec(
    ExpandConstant('{cmd}'),
    '/C taskkill /F /T /IM "' + ImageName + '" >NUL 2>&1',
    '',
    SW_HIDE,
    ewWaitUntilTerminated,
    ResultCode
  );
end;

procedure KillAllTargetProcesses();
begin
  KillTargetProcess('SrelmB站玩法连接器.exe');
  KillTargetProcess('Srelm锁链整蛊.exe');
  KillTargetProcess('捡叶子模拟器.exe');
  KillTargetProcess('srelm-monopoly.exe');
end;

function PrepareToInstall(var NeedsRestart: Boolean): String;
var
  MsgRes: Integer;
begin
  Result := '';
  if AnyTargetProcessRunning() then
  begin
    if not WizardSilent() then
    begin
      MsgRes := MsgBox(
        '检测到 Srelm 底座或内置插件正在运行。' + #13#10 + #13#10 +
        '点击“确定”将自动关闭旧版进程并继续覆盖升级，升级过程会完整保留您的 B 站登录态 (session.dat)、配置 (config.json) 和插件数据 (plugin-data)。' + #13#10 +
        '点击“取消”将中止本次安装。',
        mbConfirmation,
        MB_OKCANCEL
      );
      if MsgRes = IDCANCEL then
      begin
        Result := '用户取消了安装（旧版进程仍在运行）。';
        Exit;
      end;
    end;

    KillAllTargetProcesses();
    Sleep(600);

    if AnyTargetProcessRunning() then
    begin
      KillAllTargetProcesses();
      Sleep(800);
    end;

    if AnyTargetProcessRunning() then
    begin
      Result := '无法自动关闭正在运行的 Srelm 底座或插件进程，请手动退出程序后再试。';
      Exit;
    end;
  end;
end;

function UpdateReadyMemo(Space, NewLine, MemoUserInfoInfo, MemoDirInfo, MemoTypeInfo, MemoComponentsInfo, MemoGroupInfo, MemoTasksInfo: string): string;
var
  AppDir: string;
  IsUpgrade: Boolean;
  UpgradeNote: string;
begin
  Result := '';
  AppDir := ExpandConstant('{app}');
  IsUpgrade :=
    FileExists(AddBackslash(AppDir) + 'SrelmB站玩法连接器.exe') or
    FileExists(AddBackslash(AppDir) + 'config.json') or
    FileExists(AddBackslash(AppDir) + 'session.dat');

  if MemoDirInfo <> '' then
    Result := Result + MemoDirInfo + NewLine + NewLine;

  if IsUpgrade then
  begin
    UpgradeNote :=
      '更新策略：' + NewLine +
      Space + '检测到目标目录已存在旧版安装，本次将执行【覆盖升级模式】：' + NewLine +
      Space + '• 自动保留已有 B 站登录态 (session.dat)、主配置 (config.json)、插件数据 (plugin-data)、日志 (logs) 与第三方插件' + NewLine +
      Space + '• 仅更新底座主程序、文档及已勾选的内置插件文件' + NewLine + NewLine;
    Result := Result + UpgradeNote;
  end;

  if MemoTypeInfo <> '' then
    Result := Result + MemoTypeInfo + NewLine + NewLine;
  if MemoComponentsInfo <> '' then
    Result := Result + MemoComponentsInfo + NewLine + NewLine;
  if MemoTasksInfo <> '' then
    Result := Result + MemoTasksInfo + NewLine + NewLine;
end;
