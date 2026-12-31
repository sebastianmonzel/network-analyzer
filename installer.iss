#ifndef MyAppVersion
#define MyAppVersion "0.0.0"
#endif

[Setup]
AppId={{B0E5D6C3-4A74-4E1B-9EAF-2C46CCF8B2B1}
AppName=Network Analyzer
AppVersion={#MyAppVersion}
AppPublisher=Sebastian Monzel
AppPublisherURL=https://github.com/sebastianmonzel/network-analyzer
DefaultDirName={autopf}\Network Analyzer
DefaultGroupName=Network Analyzer
OutputDir=Output
OutputBaseFilename=network-analyzer-installer
Compression=lzma2
SolidCompression=yes
PrivilegesRequired=lowest
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible

[Languages]
Name: "german"; MessagesFile: "compiler:Languages\German.isl"
Name: "english"; MessagesFile: "compiler:Default.isl"

[Files]
Source: "analyzer.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "agent.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "agent_update.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "README.md"; DestDir: "{app}"; Flags: ignoreversion
Source: "LICENSE.md"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
Name: "{group}\Network Analyzer"; Filename: "{app}\analyzer.exe"; WorkingDir: "{app}"
Name: "{group}\Network Analyzer Agent"; Filename: "{app}\agent.exe"; WorkingDir: "{app}"
Name: "{group}\Uninstall Network Analyzer"; Filename: "{uninstallexe}"

[Run]
Filename: "{app}\analyzer.exe"; Description: "Network Analyzer jetzt starten"; Flags: nowait postinstall skipifsilent
