package engine

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	maxPreviewItems   = 500
	maxScannerLine    = 1024 * 1024 // 1 MiB
	maxConfigSteps    = 15
	defaultTransfers  = 4
	defaultExportList = "docx,xlsx,pptx,pdf"
)

// Runner abstracts subprocess execution for unit testing.
type Runner interface {
	Run(ctx context.Context, bin string, args ...string) (stdout, stderr []byte, err error)
	Stream(ctx context.Context, bin string, args []string, onStderrLine func(string)) error
}

// ControllableRunner extends Runner with in-memory suspend/resume hooks for live transfers.
type ControllableRunner interface {
	StreamControlled(ctx context.Context, bin string, args []string, onStart func(pause, resume func() error), onStderrLine func(string)) error
}

type execRunner struct{}

func (execRunner) Run(ctx context.Context, bin string, args ...string) ([]byte, []byte, error) {
	cmd := exec.CommandContext(ctx, bin, args...)
	hideWindow(cmd)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	return stdout.Bytes(), stderr.Bytes(), err
}

func (r execRunner) Stream(ctx context.Context, bin string, args []string, onStderrLine func(string)) error {
	return r.StreamControlled(ctx, bin, args, nil, onStderrLine)
}

func (execRunner) StreamControlled(ctx context.Context, bin string, args []string, onStart func(pause, resume func() error), onStderrLine func(string)) error {
	cmd := exec.CommandContext(ctx, bin, args...)
	hideWindow(cmd)
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return fmt.Errorf("abrir stream de status do motor: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("iniciar motor: %w", err)
	}
	pid := 0
	if cmd.Process != nil {
		pid = cmd.Process.Pid
	}
	if onStart != nil && pid > 0 {
		onStart(
			func() error { return suspendProcess(pid) },
			func() error { return resumeProcess(pid) },
		)
	}
	done := make(chan struct{})
	if pid > 0 {
		go func() {
			select {
			case <-ctx.Done():
				_ = resumeProcess(pid)
			case <-done:
			}
		}()
	}
	scanner := bufio.NewScanner(stderr)
	scanner.Buffer(make([]byte, 64*1024), maxScannerLine)
	for scanner.Scan() {
		if onStderrLine != nil {
			onStderrLine(scanner.Text())
		}
	}
	scanErr := scanner.Err()
	waitErr := cmd.Wait()
	close(done)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if waitErr != nil {
		return waitErr
	}
	return scanErr
}

// Engine orchestrates zero-Client-ID OAuth, folder browsing, dry-run previews,
// and RAM-streamed incremental transfers through rclone.
type Engine struct {
	mu            sync.Mutex
	appDir        string
	configPath    string
	statePath     string
	binaryPath    string
	runner        Runner
	resolveFn     func(string) (string, error)
	httpClient    *http.Client
	graphBase     string
	googleAPIBase string

	activeMu     sync.Mutex
	activePause  func() error
	activeResume func() error
	activePaused bool
}

// PauseActive freezes the currently running migration process in memory so it can be
// resumed instantly from the exact same point without re-scanning destination files.
func (e *Engine) PauseActive() error {
	e.activeMu.Lock()
	pauseFn := e.activePause
	alreadyPaused := e.activePaused
	e.activeMu.Unlock()
	if pauseFn == nil {
		return errors.New("nenhuma migracao ativa para pausar")
	}
	if alreadyPaused {
		return nil
	}
	if err := pauseFn(); err != nil {
		return err
	}
	e.activeMu.Lock()
	e.activePaused = true
	e.activeMu.Unlock()
	return nil
}

// ResumeActive unfreezes a paused migration process in memory.
func (e *Engine) ResumeActive() error {
	e.activeMu.Lock()
	resumeFn := e.activeResume
	isPaused := e.activePaused
	e.activeMu.Unlock()
	if resumeFn == nil {
		return errors.New("nenhuma migracao ativa para retomar")
	}
	if !isPaused {
		return nil
	}
	if err := resumeFn(); err != nil {
		return err
	}
	e.activeMu.Lock()
	e.activePaused = false
	e.activeMu.Unlock()
	return nil
}

// IsActivePaused reports whether the currently running migration process is suspended.
func (e *Engine) IsActivePaused() bool {
	e.activeMu.Lock()
	defer e.activeMu.Unlock()
	return e.activePaused
}

// New creates an Engine storing configuration and history inside appDir.
func New(appDir string) *Engine {
	return &Engine{
		appDir:     appDir,
		configPath: filepath.Join(appDir, "rclone.conf"),
		statePath:  filepath.Join(appDir, "state.json"),
		runner:     execRunner{},
		resolveFn:  ResolveBinary,
	}
}

// NewWithRunner creates an Engine with a custom runner and pre-resolved binary path (for tests).
func NewWithRunner(appDir, binaryPath string, runner Runner) *Engine {
	return &Engine{
		appDir:     appDir,
		configPath: filepath.Join(appDir, "rclone.conf"),
		statePath:  filepath.Join(appDir, "state.json"),
		binaryPath: binaryPath,
		runner:     runner,
		resolveFn: func(string) (string, error) {
			if binaryPath == "" {
				return "", errors.New("motor de transferencia (rclone) nao encontrado")
			}
			return binaryPath, nil
		},
	}
}

func (e *Engine) ensureBinary() (string, error) {
	e.mu.Lock()
	cached := e.binaryPath
	e.mu.Unlock()
	if cached != "" {
		if _, ok := e.runner.(execRunner); !ok {
			return cached, nil
		}
		if isRegularFile(cached) {
			return cached, nil
		}
	}
	bin, err := e.resolveFn(e.appDir)
	if err != nil {
		return "", err
	}
	e.mu.Lock()
	e.binaryPath = bin
	e.mu.Unlock()
	return bin, nil
}

// Status reports binary availability and version.
func (e *Engine) Status(ctx context.Context) EngineStatus {
	status := EngineStatus{
		ConfigPath: e.configPath,
		DataDir:    e.appDir,
	}
	bin, err := e.ensureBinary()
	if err != nil {
		return status
	}
	status.BinaryPath = bin
	out, _, err := e.runner.Run(ctx, bin, "version")
	if err != nil {
		return status
	}
	status.Available = true
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) > 0 {
		status.Version = strings.TrimSpace(lines[0])
	}
	return status
}

// Install downloads and installs the official rclone binary into appDir/bin.
func (e *Engine) Install(ctx context.Context) (EngineStatus, error) {
	bin, err := InstallBinary(ctx, e.appDir)
	if err != nil {
		return EngineStatus{ConfigPath: e.configPath}, err
	}
	e.mu.Lock()
	e.binaryPath = bin
	e.mu.Unlock()
	return e.Status(ctx), nil
}

func backendForProvider(provider string) (backend, prefix string, err error) {
	switch provider {
	case ProviderGoogle:
		return "drive", "gdrive", nil
	case ProviderMicrosoft:
		return "onedrive", "onedrive", nil
	default:
		return "", "", errors.New("provedor invalido: use google ou microsoft")
	}
}

