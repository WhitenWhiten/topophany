package bootstrap

import (
	"context"
	"encoding/json"
	"github.com/WhitenWhiten/topophany/internal/secure"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

func serviceActive(ctx context.Context, m Manifest) bool {
	if m.Role == "client" {
		return false
	}
	switch runtime.GOOS {
	case "linux":
		return exec.CommandContext(ctx, "systemctl", "is-active", "--quiet", m.Service).Run() == nil
	case "darwin":
		b, e := exec.CommandContext(ctx, "launchctl", "print", "system/"+m.Service).Output()
		return e == nil && strings.Contains(string(b), "state = running")
	case "windows":
		if m.WindowsSCM {
			return scmOperation(ctx, m, "active", nil, nil) == nil || windowsTask(ctx, m, "active", nil) == nil
		}
		return windowsTask(ctx, m, "active", nil) == nil
	}
	return false
}
func serviceEnabled(ctx context.Context, m Manifest) bool {
	if m.Role == "client" {
		return false
	}
	if runtime.GOOS == "linux" {
		return exec.CommandContext(ctx, "systemctl", "is-enabled", "--quiet", m.Service).Run() == nil
	}
	return serviceActive(ctx, m)
}
func stopService(ctx context.Context, m Manifest) error {
	if m.Role == "client" {
		return nil
	}
	switch runtime.GOOS {
	case "linux":
		if serviceActive(ctx, m) {
			return run(ctx, "systemctl", "stop", m.Service)
		}
	case "darwin":
		if exec.CommandContext(ctx, "launchctl", "print", "system/"+m.Service).Run() == nil {
			return run(ctx, "launchctl", "bootout", "system/"+m.Service)
		}
	case "windows":
		if m.WindowsSCM {
			if err := scmOperation(ctx, m, "stop", nil, nil); err != nil {
				return err
			}
		}
		return windowsTask(ctx, m, "stop", nil)
	}
	return nil
}
func startService(ctx context.Context, m Manifest, raw []byte) error {
	switch runtime.GOOS {
	case "linux":
		if e := run(ctx, "systemctl", "daemon-reload"); e != nil {
			return e
		}
		return run(ctx, "systemctl", "enable", "--now", m.Service)
	case "darwin":
		if e := run(ctx, "launchctl", "enable", "system/"+m.Service); e != nil {
			return e
		}
		return run(ctx, "launchctl", "bootstrap", "system", m.ServiceFile)
	case "windows":
		if m.WindowsSCM {
			if err := scmOperation(ctx, m, "install", raw, nil); err != nil {
				return err
			}
			return windowsTask(ctx, m, "remove", nil)
		}
		return windowsTask(ctx, m, "install", raw)
	}
	return nil
}
func restoreService(ctx context.Context, r installation) error {
	m := r.Manifest
	if m.Role == "client" {
		return nil
	}
	switch runtime.GOOS {
	case "linux":
		if e := run(ctx, "systemctl", "daemon-reload"); e != nil {
			return e
		}
		if r.WasEnabled {
			if e := run(ctx, "systemctl", "enable", m.Service); e != nil {
				return e
			}
		} else {
			exec.CommandContext(ctx, "systemctl", "disable", m.Service).Run()
		}
		if r.WasActive {
			return run(ctx, "systemctl", "start", m.Service)
		}
	case "darwin":
		if r.WasActive {
			return run(ctx, "launchctl", "bootstrap", "system", m.ServiceFile)
		}
	case "windows":
		if m.WindowsSCM {
			// Returning to an interactive task must also return its user's
			// access: SCM installation changed the root to administrator-owned.
			if r.WindowsPrior == nil && r.TaskXML != "" {
				if err := restrictInstallWindows(ctx, m, m.InstallDir); err != nil {
					return err
				}
				if err := restrictInstallWindows(ctx, m, m.DataDir); err != nil {
					return err
				}
			}
			if err := scmOperation(ctx, m, "restore", nil, r.WindowsPrior); err != nil {
				return err
			}
		}
		raw, _ := json.Marshal(map[string]any{"task": m.Service, "xml": r.TaskXML, "was_active": r.WasActive})
		return windowsTask(ctx, m, "restore", raw)
	}
	return nil
}

const taskScript = `param($ManifestPath,$Operation)
$ErrorActionPreference='Stop'
$m=Get-Content -LiteralPath $ManifestPath -Raw | ConvertFrom-Json
$name=$m.task
$task=Get-ScheduledTask -TaskPath '\' -TaskName $name -ErrorAction SilentlyContinue
switch($Operation){
 'active' {if($null -eq $task -or $task.State -ne 'Running'){exit 1}}
 'stop' {if($task){Stop-ScheduledTask -TaskPath '\' -TaskName $name}}
 'remove' {if($task){Unregister-ScheduledTask -TaskPath '\' -TaskName $name -Confirm:$false}}
 'export' {if($task){
 if($task.Actions.Count -ne 1 -or ![string]::Equals($task.Actions[0].Execute,$m.executable,[StringComparison]::OrdinalIgnoreCase)){throw 'Task belongs to a different installation'}
 if($task.Principal.LogonType -ne 'Interactive'){throw 'Only current-user interactive tasks can be replaced'}
 $u=[Security.Principal.WindowsIdentity]::GetCurrent()
 # Task Scheduler may return an unqualified name for a local account.
 $id=$task.Principal.UserId
 $owner=if($id -match '^S-\d-'){[Security.Principal.SecurityIdentifier]::new($id)}
        else{[Security.Principal.NTAccount]::new($id).Translate([Security.Principal.SecurityIdentifier])}
 if(!$u.User.Equals($owner)){throw 'Task belongs to another user'}
 [System.IO.File]::WriteAllText($m.export_path,(Export-ScheduledTask -TaskPath '\' -TaskName $name),[System.Text.UTF8Encoding]::new($false))
 }}
 'restore' {if($m.xml){Register-ScheduledTask -TaskPath '\' -TaskName $name -Xml $m.xml -Force | Out-Null;if($m.was_active){Start-ScheduledTask -TaskPath '\' -TaskName $name}}elseif($task){Unregister-ScheduledTask -TaskPath '\' -TaskName $name -Confirm:$false}}
 'install' {
 $user=[Security.Principal.WindowsIdentity]::GetCurrent().Name
 $action=New-ScheduledTaskAction -Execute $m.executable -Argument $m.arguments
 $trigger=New-ScheduledTaskTrigger -AtLogOn -User $user
 $principal=New-ScheduledTaskPrincipal -UserId $user -LogonType Interactive -RunLevel Limited
 $settings=New-ScheduledTaskSettingsSet -StartWhenAvailable -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -ExecutionTimeLimit ([TimeSpan]::Zero) -RestartCount 999 -RestartInterval (New-TimeSpan -Minutes 1)
 Register-ScheduledTask -TaskPath '\' -TaskName $name -Action $action -Trigger $trigger -Principal $principal -Settings $settings -Force | Out-Null
 Start-ScheduledTask -TaskPath '\' -TaskName $name
 }
}
`

func windowsTask(ctx context.Context, m Manifest, op string, raw []byte) error {
	dir, e := os.MkdirTemp("", "topophany-task-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(dir)
	if len(raw) == 0 {
		raw, _ = json.Marshal(map[string]string{"task": m.Service})
	}
	for name, b := range map[string][]byte{"task.ps1": []byte(taskScript), "manifest.json": raw} {
		if e = secure.AtomicWrite(filepath.Join(dir, name), b, 0600); e != nil {
			return e
		}
	}
	return run(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", filepath.Join(dir, "task.ps1"), filepath.Join(dir, "manifest.json"), op)
}

func exportWindowsTask(ctx context.Context, m Manifest) (string, error) {
	dir, e := os.MkdirTemp("", "topophany-task-backup-")
	if e != nil {
		return "", e
	}
	defer os.RemoveAll(dir)
	output := filepath.Join(dir, "task.xml")
	raw, _ := json.Marshal(map[string]string{"task": m.Service, "export_path": output, "executable": targetPath(m.InstallDir, "bin/topo.exe")})
	if e = windowsTask(ctx, m, "export", raw); e != nil {
		return "", e
	}
	b, e := secure.ReadBounded(output, 1<<20)
	if os.IsNotExist(e) {
		return "", nil
	}
	return string(b), e
}
