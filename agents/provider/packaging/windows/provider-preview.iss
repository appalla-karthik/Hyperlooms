; Private Windows x64 preview. This installs a local-only agent console, not an
; enrolled or workload-enabled provider. The CI artifact is intentionally unsigned.
#ifndef PackageVersion
  #define PackageVersion "0.12.0-private"
#endif

[Setup]
AppId={{D6B89261-8557-477A-BE94-CA6EF2691D23}
AppName=Hyperlooms Provider
AppVersion={#PackageVersion}
AppVerName=Hyperlooms Provider {#PackageVersion} (private preview)
AppPublisher=Hyperlooms
DefaultDirName={localappdata}\Programs\Hyperlooms Provider
DefaultGroupName=Hyperlooms Provider
DisableProgramGroupPage=yes
PrivilegesRequired=lowest
ArchitecturesAllowed=x64os
ArchitecturesInstallIn64BitMode=x64os
OutputBaseFilename=Hyperlooms-Provider-Private-Preview-{#PackageVersion}-windows-x64
Compression=lzma2
SolidCompression=yes
WizardStyle=modern
SetupLogging=yes
UninstallDisplayIcon={app}\hyperlooms-launcher.exe
CloseApplications=yes

[Files]
Source: "{#SourcePath}..\..\dist\hyperlooms-agent-windows-amd64.exe"; DestDir: "{app}"; DestName: "hyperlooms-agent.exe"; Flags: ignoreversion
Source: "{#SourcePath}..\..\dist\hyperlooms-launcher-windows-amd64.exe"; DestDir: "{app}"; DestName: "hyperlooms-launcher.exe"; Flags: ignoreversion

[Tasks]
Name: autostart; Description: "Start the provider agent in the background when I sign in"; GroupDescription: "Startup:"; Flags: unchecked

[Icons]
Name: "{group}\Hyperlooms Provider"; Filename: "{app}\hyperlooms-launcher.exe"
Name: "{group}\Uninstall Hyperlooms Provider"; Filename: "{uninstallexe}"
Name: "{userstartup}\Hyperlooms Provider"; Filename: "{app}\hyperlooms-launcher.exe"; Parameters: "--background"; Tasks: autostart

[Run]
Filename: "{app}\hyperlooms-launcher.exe"; Description: "Open the local provider console"; Flags: postinstall nowait skipifsilent