func providerForBackend(backend string) (string, bool) {
	switch backend {
	case "drive":
		return ProviderGoogle, true
	case "onedrive":
		return ProviderMicrosoft, true
	default:
		return "", false
	}
}

func randomID(prefix string) (string, error) {
	buf := make([]byte, 3)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return prefix + "_" + hex.EncodeToString(buf), nil
}

// DetectLocalDrives discovers virtual Google Drive mounts and local OneDrive folders.
func (e *Engine) DetectLocalDrives() []DetectedDrive {
	return DetectLocalDrives()
}

// HasSavedGoogleCredentials reports whether a custom Google OAuth client is saved locally.
func (e *Engine) HasSavedGoogleCredentials() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	state, _ := loadState(e.statePath)
	return strings.TrimSpace(state.GoogleClientID) != ""
}

// GoogleClientIDPreview returns a masked preview of the saved Google client ID, or "" if unset.
func (e *Engine) GoogleClientIDPreview() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	state, _ := loadState(e.statePath)
	return maskClientID(strings.TrimSpace(state.GoogleClientID))
}

func maskClientID(id string) string {
	if id == "" {
		return ""
	}
	if len(id) <= 24 {
		return id
	}
	return id[:8] + "..." + id[len(id)-12:]
}

// ImportGoogleCredentialsFromFile validates and persists a Google Cloud OAuth client JSON file.
func (e *Engine) ImportGoogleCredentialsFromFile(filePath string) (string, error) {
	clientID, clientSecret, err := ImportGoogleCredentialsFile(filePath)
	if err != nil {
		return "", err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	state, _ := loadState(e.statePath)
	state.GoogleClientID = clientID
	state.GoogleClientSecret = clientSecret
	if err := saveState(e.statePath, state); err != nil {
		return "", err
	}
	return maskClientID(clientID), nil
}

// ImportGoogleCredentials validates and stores (or clears if empty) Google OAuth client credentials.
func (e *Engine) ImportGoogleCredentials(rawJSON string) (string, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	state, _ := loadState(e.statePath)
	if strings.TrimSpace(rawJSON) == "" {
		state.GoogleClientID = ""
		state.GoogleClientSecret = ""
		if err := saveState(e.statePath, state); err != nil {
			return "", err
		}
		return "", nil
	}
	clientID, clientSecret, err := ParseGoogleCredentialsJSON(rawJSON)
	if err != nil {
		return "", err
	}
	state.GoogleClientID = clientID
	state.GoogleClientSecret = clientSecret
	if err := saveState(e.statePath, state); err != nil {
		return "", err
	}
	return clientID, nil
}

// AddLocalAccount registers a virtual drive mount or local directory as a first-class account.
func (e *Engine) AddLocalAccount(ctx context.Context, label, localPath string) (Account, error) {
	rawPath := strings.TrimSpace(localPath)
	if rawPath == "" {
		return Account{}, errors.New("informe o caminho da pasta ou unidade virtual")
	}
	cleaned := filepath.Clean(rawPath)
	info, err := os.Stat(cleaned)
	if err != nil {
		return Account{}, fmt.Errorf("pasta nao encontrada: %s", cleaned)
	}
	if !info.IsDir() {
		return Account{}, fmt.Errorf("o caminho nao e uma pasta: %s", cleaned)
	}
	label = strings.TrimSpace(label)
	if label == "" {
		base := filepath.Base(cleaned)
		if base == "" || base == "." || base == string(filepath.Separator) {
			label = cleaned
		} else {
			label = base
		}
	}

	var quota Quota
	if bin, binErr := e.ensureBinary(); binErr == nil {
		quota = e.fetchQuota(ctx, bin, cleaned)
	}

	e.mu.Lock()
	defer e.mu.Unlock()
	state, _ := loadState(e.statePath)

	for id, existing := range state.Accounts {
		if existing.Provider == ProviderLocal && sameLocalPath(existing.LocalPath, cleaned) {
			existing.Name = label
			existing.Email = label
			existing.LocalPath = cleaned
			existing.Quota = quota
			state.Accounts[id] = existing
			if err := saveState(e.statePath, state); err != nil {
				return existing, err
			}
			return existing, nil
		}
	}

	id, err := randomID("local")
	if err != nil {
		return Account{}, fmt.Errorf("gerar identificador da pasta: %w", err)
	}
	account := Account{
		ID:        id,
		Provider:  ProviderLocal,
		Email:     label,
		Name:      label,
		LocalPath: cleaned,
		Quota:     quota,
		AddedAt:   time.Now().UTC(),
	}
	state.Accounts[id] = account
	if err := saveState(e.statePath, state); err != nil {
		return account, err
	}
	return account, nil
}

func sameLocalPath(a, b string) bool {
	ca, cb := filepath.Clean(a), filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(ca, cb)
	}
	return ca == cb
}

func (e *Engine) lookupLocalPath(accountID string) (string, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	state, _ := loadState(e.statePath)
	acc, ok := state.Accounts[accountID]
	if !ok || acc.Provider != ProviderLocal || strings.TrimSpace(acc.LocalPath) == "" {
		return "", false
	}
	return acc.LocalPath, true
}

func (e *Engine) accountTarget(accountID, relPath string) string {
	if localRoot, ok := e.lookupLocalPath(accountID); ok {
		if relPath == "" {
			return localRoot
		}
		return filepath.Join(localRoot, filepath.FromSlash(relPath))
	}
	return accountID + ":" + relPath
}

const (
	authPortAddr = "127.0.0.1:53682"
	authTimeout  = 5 * time.Minute
)

// FreeAuthPortForTest exposes freeAuthPort for external integration tests.
func FreeAuthPortForTest(ctx context.Context) error {
	return freeAuthPort(ctx)
}

func freeAuthPort(ctx context.Context) error {
	ln, err := net.Listen("tcp", authPortAddr)
	if err == nil {
		_ = ln.Close()
		return nil
	}
	killOrphanedRcloneAuthorize(ctx)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(150 * time.Millisecond):
		}
		ln, err = net.Listen("tcp", authPortAddr)
		if err == nil {
			_ = ln.Close()
			return nil
		}
	}
	return errors.New("A porta local 53682 esta ocupada por outro programa. Feche o processo que usa a porta 53682 e tente novamente.")
}

