#ifndef MyAppVersion
#define MyAppVersion "0.0.0"
#endif

[Setup]
AppId={{D2E27E5B-0E88-4BAA-A7C1-7F6C7A4D8D02}
AppName=Network Analyzer Agent
AppVersion={#MyAppVersion}
AppPublisher=Sebastian Monzel
AppPublisherURL=https://github.com/sebastianmonzel/network-analyzer
DefaultDirName={autopf}\Network Analyzer Agent
DefaultGroupName=Network Analyzer
OutputDir=Output
OutputBaseFilename=network-analyzer-agent-installer
Compression=lzma2
SolidCompression=yes
PrivilegesRequired=admin
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
LicenseFile=LICENSE.md
InfoBeforeFile=DISCLAIMER.txt

[Languages]
Name: "german"; MessagesFile: "compiler:Languages\German.isl"
Name: "english"; MessagesFile: "compiler:Default.isl"

[Tasks]
Name: "installservice"; Description: "Als Windows-Dienst installieren und starten"; GroupDescription: "Windows-Dienst"; Flags: checkedonce

[Files]
Source: "agent.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "README.md"; DestDir: "{app}"; Flags: ignoreversion
Source: "LICENSE.md"; DestDir: "{app}"; Flags: ignoreversion
Source: "DISCLAIMER.txt"; DestDir: "{app}"; Flags: ignoreversion
Source: "auto_update.json"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
Name: "{group}\Network Analyzer Agent"; Filename: "{app}\agent.exe"; WorkingDir: "{app}"
Name: "{group}\Uninstall Network Analyzer Agent"; Filename: "{uninstallexe}"

[Run]
Filename: "{app}\agent.exe"; Parameters: "install"; Description: "Network Analyzer Agent als Windows-Dienst installieren"; Flags: runhidden; Tasks: installservice
Filename: "{app}\agent.exe"; Parameters: "start"; Description: "Network Analyzer Agent starten"; Flags: runhidden; Tasks: installservice

[UninstallRun]
Filename: "{app}\agent.exe"; Parameters: "stop"; Flags: runhidden
Filename: "{app}\agent.exe"; Parameters: "uninstall"; Flags: runhidden
