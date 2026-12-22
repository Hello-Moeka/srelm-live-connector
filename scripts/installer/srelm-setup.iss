; Srelm B站玩法连接器覆盖式安装脚本（Inno Setup 6）
; 默认打包底座 + 全部 2 个内置插件，并在覆盖升级时严格保留用户登录态、配置与插件数据。

#ifndef AppVersion
  #define AppVersion "1.4.6"
#endif
#ifndef ChainPluginVersion
  #define ChainPluginVersion "1.1.19"
#endif
#ifndef LeafPluginVersion
  #define LeafPluginVersion "1.0.16"
#endif
#ifndef BombPluginVersion
  #define BombPluginVersion "1.0.5"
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
Name: "full"; Description: "完整安装（推荐：主程序 + 全部 3 款免费互动玩法）"
Name: "baseonly"; Description: "只安装/升级主程序（保留你原有的玩法和数据）"
Name: "custom"; Description: "自己勾选要装的内容"; Flags: iscustom

[Components]
Name: "core"; Description: "Srelm B站玩法连接器 主程序 (v{#AppVersion})"; Types: full baseonly custom; Flags: fixed
Name: "plugins"; Description: "免费内置互动玩法"; Types: full
Name: "plugins\chain"; Description: "把你电脑锁起来 - 锁键鼠整蛊 (v{#ChainPluginVersion})"; Types: full
Name: "plugins\leaf"; Description: "我爱捡叶子 - 休闲互动小游戏 (v{#LeafPluginVersion})"; Types: full
Name: "plugins\bomb"; Description: "数字炸弹 - 桌游/连麦联机 (v{#BombPluginVersion})"; Types: full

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
Source: "{#StageDir}\plugins\README.txt"; DestDir: "{app}\plugins"; Components: core; Flags: onlyifdoesntexist uninsneveruninstall

; 首次安装默认开启全部 2 个插件；覆盖升级绝不覆盖用户已有 config.json
Source: "{#StageDir}\config.json"; DestDir: "{app}"; Components: core; Flags: onlyifdoesntexist uninsneveruninstall

; 3 个内置插件（按组件安装或升级，绝不触碰 plugin-data、logs、session.dat 与第三方插件，且不降级线上已热更新的高版本）
Source: "{#StageDir}\plugins\Srelm锁链整蛊\*"; DestDir: "{app}\plugins\Srelm锁链整蛊"; Components: plugins\chain; Flags: ignoreversion recursesubdirs createallsubdirs; Check: ShouldInstallPlugin('Srelm锁链整蛊', '{#ChainPluginVersion}')
Source: "{#StageDir}\plugins\捡叶子模拟器\*"; DestDir: "{app}\plugins\捡叶子模拟器"; Components: plugins\leaf; Flags: ignoreversion recursesubdirs createallsubdirs; Check: ShouldInstallPlugin('捡叶子模拟器', '{#LeafPluginVersion}')
Source: "{#StageDir}\plugins\数字炸弹\*"; DestDir: "{app}\plugins\数字炸弹"; Components: plugins\bomb; Flags: ignoreversion recursesubdirs createallsubdirs; Check: ShouldInstallPlugin('数字炸弹', '{#BombPluginVersion}')

[Icons]
Name: "{autoprograms}\Srelm B站玩法连接器"; Filename: "{app}\SrelmB站玩法连接器.exe"
Name: "{autodesktop}\Srelm B站玩法连接器"; Filename: "{app}\SrelmB站玩法连接器.exe"; Tasks: desktopicon

[Run]
Filename: "{app}\SrelmB站玩法连接器.exe"; Description: "{cm:LaunchProgram,Srelm B站玩法连接器}"; Flags: nowait postinstall skipifsilent

[UninstallDelete]
; 仅清理在线自更新产生的旧主程序备份与临时残留，绝不触碰 config.json、session.dat、plugin-data 与 logs。
Type: files; Name: "{app}\SrelmB站玩法连接器.exe.old"
Type: files; Name: "{app}\.update-resume.json"
Type: files; Name: "{app}\.update-write-test-*"
Type: filesandordirs; Name: "{app}\.update-cache"
Type: filesandordirs; Name: "{app}\.base-update-staging-*"
Type: filesandordirs; Name: "{app}\.base-rollback-*"