// Connect performs 1-click browser authorization via rclone's built-in OAuth apps
// (or optional saved/custom client credentials) and saves the remote account.
func (e *Engine) Connect(ctx context.Context, provider, customClientID, customClientSecret string) (Account, error) {
	backend, prefix, err := backendForProvider(provider)
	if err != nil {
		return Account{}, err
	}
	bin, err := e.ensureBinary()
	if err != nil {
		return Account{}, err
	}
	if err := os.MkdirAll(e.appDir, 0o700); err != nil {
		return Account{}, fmt.Errorf("criar pasta de configuracao: %w", err)
	}

	customClientID = strings.TrimSpace(customClientID)
	customClientSecret = strings.TrimSpace(customClientSecret)
	providedCustom := customClientID != ""

	if provider == ProviderGoogle && customClientID == "" {
		e.mu.Lock()
		state, _ := loadState(e.statePath)
		customClientID = strings.TrimSpace(state.GoogleClientID)
		customClientSecret = strings.TrimSpace(state.GoogleClientSecret)
		e.mu.Unlock()
	}
	if provider == ProviderGoogle && customClientID == "" {
		return Account{}, errors.New("Para conectar Google Drive direto na nuvem sem Erro 403, importe seu arquivo client_secret_*.json (1 vez) ou use o Drive Virtual (zero Client ID).")
	}

	if _, isExec := e.runner.(execRunner); isExec {
		if err := freeAuthPort(ctx); err != nil {
			return Account{}, err
		}
	}

	authArgs := []string{"authorize", backend}
	if customClientID != "" {
		authArgs = append(authArgs, customClientID, customClientSecret)
	}
	authCtx, cancelAuth := context.WithTimeout(ctx, authTimeout)
	defer cancelAuth()
	stdout, stderr, err := e.runner.Run(authCtx, bin, authArgs...)
	if err != nil {
		if ctx.Err() != nil {
			return Account{}, errors.New("login cancelado")
		}
		if errors.Is(authCtx.Err(), context.DeadlineExceeded) {
			return Account{}, errors.New("tempo de login esgotado (5 min). Tente novamente.")
		}
		detail := compactError(stderr, stdout, err)
		lower := strings.ToLower(detail)
		if provider == ProviderGoogle && (strings.Contains(lower, "rate_limit_exceeded") || strings.Contains(lower, "403")) {
			return Account{}, fmt.Errorf("limite de logins do Google atingido (Erro 403). Use 'Drive Virtual / Pasta do PC' (zero Client ID) ou importe seu JSON do Google Cloud 1 vez em Opcoes avancadas. Detalhe: %s", detail)
		}
		return Account{}, fmt.Errorf("falha ao autorizar no navegador: %s", detail)
	}

	tokenJSON, err := extractAuthToken(stdout, stderr)
	if err != nil {
		return Account{}, err
	}

	remoteName, err := randomID(prefix)
	if err != nil {
		return Account{}, fmt.Errorf("gerar identificador da conta: %w", err)
	}

	accessToken := extractAccessToken(tokenJSON)
	var probedEmail, probedName string
	var probedDriveID, probedDriveType string
	if provider == ProviderMicrosoft {
		probedDriveID, probedDriveType, probedEmail, probedName = e.probeOneDrive(ctx, accessToken)
	}

	createArgs := []string{"--config", e.configPath, "config", "create", remoteName, backend}
	if backend == "drive" {
		createArgs = append(createArgs, "scope=drive")
	}
	createArgs = append(createArgs, "token="+tokenJSON)
	if backend == "onedrive" && probedDriveID != "" {
		createArgs = append(createArgs, "drive_id="+probedDriveID)
		if probedDriveType != "" {
			createArgs = append(createArgs, "drive_type="+probedDriveType)
		}
	}
	if customClientID != "" {
		createArgs = append(createArgs, "client_id="+customClientID)
		if customClientSecret != "" {
			createArgs = append(createArgs, "client_secret="+customClientSecret)
		}
	}
	createArgs = append(createArgs, "--non-interactive")

	stepOut, stepErr, err := e.runner.Run(ctx, bin, createArgs...)
	if err != nil {
		_, _, _ = e.runner.Run(context.Background(), bin, "--config", e.configPath, "config", "delete", remoteName)
		return Account{}, friendlyOneDriveError(provider, fmt.Errorf("falha ao salvar conta: %s", compactError(stepErr, stepOut, err)))
	}

	if err := e.finishConfigSteps(ctx, bin, remoteName, stepOut); err != nil {
		_, _, _ = e.runner.Run(context.Background(), bin, "--config", e.configPath, "config", "delete", remoteName)
		return Account{}, friendlyOneDriveError(provider, err)
	}

	email, name := e.fetchUserInfo(ctx, bin, remoteName)
	quota := e.fetchQuota(ctx, bin, remoteName)
	if provider == ProviderMicrosoft {
		if email == "" {
			email = probedEmail
		}
		if name == "" {
			name = probedName
		}
	} else if provider == ProviderGoogle && (email == "" || !quota.Known) {
		gEmail, gName, gQuota := e.probeGoogleProfile(ctx, accessToken)
		if email == "" {
			email = gEmail
		}
		if name == "" {
			name = gName
		}
		if !quota.Known && gQuota.Known {
			quota = gQuota
		}
	}
	if email == "" {
		if provider == ProviderGoogle {
			email = "Google Drive (" + remoteName + ")"
		} else {
			email = "OneDrive (" + remoteName + ")"
		}
	}

	account := Account{
		ID:       remoteName,
		Provider: provider,
		Email:    email,
		Name:     name,
		Quota:    quota,
		AddedAt:  time.Now().UTC(),
	}

	e.mu.Lock()
	state, _ := loadState(e.statePath)
	var staleIDs []string
	if email != "" && !strings.HasPrefix(email, "Google Drive (") && !strings.HasPrefix(email, "OneDrive (") {
		for existingID, existing := range state.Accounts {
			if existingID != remoteName && existing.Provider == provider && strings.EqualFold(existing.Email, email) {
				staleIDs = append(staleIDs, existingID)
				delete(state.Accounts, existingID)
			}
		}
	}
	state.Accounts[remoteName] = account
	if provider == ProviderGoogle && providedCustom {
		state.GoogleClientID = customClientID
		state.GoogleClientSecret = customClientSecret
	}
	saveErr := saveState(e.statePath, state)
	e.mu.Unlock()

	for _, oldID := range staleIDs {
		_, _, _ = e.runner.Run(context.Background(), bin, "--config", e.configPath, "config", "delete", oldID)
	}
	if saveErr != nil {
		return account, saveErr
	}
	return account, nil
}

type configStep struct {
	State  string `json:"State"`
	Error  string `json:"Error"`
	Option struct {
		Name       string `json:"Name"`
		Default    any    `json:"Default"`
		DefaultStr string `json:"DefaultStr"`
		Examples   []struct {
			Value string `json:"Value"`
			Help  string `json:"Help"`
		} `json:"Examples"`
	} `json:"Option"`
}

func friendlyOneDriveError(provider string, err error) error {
	if err == nil || provider != ProviderMicrosoft {
		return err
	}
	if strings.Contains(strings.ToLower(err.Error()), "objecthandle is invalid") {
		return fmt.Errorf("erro conhecido da Microsoft Graph API (ObjectHandle is Invalid) ao acessar o OneDrive na nuvem. Use o botao '+ Adicionar OneDrive Local' no card OneDrive (usa o cliente oficial ja conectado no Windows, sem erro). Detalhe: %s", err.Error())
	}
	return err
}

