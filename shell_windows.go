package main

import (
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

const inventoryScript = `
$ErrorActionPreference='Stop'
[Console]::OutputEncoding=[Text.UTF8Encoding]::new($false)
$apps=@(Get-StartApps | Select-Object Name,AppID)
if (!($apps | Where-Object { $_.AppID -like 'AppleInc.AppleMusic*!*' })) {
 foreach ($pkg in @(Get-AppxPackage -Name 'AppleInc.AppleMusic*' -ErrorAction SilentlyContinue)) {
  $manifest=Get-AppxPackageManifest -Package $pkg.PackageFullName -ErrorAction SilentlyContinue
  foreach ($app in $manifest.Package.Applications.Application) {
   if ($app.Id -and $app.Executable -match '(?:^|[\\/])AppleMusic(?:Win)?\.exe$') {
    $apps+= [pscustomobject]@{Name='Apple Music'; AppID=$pkg.PackageFamilyName+'!'+$app.Id}
   }
  }
 }
}
ConvertTo-Json -InputObject $apps -Compress
`

func startApps(ctx context.Context) ([]installedApp, error) {
	dir, err := windows.GetSystemDirectory()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(dir, "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoProfile", "-NonInteractive", "-Command", inventoryScript)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	data, err := cmd.Output()
	var apps []installedApp
	if err != nil || json.Unmarshal(data, &apps) != nil {
		return nil, errors.New("Windows could not list Start apps. Check Windows PowerShell and the Start menu.")
	}
	return apps, nil
}
func openPackaged(ctx context.Context, d *desktopTools, name string) error {
	apps, err := startApps(ctx)
	if err != nil {
		return err
	}
	id, err := packagedApp(apps, name)
	if err != nil {
		return err
	}
	if !appleID.MatchString(id) {
		if err := confirmAction(ctx, d, "Launch this installed Windows app?\n\n"+name+"\n"+id); err != nil {
			return err
		}
	}
	if ctx.Err() != nil || !d.enabled.Load() {
		return errors.New("Agent stopped.")
	}
	return openFolder(`shell:AppsFolder\` + id)
}
func windowsFiles(ctx context.Context, d *desktopTools, q shellRequest) (string, error) {
	if q.op == "apps" {
		apps, err := startApps(ctx)
		if err != nil {
			return "", err
		}
		var names []string
		for _, a := range apps {
			if a.Name != "" {
				names = append(names, a.Name)
			}
		}
		sort.Strings(names)
		if len(names) == 0 {
			return "", errors.New("Windows returned no Start apps.")
		}
		return "Windows Start apps\n" + strings.Join(names, "\n"), nil
	}
	path := filepath.FromSlash(q.path)
	if !filepath.IsAbs(path) {
		key, rel, _ := strings.Cut(path, `\`)
		folder := map[string]*windows.KNOWNFOLDERID{"desktop": windows.FOLDERID_Desktop, "documents": windows.FOLDERID_Documents, "downloads": windows.FOLDERID_Downloads, "pictures": windows.FOLDERID_Pictures, "music": windows.FOLDERID_Music, "videos": windows.FOLDERID_Videos}[strings.TrimSuffix(strings.ToLower(key), " folder")]
		if folder == nil || rel != "" && !filepath.IsLocal(rel) {
			return "", errors.New("Choose a local folder.")
		}
		base, err := windows.KnownFolderPath(folder, 0)
		if err != nil {
			return "", err
		}
		path = filepath.Join(base, rel)
	}
	return fileResult(ctx, q, path, func(text string) error { return confirmAction(ctx, d, text) }, openFolder)
}
