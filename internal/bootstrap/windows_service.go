package bootstrap

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/WhitenWhiten/topophany/internal/secure"
)

type windowsServiceState struct {
	Command   string `json:"command"`
	StartMode string `json:"start_mode"`
	Active    bool   `json:"active"`
}

func prepareBundleData(ctx context.Context, m Manifest, uid, gid int) error {
	if !m.WindowsSCM {
		return prepareDataDirectory(ctx, m.DataDir, uid, gid)
	}
	if err := makeInstallDirectory(m.DataDir, 0700, uid, gid); err != nil {
		return err
	}
	return restrictInstallWindows(ctx, m, m.DataDir)
}

func restrictInstallWindows(ctx context.Context, m Manifest, path string) error {
	if !m.WindowsSCM {
		return restrictWindowsDirectory(ctx, path)
	}
	return windowsDirectoryACLFor(ctx, path, "restrict", m.Service, m.DataDir)
}

// Windows supplies the virtual account's credentials and rotates them. No
// password or inherited user's logon session is required at boot.
const scmScript = `param($InputFile,$Operation)
$ErrorActionPreference='Stop'
$m=Get-Content -LiteralPath $InputFile -Raw | ConvertFrom-Json
$name=$m.name
$account='NT SERVICE\'+$name
$service=Get-CimInstance Win32_Service -Filter ("Name='"+$name+"'")
if($service -and ($service.StartName -ine $account -or !$service.PathName.StartsWith($m.prefix,[StringComparison]::OrdinalIgnoreCase))) {throw 'Existing SCM service belongs to a different installation'}
function Invoke-ServiceChange($method,$argsMap) {
 if($method -eq 'Create'){$r=Invoke-CimMethod -ClassName Win32_Service -MethodName $method -Arguments $argsMap}
 else{$r=Invoke-CimMethod -InputObject $service -MethodName $method -Arguments $argsMap}
 if($r.ReturnValue -ne 0){throw ("SCM operation failed: "+$method+" "+$r.ReturnValue)}
}
function Install-Command($command,$mode) {
 if($service){Invoke-ServiceChange Change @{PathName=$command;StartMode=$mode}}
 else {Invoke-ServiceChange Create @{Name=$name;DisplayName=$name;PathName=$command;StartName=$account;StartMode=$mode;ServiceType=[byte]16;ErrorControl=[byte]1}}
}
function Grant-Access($path,$rights,$recursive) {
 $item=Get-Item -LiteralPath $path -Force
 if(($item.Attributes -band [IO.FileAttributes]::ReparsePoint) -ne 0){throw 'Unexpected reparse point in the service tree'}
 $acl=$item.GetAccessControl()
 $inherit=if($item.PSIsContainer -and $recursive){'OICI'}else{''}
 $descriptor="O:BAD:P(A;$inherit;FA;;;BA)(A;$inherit;FA;;;SY)(A;$inherit;$rights;;;$sid)"
 $acl.SetSecurityDescriptorSddlForm($descriptor,[Security.AccessControl.AccessControlSections]'Access,Owner')
 $item.SetAccessControl($acl)
 if($recursive -and $item.PSIsContainer){
  foreach($child in (Get-ChildItem -LiteralPath $path -Force)){Grant-Access $child.FullName $rights $true}
 }
}
function Grant-ServiceFiles {
 $script:sid=([Security.Principal.NTAccount]$account).Translate([Security.Principal.SecurityIdentifier]).Value
 foreach($path in $m.read){if(Test-Path -LiteralPath $path){Grant-Access $path FRFX $false}}
 Grant-Access $m.data FA $true
}
switch($Operation){
 'active' {if(!$service -or $service.State -ne 'Running'){exit 1}}
 'export' {if($service){
   $state=@{command=$service.PathName;start_mode=$service.StartMode;active=($service.State -eq 'Running')}
   [IO.File]::WriteAllText($m.output,($state|ConvertTo-Json -Compress),[Text.UTF8Encoding]::new($false))
 }}
 'stop' {if($service -and $service.State -ne 'Stopped'){Stop-Service -Name $name -ErrorAction Stop}}
 'install' {
   Install-Command $m.command 'Automatic'
   if(!$service){
    & sc.exe failure $name reset= 86400 actions= restart/10000/restart/30000/restart/60000 | Out-Null
    if($LASTEXITCODE -ne 0){throw 'Cannot configure SCM recovery'}
   }
   Grant-ServiceFiles
   Start-Service -Name $name
 }
 'restore' {
   if($m.previous){
     $mode=if($m.previous.start_mode -eq 'Auto'){'Automatic'}else{$m.previous.start_mode}
     Install-Command $m.previous.command $mode
     Grant-ServiceFiles
     if($m.previous.active){Start-Service -Name $name}
   } elseif($service){Invoke-ServiceChange Delete @{}}
 }
}
`

func exportWindowsService(ctx context.Context, m Manifest) (*windowsServiceState, error) {
	dir, err := os.MkdirTemp("", "topophany-scm-backup-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	output := filepath.Join(dir, "prior.json")
	if err := runSCM(ctx, m, "export", "", output, nil); err != nil {
		return nil, err
	}
	raw, err := secure.ReadBounded(output, 32<<10)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var state windowsServiceState
	if err := json.Unmarshal(raw, &state); err != nil {
		return nil, err
	}
	return &state, nil
}
func scmOperation(ctx context.Context, m Manifest, op string, raw []byte, prior *windowsServiceState) error {
	var config struct{ Service, Executable, Arguments string }
	cmd := ""
	if op == "install" {
		// Protect newly written private files before root inheritance is
		// replaced by the service's non-inheriting read/execute grant.
		if err := restrictInstallWindows(ctx, m, m.InstallDir); err != nil {
			return err
		}
		if err := json.Unmarshal(raw, &config); err != nil || config.Service != m.Service {
			return errors.New("invalid reviewed SCM definition")
		}
		cmd = windowsArg(config.Executable) + " " + config.Arguments
	}
	return runSCM(ctx, m, op, cmd, "", prior)
}
func runSCM(ctx context.Context, m Manifest, op, cmd, output string, prior *windowsServiceState) error {
	dir, err := os.MkdirTemp("", "topophany-scm-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	prefix := windowsArg(targetPath(m.InstallDir, "bin/topo.exe")) + " " + windowsArg("windows-service") + " " + windowsArg("--name") + " " + windowsArg(m.Service) + " " + windowsArg("--") + " "
	paths := []string{m.InstallDir, targetPath(m.InstallDir, "bin")}
	for _, f := range m.Files {
		if f.Name == "credentials.json" || f.Name == workerInstanceFile {
			continue
		}
		paths = append(paths, targetPath(m.InstallDir, f.Name))
	}
	policy, err := json.Marshal(map[string]any{"name": m.Service, "prefix": prefix, "command": cmd, "data": m.DataDir, "read": paths, "previous": prior, "output": output})
	if err != nil {
		return err
	}
	file, script := filepath.Join(dir, "service.json"), filepath.Join(dir, "scm.ps1")
	if err := secure.AtomicWrite(file, policy, 0600); err != nil {
		return err
	}
	if err := secure.AtomicWrite(script, []byte(scmScript), 0600); err != nil {
		return err
	}
	return runWithTimeout(ctx, time.Minute, "powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", script, file, op)
}