func (e *Engine) finishConfigSteps(ctx context.Context, bin, remoteName string, initialOut []byte) error {
	raw := bytes.TrimSpace(initialOut)
	triedDrives := make(map[string]bool)
	lastDriveID := ""
	for stepIdx := 0; stepIdx < maxConfigSteps; stepIdx++ {
		if len(raw) == 0 {
			return nil
		}
		var step configStep
		if err := json.Unmarshal(raw, &step); err != nil {
			// If rclone returned plain text or non-step JSON without State, consider config complete.
			return nil
		}
		if step.Error != "" {
			if step.State != "" && step.Option.Name == "config_driveid" {
				if lastDriveID != "" {
					triedDrives[lastDriveID] = true
				}
				next := chooseConfigAnswer(step, triedDrives)
				if next == "" || triedDrives[next] {
					return fmt.Errorf("erro ao configurar conta: %s", step.Error)
				}
				triedDrives[next] = true
				lastDriveID = next
				out, stderr, err := e.runner.Run(
					ctx, bin,
					"--config", e.configPath,
					"config", "update", remoteName,
					"--continue",
					"--state", step.State,
					"--result", next,
					"--non-interactive",
				)
				if err != nil {
					return fmt.Errorf("falha na configuracao automatica da conta (%s): %s", step.Option.Name, compactError(stderr, out, err))
				}
				raw = bytes.TrimSpace(out)
				continue
			}
			return fmt.Errorf("erro ao configurar conta: %s", step.Error)
		}
		if step.State == "" {
			return nil
		}
		answer := chooseConfigAnswer(step, triedDrives)
		if step.Option.Name == "config_driveid" && answer != "" {
			triedDrives[answer] = true
			lastDriveID = answer
		}
		out, stderr, err := e.runner.Run(
			ctx, bin,
			"--config", e.configPath,
			"config", "update", remoteName,
			"--continue",
			"--state", step.State,
			"--result", answer,
			"--non-interactive",
		)
		if err != nil {
			return fmt.Errorf("falha na configuracao automatica da conta (%s): %s", step.Option.Name, compactError(stderr, out, err))
		}
		raw = bytes.TrimSpace(out)
	}
	return errors.New("numero maximo de etapas de configuracao automatica excedido")
}

func chooseConfigAnswer(step configStep, triedDrives map[string]bool) string {
	switch step.Option.Name {
	case "config_change_team_drive":
		return "false"
	case "config_type":
		return "onedrive"
	case "config_drive_ok":
		return "true"
	case "config_is_local":
		return "false"
	case "config_driveid":
		pick := func(match func(value, help string) bool) string {
			for _, ex := range step.Option.Examples {
				if triedDrives[ex.Value] {
					continue
				}
				if match(ex.Value, strings.ToLower(ex.Help)) {
					return ex.Value
				}
			}
			return ""
		}
		// 1. personal without "b!" prefix
		if v := pick(func(val, help string) bool {
			return strings.Contains(help, "personal") && !strings.HasPrefix(strings.TrimSpace(val), "b!")
		}); v != "" {
			return v
		}
		// 2. any personal
		if v := pick(func(_, help string) bool {
			return strings.Contains(help, "personal")
		}); v != "" {
			return v
		}
		// 3. business
		if v := pick(func(_, help string) bool {
			return strings.Contains(help, "business")
		}); v != "" {
			return v
		}
		// 4. any other untried drive
		if v := pick(func(val, _ string) bool {
			return val != ""
		}); v != "" {
			return v
		}
		if step.Option.DefaultStr != "" && !triedDrives[step.Option.DefaultStr] {
			return step.Option.DefaultStr
		}
		return ""
	}
	if step.Option.DefaultStr != "" {
		return step.Option.DefaultStr
	}
	if step.Option.Default != nil {
		return fmt.Sprint(step.Option.Default)
	}
	if len(step.Option.Examples) > 0 {
		return step.Option.Examples[0].Value
	}
	return ""
}

func extractAuthToken(stdout, stderr []byte) (string, error) {
	combined := string(stdout) + "\n" + string(stderr)
	const startMarker = "--->"
	const endMarker = "<---End paste"

	if startIdx := strings.Index(combined, startMarker); startIdx >= 0 {
		rest := combined[startIdx+len(startMarker):]
		if endIdx := strings.Index(rest, endMarker); endIdx >= 0 {
			candidate := strings.TrimSpace(rest[:endIdx])
			if isValidTokenJSON(candidate) {
				return candidate, nil
			}
		}
	}

	// Fallback: scan lines for a JSON object containing non-empty access_token.
	for _, line := range strings.Split(combined, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "{") && strings.HasSuffix(trimmed, "}") && isValidTokenJSON(trimmed) {
			return trimmed, nil
		}
	}
	return "", errors.New("nao foi possivel obter o token de autorizacao do navegador")
}

func isValidTokenJSON(raw string) bool {
	var parsed map[string]any
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		return false
	}
	tok, ok := parsed["access_token"].(string)
	return ok && tok != ""
}

func (e *Engine) fetchUserInfo(ctx context.Context, bin, remoteName string) (email, name string) {
	out, _, err := e.runner.Run(ctx, bin, "--config", e.configPath, "config", "userinfo", remoteName+":", "--json")
	if err != nil {
		return "", ""
	}
	return parseUserInfo(out)
}

func parseUserInfo(raw []byte) (email, name string) {
	var payload map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil {
		return "", ""
	}
	var walk func(m map[string]any)
	walk = func(m map[string]any) {
		for k, v := range m {
			lk := strings.ToLower(k)
			switch val := v.(type) {
			case string:
				sv := strings.TrimSpace(val)
				if sv == "" {
					continue
				}
				if email == "" && (lk == "email" || lk == "emailaddress" || lk == "mail" || lk == "userprincipalname") {
					email = sv
				}
				if name == "" && (lk == "displayname" || lk == "name" || lk == "username") {
					name = sv
				}
			case map[string]any:
				walk(val)
			}
		}
	}
	walk(payload)
	if email == "" && strings.Contains(name, "@") {
		email = name
	}
	return email, name
}

func (e *Engine) fetchQuota(ctx context.Context, bin, target string) Quota {
	q, _ := e.fetchQuotaErr(ctx, bin, target)
	return q
}

func (e *Engine) fetchQuotaErr(ctx context.Context, bin, target string) (Quota, error) {
	if !strings.Contains(target, ":") && !filepath.IsAbs(target) {
		target = target + ":"
	}
	out, stderr, err := e.runner.Run(ctx, bin, "--config", e.configPath, "about", target, "--json")
	if err != nil {
		return Quota{}, fmt.Errorf("consultar espaco da conta: %s", compactError(stderr, out, err))
	}
	var parsed struct {
		Total *int64 `json:"total"`
		Used  *int64 `json:"used"`
		Free  *int64 `json:"free"`
	}
	if err := json.Unmarshal(out, &parsed); err != nil {
		return Quota{}, fmt.Errorf("ler resposta de espaco da conta: %w", err)
	}
	q := Quota{Known: true}
	if parsed.Total != nil {
		q.Total = *parsed.Total
	}
	if parsed.Used != nil {
		q.Used = *parsed.Used
	}
	if parsed.Free != nil {
		q.Free = *parsed.Free
	} else if parsed.Total != nil && parsed.Used != nil && *parsed.Total >= *parsed.Used {
		q.Free = *parsed.Total - *parsed.Used
	} else {
		q.Known = false
	}
	return q, nil
}

