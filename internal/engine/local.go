package engine

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const maxCredsFileSize = 1 << 20 // 1 MiB

// DetectLocalDrives discovers virtual Google Drive mounts (streaming mode)
// and local OneDrive folders already configured on the machine.
func DetectLocalDrives() []DetectedDrive {
	found := make([]DetectedDrive, 0)
	seen := make(map[string]bool)

	add := func(label, rawPath, kind string) {
		rawPath = strings.TrimSpace(rawPath)
		if rawPath == "" {
			return
		}
		cleaned := filepath.Clean(rawPath)
		info, err := os.Stat(cleaned)
		if err != nil || !info.IsDir() {
			return
		}
		key := cleaned
		if runtime.GOOS == "windows" {
			key = strings.ToLower(cleaned)
		}
		if seen[key] {
			return
		}
		seen[key] = true
		found = append(found, DetectedDrive{
			Label: label,
			Path:  cleaned,
			Kind:  kind,
		})
	}

	if runtime.GOOS == "windows" {
		for letter := 'D'; letter <= 'Z'; letter++ {
			root := string(letter) + `:\`
			for _, sub := range []string{"Meu Drive", "My Drive"} {
				candidate := filepath.Join(root, sub)
				add("Google Drive Virtual ("+string(letter)+":)", candidate, "google-virtual")
			}
		}
	}

	for _, env := range []string{"OneDrive", "OneDriveConsumer", "OneDriveCommercial"} {
		if val := os.Getenv(env); val != "" {
			add("OneDrive Local", val, "onedrive-local")
		}
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		add("OneDrive Local", filepath.Join(home, "OneDrive"), "onedrive-local")
	}

	return found
}

// ParseGoogleCredentialsJSON extracts client_id and client_secret from a Google Cloud
// OAuth client JSON file ("installed", "web", or flat object).
func ParseGoogleCredentialsJSON(raw string) (clientID, clientSecret string, err error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", "", errors.New("JSON de credenciais Google vazio")
	}

	type oauthClientBlock struct {
		ClientID     string `json:"client_id"`
		ClientSecret string `json:"client_secret"`
	}
	var payload struct {
		Installed    *oauthClientBlock `json:"installed"`
		Web          *oauthClientBlock `json:"web"`
		ClientID     string            `json:"client_id"`
		ClientSecret string            `json:"client_secret"`
	}
	if err := json.Unmarshal([]byte(trimmed), &payload); err != nil {
		return "", "", errors.New("JSON invalido: cole o conteudo completo do arquivo client_secret_*.json")
	}

	switch {
	case payload.Installed != nil && strings.TrimSpace(payload.Installed.ClientID) != "":
		clientID = strings.TrimSpace(payload.Installed.ClientID)
		clientSecret = strings.TrimSpace(payload.Installed.ClientSecret)
		if clientSecret == "" {
			return "", "", errors.New("JSON incompleto: campo client_secret ausente em 'installed'")
		}
	case payload.Web != nil && strings.TrimSpace(payload.Web.ClientID) != "":
		clientID = strings.TrimSpace(payload.Web.ClientID)
		clientSecret = strings.TrimSpace(payload.Web.ClientSecret)
		if clientSecret == "" {
			return "", "", errors.New("JSON incompleto: campo client_secret ausente em 'web'")
		}
	case strings.TrimSpace(payload.ClientID) != "":
		clientID = strings.TrimSpace(payload.ClientID)
		clientSecret = strings.TrimSpace(payload.ClientSecret)
		if clientSecret == "" {
			return "", "", errors.New("JSON incompleto: campo client_secret ausente")
		}
	default:
		return "", "", errors.New("JSON nao contem client_id valido (formatos aceitos: installed, web ou plano)")
	}
	return clientID, clientSecret, nil
}

// ImportGoogleCredentialsFile reads and validates a Google Cloud OAuth client JSON file from disk.
func ImportGoogleCredentialsFile(filePath string) (clientID, clientSecret string, err error) {
	cleaned := strings.TrimSpace(filePath)
	if cleaned == "" {
		return "", "", errors.New("caminho do arquivo JSON vazio")
	}
	f, err := os.Open(cleaned)
	if err != nil {
		return "", "", fmt.Errorf("abrir arquivo JSON: %w", err)
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxCredsFileSize+1))
	if err != nil {
		return "", "", fmt.Errorf("ler arquivo JSON: %w", err)
	}
	if len(data) > maxCredsFileSize {
		return "", "", errors.New("arquivo JSON excede o tamanho maximo permitido (1 MiB)")
	}
	return ParseGoogleCredentialsJSON(string(data))
}
