package engine

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// CheckDependencies inspects required and optional runtime dependencies for One2Drive.
func (e *Engine) CheckDependencies(ctx context.Context) []DependencyStatus {
	deps := make([]DependencyStatus, 0, 3)

	// 1. rclone streaming engine (required, auto-installable)
	st := e.Status(ctx)
	rcloneDep := DependencyStatus{
		ID:          "rclone",
		Name:        "Motor de streaming (rclone)",
		Description: "Necessário para autenticar nas nuvens e transferir arquivos em RAM sem ocupar o disco.",
		Required:    true,
		Installed:   st.Available,
		CanInstall:  true,
		Version:     st.Version,
		Path:        st.BinaryPath,
		ActionLabel: "Instalar agora",
	}
	if st.Available {
		rcloneDep.ActionLabel = "Atualizar"
	}
	deps = append(deps, rcloneDep)

	// 2. System browser launcher (required for OAuth login)
	browserDep := DependencyStatus{
		ID:          "browser",
		Name:        "Navegador padrão / launcher OAuth",
		Description: "Usado para abrir a página oficial de login da Microsoft e do Google.",
		Required:    true,
		Installed:   true,
		CanInstall:  false,
	}
	if runtime.GOOS == "windows" {
		browserDep.Path = "Navegador padrão do Windows"
	} else {
		if found, err := exec.LookPath("xdg-open"); err == nil {
			browserDep.Path = found
		} else {
			browserDep.Installed = false
			browserDep.Hint = "Instale xdg-utils (ex.: sudo apt install xdg-utils) para abrir o login OAuth no navegador."
		}
	}
	deps = append(deps, browserDep)

	// 3. Google Drive for Desktop (optional, zero Client ID mode)
	gdriveInstalled := false
	gdrivePath := ""
	for _, d := range e.DetectLocalDrives() {
		if d.Kind == "google-virtual" {
			gdriveInstalled = true
			gdrivePath = d.Path
			break
		}
	}
	if !gdriveInstalled && runtime.GOOS == "windows" {
		for _, base := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)")} {
			if base == "" {
				continue
			}
			streamDir := filepath.Join(base, "Google", "Drive File Stream")
			if entries, err := os.ReadDir(streamDir); err == nil {
				for _, ent := range entries {
					if !ent.IsDir() {
						continue
					}
					candidate := filepath.Join(streamDir, ent.Name(), "GoogleDriveFS.exe")
					if isRegularFile(candidate) {
						gdriveInstalled = true
						gdrivePath = candidate
						break
					}
				}
			}
			if gdriveInstalled {
				break
			}
		}
	}
	deps = append(deps, DependencyStatus{
		ID:          "gdrive-desktop",
		Name:        "Google Drive para computador",
		Description: "Opcional: permite conectar Google Drive em modo Drive Virtual (zero Client ID).",
		Required:    false,
		Installed:   gdriveInstalled,
		CanInstall:  false,
		Path:        gdrivePath,
		ActionLabel: "Baixar oficial",
		ActionURL:   "https://www.google.com/drive/download/",
	})

	return deps
}

// InstallDependency downloads and installs supported auto-installable dependencies (currently rclone).
func (e *Engine) InstallDependency(ctx context.Context, id string) ([]DependencyStatus, error) {
	switch strings.ToLower(strings.TrimSpace(id)) {
	case "", "all", "rclone":
		if _, err := e.Install(ctx); err != nil {
			return e.CheckDependencies(ctx), err
		}
		return e.CheckDependencies(ctx), nil
	default:
		return e.CheckDependencies(ctx), fmt.Errorf("dependencia '%s' nao suporta instalacao automatica", id)
	}
}