type listRemoteItem struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

// ListAccounts returns all connected Google Drive, OneDrive, and local/virtual drive accounts.
func (e *Engine) ListAccounts(ctx context.Context) ([]Account, error) {
	e.mu.Lock()
	state, _ := loadState(e.statePath)
	e.mu.Unlock()

	accounts := make([]Account, 0)
	for _, acc := range state.Accounts {
		if acc.Provider == ProviderLocal && strings.TrimSpace(acc.LocalPath) != "" {
			accounts = append(accounts, acc)
		}
	}

	if bin, err := e.ensureBinary(); err == nil {
		if stdout, _, runErr := e.runner.Run(ctx, bin, "--config", e.configPath, "listremotes", "--json"); runErr == nil {
			trimmed := bytes.TrimSpace(stdout)
			if len(trimmed) > 0 {
				var remotes []listRemoteItem
				if err := json.Unmarshal(trimmed, &remotes); err != nil {
					return nil, fmt.Errorf("ler contas conectadas: %w", err)
				}
				for _, r := range remotes {
					provider, ok := providerForBackend(r.Type)
					if !ok {
						continue
					}
					acc, exists := state.Accounts[r.Name]
					if !exists {
						acc = Account{
							ID:       r.Name,
							Provider: provider,
							Email:    r.Name,
						}
					} else {
						acc.Provider = provider
					}
					accounts = append(accounts, acc)
				}
			}
		}
	}

	sort.Slice(accounts, func(i, j int) bool {
		if accounts[i].Provider != accounts[j].Provider {
			return accounts[i].Provider < accounts[j].Provider
		}
		return strings.ToLower(accounts[i].Email) < strings.ToLower(accounts[j].Email)
	})
	return accounts, nil
}

// RefreshQuota fetches updated storage quota for a cloud or local account and persists it.
func (e *Engine) RefreshQuota(ctx context.Context, remoteID string) (Account, error) {
	if strings.TrimSpace(remoteID) == "" {
		return Account{}, errors.New("conta invalida")
	}
	bin, err := e.ensureBinary()
	if err != nil {
		return Account{}, err
	}
	quota, qErr := e.fetchQuotaErr(ctx, bin, e.accountTarget(remoteID, ""))
	if qErr != nil {
		return Account{}, errors.New(friendlyTransferError(qErr.Error()))
	}

	e.mu.Lock()
	state, _ := loadState(e.statePath)
	acc, ok := state.Accounts[remoteID]
	if !ok {
		acc = Account{ID: remoteID, Email: remoteID}
	}
	acc.Quota = quota
	state.Accounts[remoteID] = acc
	_ = saveState(e.statePath, state)
	e.mu.Unlock()
	return acc, nil
}

// RemoveAccount deletes a cloud remote from rclone.conf and/or removes the account from local state.
func (e *Engine) RemoveAccount(ctx context.Context, remoteID string) error {
	if strings.TrimSpace(remoteID) == "" {
		return errors.New("conta invalida")
	}
	e.mu.Lock()
	state, _ := loadState(e.statePath)
	acc, exists := state.Accounts[remoteID]
	isLocal := exists && acc.Provider == ProviderLocal
	e.mu.Unlock()

	if !isLocal {
		bin, err := e.ensureBinary()
		if err != nil {
			return err
		}
		stdout, stderr, err := e.runner.Run(ctx, bin, "--config", e.configPath, "config", "delete", remoteID)
		if err != nil {
			return fmt.Errorf("remover conta: %s", compactError(stderr, stdout, err))
		}
	}

	e.mu.Lock()
	state, _ = loadState(e.statePath)
	delete(state.Accounts, remoteID)
	saveErr := saveState(e.statePath, state)
	e.mu.Unlock()
	return saveErr
}

func normalizePreferences(p Preferences) Preferences {
	if p.Theme != "light" && p.Theme != "dark" {
		p.Theme = "dark"
	}
	if p.DefaultMode != string(ModeNewOnly) {
		p.DefaultMode = string(ModeSmart)
	}
	if p.DefaultTransfers != 2 && p.DefaultTransfers != 4 && p.DefaultTransfers != 6 {
		p.DefaultTransfers = defaultTransfers
	}
	if p.AutoSubfolder == nil {
		t := true
		p.AutoSubfolder = &t
	}
	return p
}

// GetPreferences returns stored user preferences with safe defaults applied.
func (e *Engine) GetPreferences() Preferences {
	e.mu.Lock()
	defer e.mu.Unlock()
	state, _ := loadState(e.statePath)
	return normalizePreferences(state.Preferences)
}

// SavePreferences validates and persists user preferences in state.json.
func (e *Engine) SavePreferences(p Preferences) (Preferences, error) {
	p = normalizePreferences(p)
	e.mu.Lock()
	defer e.mu.Unlock()
	state, _ := loadState(e.statePath)
	state.Preferences = p
	if err := saveState(e.statePath, state); err != nil {
		return p, err
	}
	return p, nil
}

// History returns saved migration history records (most recent first).
func (e *Engine) History() []HistoryRecord {
	e.mu.Lock()
	defer e.mu.Unlock()
	state, _ := loadState(e.statePath)
	out := make([]HistoryRecord, len(state.History))
	copy(out, state.History)
	return out
}

// ClearHistory removes all saved migration history records while keeping accounts, credentials, and preferences intact.
func (e *Engine) ClearHistory() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	state, _ := loadState(e.statePath)
	state.History = []HistoryRecord{}
	return saveState(e.statePath, state)
}

