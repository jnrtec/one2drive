//go:build windows

package app

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"syscall"
)

func pickJSONFile(ctx context.Context) (string, error) {
	script := `
Add-Type -AssemblyName System.Windows.Forms
$owner = New-Object System.Windows.Forms.Form
$owner.TopMost = $true
$dlg = New-Object System.Windows.Forms.OpenFileDialog
$dlg.Title = 'Selecione o arquivo client_secret_*.json do Google Cloud'
$dlg.Filter = 'Arquivos JSON (*.json)|*.json|Todos os arquivos (*.*)|*.*'
$result = $dlg.ShowDialog($owner)
if ($result -eq [System.Windows.Forms.DialogResult]::OK) {
    [Console]::OutputEncoding = [System.Text.Encoding]::UTF8
    Write-Output $dlg.FileName
}
$owner.Dispose()
`
	return runHiddenPowerShell(ctx, script)
}

func pickFolder(ctx context.Context) (string, error) {
	script := `
Add-Type -AssemblyName System.Windows.Forms
$owner = New-Object System.Windows.Forms.Form
$owner.TopMost = $true
$dlg = New-Object System.Windows.Forms.FolderBrowserDialog
$dlg.Description = 'Selecione a pasta do Drive Virtual (ex: G:\Meu Drive) ou OneDrive Local'
$dlg.ShowNewFolderButton = $false
$result = $dlg.ShowDialog($owner)
if ($result -eq [System.Windows.Forms.DialogResult]::OK) {
    [Console]::OutputEncoding = [System.Text.Encoding]::UTF8
    Write-Output $dlg.SelectedPath
}
$owner.Dispose()
`
	return runHiddenPowerShell(ctx, script)
}

func runHiddenPowerShell(ctx context.Context, script string) (string, error) {
	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-STA", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("abrir seletor nativo: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}
