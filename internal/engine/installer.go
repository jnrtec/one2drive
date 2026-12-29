package engine

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"
)

const maxEngineZipSize = 150 << 20 // 150 MiB

func binaryName() string {
	if runtime.GOOS == "windows" {
		return "rclone.exe"
	}
	return "rclone"
}

// ResolveBinary looks for the rclone binary in:
// 1. <exeDir>/rclone(.exe)
// 2. <appDir>/bin/rclone(.exe)
// 3. system PATH
func ResolveBinary(appDir string) (string, error) {
	name := binaryName()
	if exe, err := os.Executable(); err == nil {
		candidate := filepath.Join(filepath.Dir(exe), name)
		if isRegularFile(candidate) {
			return candidate, nil
		}
	}
	if appDir != "" {
		candidate := filepath.Join(appDir, "bin", name)
		if isRegularFile(candidate) {
			return candidate, nil
		}
	}
	found, err := exec.LookPath("rclone")
	if err != nil {
		return "", errors.New("motor de transferencia (rclone) nao encontrado")
	}
	return found, nil
}

func isRegularFile(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}

func downloadURL(goos, goarch string) (string, error) {
	switch goos {
	case "windows", "linux":
	default:
		return "", fmt.Errorf("instalacao automatica nao suportada para %s/%s", goos, goarch)
	}
	switch goarch {
	case "amd64", "arm64":
	default:
		return "", fmt.Errorf("instalacao automatica nao suportada para %s/%s", goos, goarch)
	}
	return fmt.Sprintf("https://downloads.rclone.org/rclone-current-%s-%s.zip", goos, goarch), nil
}

// InstallBinary downloads the official rclone release archive, extracts only the binary
// into <appDir>/bin/, and verifies it by running "rclone version".
func InstallBinary(ctx context.Context, appDir string) (string, error) {
	if appDir == "" {
		return "", errors.New("diretorio do aplicativo invalido")
	}
	endpoint, err := downloadURL(runtime.GOOS, runtime.GOARCH)
	if err != nil {
		return "", err
	}
	binDir := filepath.Join(appDir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		return "", fmt.Errorf("criar pasta do motor: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("baixar motor: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("download do motor falhou (HTTP %d)", resp.StatusCode)
	}

	tmpZip, err := os.CreateTemp(binDir, ".rclone-download-*.zip")
	if err != nil {
		return "", fmt.Errorf("criar arquivo temporario: %w", err)
	}
	tmpZipPath := tmpZip.Name()
	defer os.Remove(tmpZipPath)

	written, err := io.Copy(tmpZip, io.LimitReader(resp.Body, maxEngineZipSize+1))
	if err != nil {
		_ = tmpZip.Close()
		return "", fmt.Errorf("salvar download do motor: %w", err)
	}
	if written > maxEngineZipSize {
		_ = tmpZip.Close()
		return "", errors.New("arquivo de download excedeu o limite esperado")
	}
	if err := tmpZip.Close(); err != nil {
		return "", fmt.Errorf("fechar arquivo temporario: %w", err)
	}

	archive, err := zip.OpenReader(tmpZipPath)
	if err != nil {
		return "", fmt.Errorf("abrir pacote do motor: %w", err)
	}
	defer archive.Close()

	wantName := binaryName()
	var target *zip.File
	for _, entry := range archive.File {
		if entry.FileInfo().IsDir() {
			continue
		}
		if strings.EqualFold(path.Base(entry.Name), wantName) {
			target = entry
			break
		}
	}
	if target == nil {
		return "", errors.New("binario do motor nao encontrado no pacote")
	}

	src, err := target.Open()
	if err != nil {
		return "", fmt.Errorf("extrair motor: %w", err)
	}
	defer src.Close()

	tmpBin, err := os.CreateTemp(binDir, ".rclone-bin-*")
	if err != nil {
		return "", fmt.Errorf("criar binario temporario: %w", err)
	}
	tmpBinPath := tmpBin.Name()
	defer os.Remove(tmpBinPath)

	if _, err := io.Copy(tmpBin, io.LimitReader(src, maxEngineZipSize)); err != nil {
		_ = tmpBin.Close()
		return "", fmt.Errorf("gravar binario do motor: %w", err)
	}
	if err := tmpBin.Chmod(0o755); err != nil {
		_ = tmpBin.Close()
		return "", fmt.Errorf("definir permissao do motor: %w", err)
	}
	if err := tmpBin.Sync(); err != nil {
		_ = tmpBin.Close()
		return "", fmt.Errorf("sincronizar binario do motor: %w", err)
	}
	if err := tmpBin.Close(); err != nil {
		return "", fmt.Errorf("fechar binario temporario: %w", err)
	}

	finalPath := filepath.Join(binDir, wantName)
	if err := os.Rename(tmpBinPath, finalPath); err != nil {
		return "", fmt.Errorf("instalar binario do motor: %w", err)
	}

	cmd := exec.CommandContext(ctx, finalPath, "version")
	hideWindow(cmd)
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("falha ao validar motor instalado: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	return finalPath, nil
}