// ListFolders lists child directories inside remoteID:relPath (or local directory for local accounts).
func (e *Engine) ListFolders(ctx context.Context, remoteID, relPath string) ([]Folder, error) {
	if strings.TrimSpace(remoteID) == "" {
		return nil, errors.New("selecione uma conta")
	}
	clean, err := cleanRemotePath(relPath)
	if err != nil {
		return nil, err
	}
	if localRoot, ok := e.lookupLocalPath(remoteID); ok {
		dir := localRoot
		if clean != "" {
			dir = filepath.Join(localRoot, filepath.FromSlash(clean))
		}
		entries, readErr := os.ReadDir(dir)
		if readErr != nil {
			return nil, fmt.Errorf("listar pastas locais: %w", readErr)
		}
		folders := make([]Folder, 0, len(entries))
		for _, item := range entries {
			if !item.IsDir() {
				continue
			}
			name := item.Name()
			if strings.EqualFold(name, "$RECYCLE.BIN") || strings.EqualFold(name, "System Volume Information") {
				continue
			}
			joined := name
			if clean != "" {
				joined = clean + "/" + name
			}
			folders = append(folders, Folder{Name: name, Path: joined})
		}
		sort.Slice(folders, func(i, j int) bool {
			return strings.ToLower(folders[i].Name) < strings.ToLower(folders[j].Name)
		})
		return folders, nil
	}

	bin, err := e.ensureBinary()
	if err != nil {
		return nil, err
	}
	target := remoteID + ":" + clean
	stdout, stderr, err := e.runner.Run(ctx, bin, "--config", e.configPath, "lsjson", "--dirs-only", target)
	if err != nil {
		return nil, fmt.Errorf("listar pastas: %s", compactError(stderr, stdout, err))
	}
	var entries []struct {
		Name  string `json:"Name"`
		IsDir bool   `json:"IsDir"`
	}
	if err := json.Unmarshal(stdout, &entries); err != nil {
		return nil, fmt.Errorf("ler lista de pastas: %w", err)
	}
	folders := make([]Folder, 0, len(entries))
	for _, item := range entries {
		if !item.IsDir || item.Name == "" {
			continue
		}
		joined := item.Name
		if clean != "" {
			joined = clean + "/" + item.Name
		}
		folders = append(folders, Folder{Name: item.Name, Path: joined})
	}
	sort.Slice(folders, func(i, j int) bool {
		return strings.ToLower(folders[i].Name) < strings.ToLower(folders[j].Name)
	})
	return folders, nil
}

func cleanRemotePath(raw string) (string, error) {
	trimmed := strings.TrimSpace(strings.ReplaceAll(raw, "\\", "/"))
	trimmed = strings.Trim(trimmed, "/")
	if trimmed == "" || trimmed == "." {
		return "", nil
	}
	cleaned := path.Clean(trimmed)
	if cleaned == "." {
		return "", nil
	}
	if cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.Contains(cleaned, "/../") {
		return "", errors.New("caminho de pasta invalido")
	}
	return cleaned, nil
}

func normalizeRequest(req MigrateRequest) (MigrateRequest, error) {
	req.SourceAccount = strings.TrimSpace(req.SourceAccount)
	req.DestinationAccount = strings.TrimSpace(req.DestinationAccount)
	if req.SourceAccount == "" || req.DestinationAccount == "" {
		return req, errors.New("selecione as contas de origem e destino")
	}
	srcPath, err := cleanRemotePath(req.SourcePath)
	if err != nil {
		return req, err
	}
	dstPath, err := cleanRemotePath(req.DestinationPath)
	if err != nil {
		return req, err
	}
	req.SourcePath = srcPath
	req.DestinationPath = dstPath
	if req.SourceAccount == req.DestinationAccount && req.SourcePath == req.DestinationPath {
		return req, errors.New("origem e destino nao podem ser a mesma pasta")
	}
	if req.Mode != string(ModeNewOnly) {
		req.Mode = string(ModeSmart)
	}
	if req.Transfers <= 0 {
		req.Transfers = defaultTransfers
	}
	if req.Transfers > 8 {
		req.Transfers = 8
	}
	return req, nil
}

func modeFlag(mode string) string {
	if mode == string(ModeNewOnly) {
		return "--ignore-existing"
	}
	return "--update"
}

type jsonLogLine struct {
	Level   string     `json:"level"`
	Msg     string     `json:"msg"`
	Skipped string     `json:"skipped"`
	Size    int64      `json:"size"`
	Object  string     `json:"object"`
	Stats   *statsJSON `json:"stats"`
}

type statsJSON struct {
	Bytes          int64              `json:"bytes"`
	TotalBytes     int64              `json:"totalBytes"`
	Transfers      int                `json:"transfers"`
	TotalTransfers int                `json:"totalTransfers"`
	Checks         int                `json:"checks"`
	Errors         int                `json:"errors"`
	Speed          float64            `json:"speed"`
	ETA            *int64             `json:"eta"`
	ElapsedTime    float64            `json:"elapsedTime"`
	Transferring   []transferringJSON `json:"transferring"`
}

type transferringJSON struct {
	Name       string  `json:"name"`
	Bytes      int64   `json:"bytes"`
	Size       int64   `json:"size"`
	Percentage int     `json:"percentage"`
	Speed      float64 `json:"speed"`
	ETA        *int64  `json:"eta"`
}

func extractErrorFromLogLine(line string) (string, bool) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return "", false
	}
	var entry jsonLogLine
	if json.Unmarshal([]byte(trimmed), &entry) == nil && (entry.Level != "" || entry.Msg != "" || entry.Stats != nil) {
		switch strings.ToLower(entry.Level) {
		case "error", "critical", "fatal", "panic":
			if entry.Msg != "" {
				return entry.Msg, true
			}
		}
		return "", false
	}
	lower := strings.ToLower(trimmed)
	if strings.Contains(lower, "critical") || strings.Contains(lower, "error") ||
		strings.Contains(lower, "fatal") || strings.Contains(lower, "failed") {
		if len(trimmed) > 400 {
			trimmed = trimmed[:400]
		}
		return trimmed, true
	}
	return "", false
}

func friendlyTransferError(raw string) string {
	lower := strings.ToLower(raw)
	switch {
	case strings.Contains(lower, "accessnotconfigured") || strings.Contains(lower, "has not been used in project"):
		return "Ative a Google Drive API no seu projeto do Google Cloud Console (APIs e serviços > Biblioteca > Google Drive API > Ativar) e tente novamente. Detalhe: " + raw
	case strings.Contains(lower, "insufficientpermissions") || strings.Contains(lower, "access_token_scope_insufficient"):
		return "Permissão do Google Drive não foi concedida no login. Remova a conta Google Drive, clique em '+ Conectar Google Drive (Nuvem)' e marque a caixa de acesso ao Google Drive. Detalhe: " + raw
	case strings.Contains(lower, "invalid_grant"):
		return "Sessão expirada ou revogada. Remova e reconecte a conta na aba Contas. Detalhe: " + raw
	case strings.Contains(lower, "objecthandle is invalid"):
		return "Erro da Microsoft Graph API (ObjectHandle is Invalid). Se persistir, use '+ Adicionar OneDrive Local' na aba Contas. Detalhe: " + raw
	default:
		return raw
	}
}

func (e *Engine) usesMicrosoftCloud(accountIDs ...string) bool {
	e.mu.Lock()
	state, _ := loadState(e.statePath)
	e.mu.Unlock()
	for _, id := range accountIDs {
		if acc, ok := state.Accounts[id]; ok {
			if acc.Provider == ProviderMicrosoft {
				return true
			}
		} else if strings.HasPrefix(id, "onedrive_") {
			return true
		}
	}
	return false
}

// DefaultMigrationFolder returns the automatic destination subfolder name for a source account.
func DefaultMigrationFolder(acc Account) string {
	switch acc.Provider {
	case ProviderGoogle:
		return "gdrive_migracao"
	case ProviderMicrosoft:
		return "onedrive_migracao"
	case ProviderLocal:
		hint := strings.ToLower(acc.Email + " " + acc.LocalPath)
		switch {
		case strings.Contains(hint, "onedrive"):
			return "onedrive_migracao"
		case strings.Contains(hint, "google"), strings.Contains(hint, "meu drive"), strings.Contains(hint, "my drive"):
			return "gdrive_migracao"
		default:
			return "pc_migracao"
		}
	default:
		return "migracao"
	}
}

