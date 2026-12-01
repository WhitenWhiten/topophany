package bootstrap

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/WhitenWhiten/topophany/internal/client"
)

// Run only on disposable elevated CI runners. Nothing in the ordinary test
// suite registers services, tasks, or user accounts on the developer's host.
func TestWindowsSCMBundleLifecycle(t *testing.T) {
	if os.Getenv("TOPO_TEST_SCM") != "1" {
		t.Skip("requires disposable elevated Windows CI runner")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Minute)
	defer cancel()
	binary := filepath.Join(t.TempDir(), "topo.exe")
	build := exec.CommandContext(ctx, "go", "build", "-o", binary, "./cmd/topo")
	build.Dir = filepath.Join("..", "..")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build service: %v\n%s", err, out)
	}
	o := options(t, "worker")
	o.Binary = binary
	o.Observer = "home"
	o.NamedWorker = true
	for i := range o.Config.Checks {
		o.Config.Checks[i].Disabled = true
	}
	ca, _, _, _, err := certificates([]string{"localhost"})
	if err != nil {
		t.Fatal(err)
	}
	o.CA = ca
	o.Profile = client.Profile{Project: o.Config.Project, Servers: []client.Endpoint{{URL: o.Server, Token: strings.Repeat("a", 64)}}}
	bundle := filepath.Join(t.TempDir(), "bundle")
	m, err := Generate(bundle, o)
	if err != nil {
		t.Fatal(err)
	}
	// Cleanup is independent of assertion failures and the installer rollback.
	defer exec.Command("sc.exe", "delete", m.Service).Run()
	defer exec.Command("sc.exe", "stop", m.Service).Run()
	defer windowsTask(context.Background(), m, "remove", nil)
	_, fresh, err := Install(ctx, bundle, false, reviewReceipt(t, bundle))
	if err != nil {
		t.Fatal(err)
	}
	assertActive := func() {
		t.Helper()
		state, err := exportWindowsService(ctx, m)
		if err != nil || state == nil || !state.Active || state.StartMode != "Auto" {
			t.Fatalf("service not running automatically: %+v %v", state, err)
		}
	}
	assertActive()
	// Inspect effective grants and protected backup material after real virtual
	// account registration and role initialization.
	script := `param($Root,$Data,$Name)
$ErrorActionPreference='Stop'
$sid=([Security.Principal.NTAccount]('NT SERVICE\'+$Name)).Translate([Security.Principal.SecurityIdentifier]).Value
foreach($entry in @(@($Root,'read'),@((Join-Path $Root 'bin\topo.exe'),'read'),@((Join-Path $Root 'worker-credentials.json'),'read'),@($Data,'write'),@((Join-Path $Root '.backups'),'none'))){
 $acl=(Get-Item -LiteralPath $entry[0] -Force).GetAccessControl()
 $rules=@($acl.GetAccessRules($true,$true,[Security.Principal.SecurityIdentifier])|Where-Object {$_.IdentityReference.Value -eq $sid})
 if($entry[1] -eq 'none'){if($rules.Count -ne 0){throw 'Service can read rollback material'};continue}
 if($rules.Count -ne 1){throw 'Missing isolated service grant'}
 if($entry[1] -eq 'write'){if($rules[0].FileSystemRights -ne [Security.AccessControl.FileSystemRights]::FullControl){throw 'Data is not writable'}}
 elseif(($rules[0].FileSystemRights -band [Security.AccessControl.FileSystemRights]'Write,Delete,ChangePermissions,TakeOwnership') -ne 0){throw 'Service can modify installed payload'}
}
`
	file := filepath.Join(t.TempDir(), "inspect.ps1")
	if err := os.WriteFile(file, []byte(script), 0600); err != nil {
		t.Fatal(err)
	}
	if err := run(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-File", file, m.InstallDir, m.DataDir, m.Service); err != nil {
		t.Fatal(err)
	}
	upgrade := filepath.Join(t.TempDir(), "upgrade")
	o.Config.Observers[0].Name = "Updated review name"
	if _, err := Generate(upgrade, o); err != nil {
		t.Fatal(err)
	}
	_, prior, err := Install(ctx, upgrade, false, reviewReceipt(t, upgrade))
	if err != nil {
		t.Fatal(err)
	}
	assertActive()
	if err := Rollback(ctx, prior); err != nil {
		t.Fatal("upgrade rollback", err)
	}
	assertActive()
	if err := Rollback(ctx, fresh); err != nil {
		t.Fatal("fresh rollback", err)
	}
	if state, err := exportWindowsService(ctx, m); err != nil || state != nil {
		t.Fatal("fresh service not removed", state, err)
	}
	// A stopped legacy interactive task must migrate and round-trip without
	// assuming the CI runner has an interactive logon session.
	policy, _ := json.Marshal(map[string]string{"name": m.Service, "exe": targetPath(m.InstallDir, "bin/topo.exe")})
	policyFile := filepath.Join(t.TempDir(), "task.json")
	os.WriteFile(policyFile, policy, 0600)
	taskFile := filepath.Join(t.TempDir(), "legacy.ps1")
	taskScript := `param($File)
$ErrorActionPreference='Stop'
$m=Get-Content -LiteralPath $File -Raw|ConvertFrom-Json
$user=[Security.Principal.WindowsIdentity]::GetCurrent().Name
$action=New-ScheduledTaskAction -Execute $m.exe -Argument 'worker --help'
$principal=New-ScheduledTaskPrincipal -UserId $user -LogonType Interactive -RunLevel Limited
Register-ScheduledTask -TaskPath '\' -TaskName $m.name -Action $action -Principal $principal | Out-Null
`
	if err := os.WriteFile(taskFile, []byte(taskScript), 0600); err != nil {
		t.Fatal(err)
	}
	if err := run(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-File", taskFile, policyFile); err != nil {
		t.Fatal(err)
	}
	_, legacy, err := Install(ctx, bundle, false, reviewReceipt(t, bundle))
	if err != nil {
		t.Fatal("legacy migration", err)
	}
	assertActive()
	if xml, err := exportWindowsTask(ctx, m); err != nil || xml != "" {
		t.Fatal("old task survived migration", err)
	}
	if err := Rollback(ctx, legacy); err != nil {
		t.Fatal("legacy rollback", err)
	}
	if xml, err := exportWindowsTask(ctx, m); err != nil || xml == "" {
		t.Fatal("old task not restored", err)
	}
}
