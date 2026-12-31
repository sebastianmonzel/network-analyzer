#ifndef MyAppVersion
#define MyAppVersion "0.0.0"
#endif

[Setup]
AppId={{6A4A9F0D-AB1B-4F3A-9FD5-9C4C3A11C201}
AppName=Network Analyzer Server
AppVersion={#MyAppVersion}
AppPublisher=Sebastian Monzel
AppPublisherURL=https://github.com/sebastianmonzel/network-analyzer
DefaultDirName={autopf}\Network Analyzer Server
DefaultGroupName=Network Analyzer
OutputDir=Output
OutputBaseFilename=network-analyzer-server-installer
Compression=lzma2
SolidCompression=yes
PrivilegesRequired=lowest
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
LicenseFile=LICENSE.md
InfoBeforeFile=DISCLAIMER.txt

[Languages]
Name: "german"; MessagesFile: "compiler:Languages\German.isl"
Name: "english"; MessagesFile: "compiler:Default.isl"

[Files]
Source: "analyzer.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "agent_update.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "README.md"; DestDir: "{app}"; Flags: ignoreversion
Source: "LICENSE.md"; DestDir: "{app}"; Flags: ignoreversion
Source: "DISCLAIMER.txt"; DestDir: "{app}"; Flags: ignoreversion
Source: "auto_update.json"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
Name: "{group}\Network Analyzer Server"; Filename: "{app}\analyzer.exe"; WorkingDir: "{app}"
Name: "{group}\Uninstall Network Analyzer Server"; Filename: "{uninstallexe}"

[Run]
Filename: "{app}\analyzer.exe"; Description: "Network Analyzer Server jetzt starten"; Flags: nowait postinstall skipifsilent