// ResolveDestinationPath appends the source-specific migration subfolder when autoFolder is true,
// avoiding duplicate nesting when the destination path already ends with that folder.
func ResolveDestinationPath(src Account, basePath string, autoFolder bool) string {
	clean, err := cleanRemotePath(basePath)
	if err != nil {
		clean = strings.Trim(strings.ReplaceAll(strings.TrimSpace(basePath), "\\", "/"), "/")
	}
	if !autoFolder {
		return clean
	}
	folder := DefaultMigrationFolder(src)
	if clean == "" {
		return folder
	}
	lowerClean := strings.ToLower(clean)
	lowerFolder := strings.ToLower(folder)
	if lowerClean == lowerFolder || strings.HasSuffix(lowerClean, "/"+lowerFolder) {
		return clean
	}
	return clean + "/" + folder
}

func (e *Engine) lookupAccount(id string) Account {
	e.mu.Lock()
	state, _ := loadState(e.statePath)
	e.mu.Unlock()
	if acc, ok := state.Accounts[id]; ok {
		return acc
	}
	acc := Account{ID: id}
	switch {
	case strings.HasPrefix(id, "gdrive_"):
		acc.Provider = ProviderGoogle
	case strings.HasPrefix(id, "onedrive_"):
		acc.Provider = ProviderMicrosoft
	case strings.HasPrefix(id, "local_"):
		acc.Provider = ProviderLocal
	}
	return acc
}

func (e *Engine) resolveEffectiveRequest(req MigrateRequest) (effective MigrateRequest, reverseExclude string, err error) {
	effective, err = normalizeRequest(req)
	if err != nil {
		return effective, "", err
	}
	if effective.AutoSubfolder {
		srcAcc := e.lookupAccount(effective.SourceAccount)
		dstAcc := e.lookupAccount(effective.DestinationAccount)
		effective.DestinationPath = ResolveDestinationPath(srcAcc, effective.DestinationPath, true)
		if effective.SourcePath == "" {
			rev := DefaultMigrationFolder(dstAcc)
			own := DefaultMigrationFolder(srcAcc)
			if rev != "" && rev != own {
				reverseExclude = "/" + rev + "/**"
			}
		}
	}
	return effective, reverseExclude, nil
}

// Preview runs a dry-run incremental comparison without transferring any bytes.
func (e *Engine) Preview(ctx context.Context, req MigrateRequest) (PreviewResult, error) {
	return e.PreviewWithProgress(ctx, req, nil)
}

// PreviewWithProgress runs a dry-run incremental comparison and emits live scan metrics.
func (e *Engine) PreviewWithProgress(ctx context.Context, req MigrateRequest, onProgress func(PreviewProgress)) (PreviewResult, error) {
	req, reverseExclude, err := e.resolveEffectiveRequest(req)
	if err != nil {
		return PreviewResult{}, err
	}
	bin, err := e.ensureBinary()
	if err != nil {
		return PreviewResult{}, err
	}

	previewID, err := randomID("prev")
	if err != nil {
		return PreviewResult{}, err
	}
	result := PreviewResult{
		ID:                 previewID,
		SourceAccount:      req.SourceAccount,
		DestinationAccount: req.DestinationAccount,
		SourcePath:         req.SourcePath,
		DestinationPath:    req.DestinationPath,
		Mode:               req.Mode,
		Transfers:          req.Transfers,
		Items:              make([]PreviewItem, 0),
	}

	src := e.accountTarget(req.SourceAccount, req.SourcePath)
	dst := e.accountTarget(req.DestinationAccount, req.DestinationPath)
	args := []string{
		"copy", src, dst,
		"--config", e.configPath,
		"--dry-run",
		modeFlag(req.Mode),
		"--checkers", "16",
		"--modify-window", "2s",
		"--drive-export-formats", defaultExportList,
		"--stats", "1s",
		"--use-json-log",
		"--stats-log-level", "NOTICE",
		"-v",
	}
	if e.usesMicrosoftCloud(req.SourceAccount, req.DestinationAccount) {
		args = append(args, "--exclude", "/Personal Vault/**", "--exclude", "/Cofre Pessoal/**")
	}
	if reverseExclude != "" {
		args = append(args, "--exclude", reverseExclude)
	}

	prog := PreviewProgress{
		Active:    true,
		StartedAt: time.Now().UTC(),
	}
	if onProgress != nil {
		onProgress(prog)
	}

	var lastErrMsg string
	streamErr := e.runner.Stream(ctx, bin, args, func(line string) {
		if msg, isErr := extractErrorFromLogLine(line); isErr {
			lastErrMsg = msg
		}
		var entry jsonLogLine
		if json.Unmarshal([]byte(line), &entry) != nil {
			return
		}
		updated := false
		if entry.Object != "" {
			prog.Current = entry.Object
			updated = true
		}
		if entry.Skipped == "copy" && entry.Object != "" {
			if len(result.Items) < maxPreviewItems {
				result.Items = append(result.Items, PreviewItem{
					Path: entry.Object,
					Size: entry.Size,
				})
			} else {
				result.Truncated = true
			}
		}
		if entry.Stats != nil {
			result.Transfers = entry.Stats.TotalTransfers
			if result.Transfers == 0 && entry.Stats.Transfers > 0 {
				result.Transfers = entry.Stats.Transfers
			}
			result.TotalBytes = entry.Stats.TotalBytes
			if result.TotalBytes == 0 && entry.Stats.Bytes > 0 {
				result.TotalBytes = entry.Stats.Bytes
			}
			result.Checked = entry.Stats.Checks
			result.Errors = entry.Stats.Errors
			prog.Checked = result.Checked
			prog.Transfers = result.Transfers
			prog.TotalBytes = result.TotalBytes
			prog.ElapsedSec = entry.Stats.ElapsedTime
			updated = true
		}
		if updated && onProgress != nil {
			onProgress(prog)
		}
	})
	if streamErr != nil {
		if ctx.Err() != nil {
			return result, errors.New("analise cancelada")
		}
		if lastErrMsg != "" {
			return result, fmt.Errorf("falha na analise: %s", friendlyTransferError(lastErrMsg))
		}
		return result, fmt.Errorf("falha na analise: %w", streamErr)
	}

	// Non-fatal quota check on destination.
	quota := e.fetchQuota(ctx, bin, e.accountTarget(req.DestinationAccount, ""))
	if quota.Known {
		result.DestQuotaKnown = true
		result.DestFreeBytes = quota.Free
		result.InsufficientSpace = result.TotalBytes > quota.Free
	}
	return result, nil
}