[Code]
function EscapePsSingleQuote(const S: string): string;
begin
  Result := S;
  StringChangeEx(Result, '''', '''''', True);
end;

function AppDirPrefix(): string;
begin
  Result := AddBackslash(ExpandConstant('{app}'));
end;

function AnyTargetProcessRunning(): Boolean;
var
  ResultCode: Integer;
  Prefix, Cmd: string;
begin
  Result := False;
  Prefix := EscapePsSingleQuote(AppDirPrefix());
  Cmd :=
    '-NoProfile -NonInteractive -WindowStyle Hidden -Command ' +
    '"$p = ''' + Prefix + '''; ' +
    '$self = $PID; ' +
    '$parent = (Get-CimInstance Win32_Process -Filter (''ProcessId='' + $self) -ErrorAction SilentlyContinue).ParentProcessId; ' +
    '$hit = Get-CimInstance Win32_Process -ErrorAction SilentlyContinue | Where-Object { ' +
    '$_.ProcessId -ne $self -and $_.ProcessId -ne $parent -and $_.ExecutablePath -and ' +
    '$_.ExecutablePath.StartsWith($p, [System.StringComparison]::OrdinalIgnoreCase) }; ' +
    'if ($hit) { exit 0 } else { exit 1 }"';
  if Exec('powershell.exe', Cmd, '', SW_HIDE, ewWaitUntilTerminated, ResultCode) then
    Result := (ResultCode = 0);
end;

procedure KillAllTargetProcesses();
var
  ResultCode: Integer;
  Prefix, Cmd: string;
begin
  Prefix := EscapePsSingleQuote(AppDirPrefix());
  Cmd :=
    '-NoProfile -NonInteractive -WindowStyle Hidden -Command ' +
    '"$p = ''' + Prefix + '''; ' +
    '$self = $PID; ' +
    '$parent = (Get-CimInstance Win32_Process -Filter (''ProcessId='' + $self) -ErrorAction SilentlyContinue).ParentProcessId; ' +
    'Get-CimInstance Win32_Process -ErrorAction SilentlyContinue | Where-Object { ' +
    '$_.ProcessId -ne $self -and $_.ProcessId -ne $parent -and $_.ExecutablePath -and ' +
    '$_.ExecutablePath.StartsWith($p, [System.StringComparison]::OrdinalIgnoreCase) } | ' +
    'ForEach-Object { Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue }"';
  Exec('powershell.exe', Cmd, '', SW_HIDE, ewWaitUntilTerminated, ResultCode);
end;

function ParseVersionTuple(const Ver: string; var Major, Minor, Patch: Integer; var IsPreRelease: Boolean): Boolean;
var
  Clean, Part: string;
  Dot1, Dot2, DashPos, PlusPos: Integer;
begin
  Result := False;
  Major := 0; Minor := 0; Patch := 0; IsPreRelease := False;
  Clean := Trim(Ver);
  if (Length(Clean) > 0) and ((Clean[1] = 'v') or (Clean[1] = 'V')) then
    Delete(Clean, 1, 1);
  PlusPos := Pos('+', Clean);
  if PlusPos > 0 then
    Clean := Copy(Clean, 1, PlusPos - 1);
  DashPos := Pos('-', Clean);
  if DashPos > 0 then
  begin
    IsPreRelease := True;
    Clean := Copy(Clean, 1, DashPos - 1);
  end;
  Dot1 := Pos('.', Clean);
  if Dot1 = 0 then Exit;
  Part := Copy(Clean, 1, Dot1 - 1);
  Major := StrToIntDef(Part, -1);
  Delete(Clean, 1, Dot1);
  Dot2 := Pos('.', Clean);
  if Dot2 > 0 then
  begin
    Minor := StrToIntDef(Copy(Clean, 1, Dot2 - 1), -1);
    Patch := StrToIntDef(Copy(Clean, Dot2 + 1, Length(Clean) - Dot2), -1);
  end
  else
  begin
    Minor := StrToIntDef(Clean, -1);
    Patch := 0;
  end;
  Result := (Major >= 0) and (Minor >= 0) and (Patch >= 0);
end;

function CompareVersionTuples(const A, B: string): Integer;
var
  AMaj, AMin, APatch, BMaj, BMin, BPatch: Integer;
  APre, BPre: Boolean;
begin
  Result := 0;
  if (not ParseVersionTuple(A, AMaj, AMin, APatch, APre)) or
     (not ParseVersionTuple(B, BMaj, BMin, BPatch, BPre)) then
    Exit;
  if AMaj <> BMaj then begin if AMaj > BMaj then Result := 1 else Result := -1; Exit; end;
  if AMin <> BMin then begin if AMin > BMin then Result := 1 else Result := -1; Exit; end;
  if APatch <> BPatch then begin if APatch > BPatch then Result := 1 else Result := -1; Exit; end;
  if APre <> BPre then begin if APre then Result := -1 else Result := 1; Exit; end;
end;

function ExtractJsonStringField(const Content, Key: string): string;
var
  I, Len, Depth: Integer;
  InStr, Escaped, ExpectKey: Boolean;
  CurKey, Val: string;
begin
  Result := '';
  Len := Length(Content);
  Depth := 0;
  InStr := False;
  Escaped := False;
  ExpectKey := False;
  I := 1;
  while I <= Len do
  begin
    if InStr then
    begin
      if Escaped then
        Escaped := False
      else if Content[I] = '\' then
        Escaped := True
      else if Content[I] = '"' then
        InStr := False;
      Inc(I);
      Continue;
    end;
    if Content[I] = '{' then
    begin
      Inc(Depth);
      if Depth = 1 then ExpectKey := True;
      Inc(I);
    end
    else if Content[I] = '}' then
    begin
      if Depth > 0 then Dec(Depth);
      ExpectKey := False;
      Inc(I);
    end
    else if Content[I] = '[' then
    begin
      Inc(Depth);
      ExpectKey := False;
      Inc(I);
    end
    else if Content[I] = ']' then
    begin
      if Depth > 0 then Dec(Depth);
      Inc(I);
    end
    else if (Depth = 1) and (Content[I] = ',') then
    begin
      ExpectKey := True;
      Inc(I);
    end
    else if (Depth = 1) and ExpectKey and (Content[I] = '"') then
    begin
      ExpectKey := False;
      CurKey := '';
      Inc(I);
      Escaped := False;
      while I <= Len do
      begin
        if Escaped then begin CurKey := CurKey + Content[I]; Escaped := False; end
        else if Content[I] = '\' then Escaped := True
        else if Content[I] = '"' then begin Inc(I); Break; end
        else CurKey := CurKey + Content[I];
        Inc(I);
      end;
      while (I <= Len) and ((Content[I] = ' ') or (Content[I] = #9) or (Content[I] = #13) or (Content[I] = #10)) do
        Inc(I);
      if (I <= Len) and (Content[I] = ':') then
      begin
        Inc(I);
        while (I <= Len) and ((Content[I] = ' ') or (Content[I] = #9) or (Content[I] = #13) or (Content[I] = #10)) do
          Inc(I);
        if (CurKey = Key) and (I <= Len) and (Content[I] = '"') then
        begin
          Val := '';
          Inc(I);
          Escaped := False;
          while I <= Len do
          begin
            if Escaped then begin Val := Val + Content[I]; Escaped := False; end
            else if Content[I] = '\' then Escaped := True
            else if Content[I] = '"' then begin Result := Val; Exit; end
            else Val := Val + Content[I];
            Inc(I);
          end;
          Exit;
        end;
      end;
    end
    else if Content[I] = '"' then
    begin
      InStr := True;
      Escaped := False;
      Inc(I);
    end
    else
      Inc(I);
  end;
end;

function ShouldInstallPlugin(const PluginDirName, BundledVersion: string): Boolean;
var
  ManifestPath, InstalledVer: string;
  RawAnsi: AnsiString;
begin
  Result := True;
  ManifestPath := AddBackslash(ExpandConstant('{app}')) + 'plugins\' + PluginDirName + '\plugin.json';
  if not FileExists(ManifestPath) then Exit;
  if not LoadStringFromFile(ManifestPath, RawAnsi) then Exit;
  InstalledVer := ExtractJsonStringField(string(RawAnsi), 'version');
  if (InstalledVer <> '') and (CompareVersionTuples(InstalledVer, BundledVersion) > 0) then
    Result := False;
end;

function InitializeUninstall(): Boolean;
begin
  Result := True;
  if AnyTargetProcessRunning() then
  begin
    if not UninstallSilent() then
    begin
      if MsgBox(
        '检测到 Srelm 底座或插件仍在运行。' + #13#10 + #13#10 +
        '点击“确定”将停止相关进程并继续卸载（您的 config.json、session.dat 与 plugin-data 将保留，不会被删除）。',
        mbConfirmation,
        MB_OKCANCEL
      ) = IDCANCEL then
      begin
        Result := False;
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
      if not UninstallSilent() then
        MsgBox('无法自动关闭正在运行的 Srelm 进程，请手动退出后再卸载。', mbError, MB_OK);
      Result := False;
      Exit;
    end;
  end;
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