// Migrate streams files directly in RAM from source to destination using rclone copy.
// It never deletes source or destination files and writes no temporary files to disk.
func (e *Engine) Migrate(ctx context.Context, req MigrateRequest, onProgress func(JobProgress)) (JobProgress, error) {
	req, reverseExclude, err := e.resolveEffectiveRequest(req)
	if err != nil {
		return JobProgress{}, err
	}
	bin, err := e.ensureBinary()
	if err != nil {
		return JobProgress{}, err
	}

	jobID, err := randomID("job")
	if err != nil {
		return JobProgress{}, err
	}
	started := time.Now().UTC()
	progress := JobProgress{
		ID:                 jobID,
		State:              "running",
		SourceAccount:      req.SourceAccount,
		DestinationAccount: req.DestinationAccount,
		SourcePath:         req.SourcePath,
		DestinationPath:    req.DestinationPath,
		Mode:               req.Mode,
		Active:             make([]ActiveTransfer, 0),
		StartedAt:          started,
	}
	if onProgress != nil {
		onProgress(cloneProgress(progress))
	}

	src := e.accountTarget(req.SourceAccount, req.SourcePath)
	dst := e.accountTarget(req.DestinationAccount, req.DestinationPath)
	args := []string{
		"copy", src, dst,
		"--config", e.configPath,
		modeFlag(req.Mode),
		"--transfers", strconv.Itoa(req.Transfers),
		"--checkers", "16",
		"--modify-window", "2s",
		"--buffer-size", "16M",
		"--drive-export-formats", defaultExportList,
		"--retries", "5",
		"--low-level-retries", "10",
		"--stats", "1s",
		"--stats-log-level", "NOTICE",
		"--use-json-log",
	}
	if e.usesMicrosoftCloud(req.SourceAccount, req.DestinationAccount) {
		args = append(args, "--exclude", "/Personal Vault/**", "--exclude", "/Cofre Pessoal/**")
	}
	if reverseExclude != "" {
		args = append(args, "--exclude", reverseExclude)
	}

	onLine := func(line string) {
		updated := false
		if msg, isErr := extractErrorFromLogLine(line); isErr {
			progress.LastError = friendlyTransferError(msg)
			updated = true
		}
		var entry jsonLogLine
		if json.Unmarshal([]byte(line), &entry) == nil && entry.Stats != nil {
			progress.Bytes = entry.Stats.Bytes
			progress.TotalBytes = entry.Stats.TotalBytes
			progress.Transfers = entry.Stats.Transfers
			progress.TotalTransfers = entry.Stats.TotalTransfers
			progress.Checks = entry.Stats.Checks
			progress.Errors = entry.Stats.Errors
			progress.Speed = entry.Stats.Speed
			progress.ETA = entry.Stats.ETA
			progress.ElapsedSec = entry.Stats.ElapsedTime
			active := make([]ActiveTransfer, 0, len(entry.Stats.Transferring))
			for _, t := range entry.Stats.Transferring {
				active = append(active, ActiveTransfer{
					Name:       t.Name,
					Bytes:      t.Bytes,
					Size:       t.Size,
					Percentage: t.Percentage,
					Speed:      t.Speed,
					ETA:        t.ETA,
				})
			}
			progress.Active = active
			updated = true
		}
		if updated && onProgress != nil {
			onProgress(cloneProgress(progress))
		}
	}

	defer func() {
		e.activeMu.Lock()
		e.activePause = nil
		e.activeResume = nil
		e.activePaused = false
		e.activeMu.Unlock()
	}()

	var streamErr error
	if ctrl, ok := e.runner.(ControllableRunner); ok {
		streamErr = ctrl.StreamControlled(ctx, bin, args, func(pause, resume func() error) {
			e.activeMu.Lock()
			e.activePause = pause
			e.activeResume = resume
			e.activePaused = false
			e.activeMu.Unlock()
		}, onLine)
	} else {
		streamErr = e.runner.Stream(ctx, bin, args, onLine)
	}

	finished := time.Now().UTC()
	progress.FinishedAt = &finished
	progress.Active = nil
	progress.CanResume = false

	switch {
	case ctx.Err() != nil:
		progress.State = "paused"
		if progress.LastError == "" {
			progress.LastError = "Migracao encerrada pelo usuario."
		}
	case streamErr == nil && progress.Errors == 0:
		progress.State = "completed"
	default:
		progress.State = "failed"
		if progress.LastError == "" && streamErr != nil {
			progress.LastError = streamErr.Error()
		}
	}

	e.recordHistory(progress)
	if onProgress != nil {
		onProgress(cloneProgress(progress))
	}
	return progress, streamErr
}

func (e *Engine) recordHistory(job JobProgress) {
	e.mu.Lock()
	defer e.mu.Unlock()
	state, _ := loadState(e.statePath)

	formatLabel := func(id string) string {
		acc, ok := state.Accounts[id]
		if !ok || acc.Email == "" {
			return id
		}
		prefix := providerDisplayName(acc.Provider) + " ("
		if strings.HasPrefix(acc.Email, prefix) {
			return acc.Email
		}
		return prefix + acc.Email + ")"
	}
	srcLabel := formatLabel(job.SourceAccount)
	dstLabel := formatLabel(job.DestinationAccount)
	finishedAt := time.Now().UTC()
	if job.FinishedAt != nil {
		finishedAt = *job.FinishedAt
	}
	record := HistoryRecord{
		ID:                 job.ID,
		SourceAccount:      job.SourceAccount,
		SourceLabel:        srcLabel,
		DestinationAccount: job.DestinationAccount,
		DestinationLabel:   dstLabel,
		SourcePath:         job.SourcePath,
		DestinationPath:    job.DestinationPath,
		Mode:               job.Mode,
		State:              job.State,
		CopiedFiles:        job.Transfers,
		SkippedChecks:      job.Checks,
		BytesCopied:        job.Bytes,
		Errors:             job.Errors,
		LastError:          job.LastError,
		StartedAt:          job.StartedAt,
		FinishedAt:         finishedAt,
	}
	state.History = append([]HistoryRecord{record}, state.History...)
	_ = saveState(e.statePath, state)
}

func providerDisplayName(provider string) string {
	switch provider {
	case ProviderGoogle:
		return "Google Drive"
	case ProviderMicrosoft:
		return "OneDrive"
	case ProviderLocal:
		return "Drive Virtual / PC"
	default:
		return provider
	}
}

func cloneProgress(p JobProgress) JobProgress {
	cp := p
	if p.Active != nil {
		cp.Active = make([]ActiveTransfer, len(p.Active))
		copy(cp.Active, p.Active)
	}
	if p.ETA != nil {
		v := *p.ETA
		cp.ETA = &v
	}
	if p.FinishedAt != nil {
		t := *p.FinishedAt
		cp.FinishedAt = &t
	}
	return cp
}

func compactError(stderr, stdout []byte, fallback error) string {
	text := strings.TrimSpace(string(stderr))
	if text == "" {
		text = strings.TrimSpace(string(stdout))
	}
	if text == "" && fallback != nil {
		return fallback.Error()
	}
	lines := strings.Split(text, "\n")
	last := strings.TrimSpace(lines[len(lines)-1])
	if len(last) > 300 {
		last = last[:300]
	}
	return last
}
