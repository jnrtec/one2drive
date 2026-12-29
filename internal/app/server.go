package app

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"time"

	"one2drive/internal/engine"
)

const tokenHeader = "X-One2Drive-Token"

// Backend abstracts the migration engine for server unit tests.
type Backend interface {
	Status(ctx context.Context) engine.EngineStatus
	Install(ctx context.Context) (engine.EngineStatus, error)
	CheckDependencies(ctx context.Context) []engine.DependencyStatus
	InstallDependency(ctx context.Context, id string) ([]engine.DependencyStatus, error)
	Connect(ctx context.Context, provider, customClientID, customClientSecret string) (engine.Account, error)
	AddLocalAccount(ctx context.Context, label, localPath string) (engine.Account, error)
	DetectLocalDrives() []engine.DetectedDrive
	ImportGoogleCredentials(rawJSON string) (string, error)
	ImportGoogleCredentialsFromFile(filePath string) (string, error)
	HasSavedGoogleCredentials() bool
	GoogleClientIDPreview() string
	ListAccounts(ctx context.Context) ([]engine.Account, error)
	RefreshQuota(ctx context.Context, remoteID string) (engine.Account, error)
	RemoveAccount(ctx context.Context, remoteID string) error
	ListFolders(ctx context.Context, remoteID, relPath string) ([]engine.Folder, error)
	Preview(ctx context.Context, req engine.MigrateRequest) (engine.PreviewResult, error)
	PreviewWithProgress(ctx context.Context, req engine.MigrateRequest, onProgress func(engine.PreviewProgress)) (engine.PreviewResult, error)
	Migrate(ctx context.Context, req engine.MigrateRequest, onProgress func(engine.JobProgress)) (engine.JobProgress, error)
	PauseActive() error
	ResumeActive() error
	GetPreferences() engine.Preferences
	SavePreferences(p engine.Preferences) (engine.Preferences, error)
	History() []engine.HistoryRecord
	ClearHistory() error
}

// Server exposes a loopback-only HTTP API consumed exclusively by the native Gio window.
type Server struct {
	mu            sync.Mutex
	engine        Backend
	token         string
	expectedHost  string
	job           engine.JobProgress
	jobCancel     context.CancelFunc
	preview       engine.PreviewProgress
	previewCancel context.CancelFunc
	connecting    bool
	connectCancel context.CancelFunc
	workers       sync.WaitGroup
	serveDone     chan struct{}
	serveError    error
}

// DefaultDataDir returns the per-user configuration directory for One2Drive.
func DefaultDataDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "One2Drive"), nil
}

// New constructs a Server backed by the rclone streaming engine inside dataDir.
func New(dataDir string) *Server {
	return NewWithBackend(engine.New(dataDir))
}

// NewWithBackend constructs a Server using a custom Backend (for tests).
func NewWithBackend(backend Backend) *Server {
	return &Server{
		engine: backend,
		job:    engine.JobProgress{State: "idle"},
	}
}

// StartLocal binds the API on a random loopback port and returns its base URL and session token.
func (s *Server) StartLocal(ctx context.Context) (address, token string, err error) {
	tok, err := randomToken()
	if err != nil {
		return "", "", fmt.Errorf("gerar token local: %w", err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", "", fmt.Errorf("iniciar API local: %w", err)
	}
	s.mu.Lock()
	if s.serveDone != nil {
		s.mu.Unlock()
		_ = listener.Close()
		return "", "", errors.New("API local ja esta em execucao")
	}
	s.token = tok
	s.expectedHost = listener.Addr().String()
	done := make(chan struct{})
	s.serveDone = done
	s.mu.Unlock()

	address = "http://" + s.expectedHost
	// WriteTimeout must remain 0 so browser OAuth and large folder previews never abort prematurely.
	httpServer := &http.Server{
		Handler:           s.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      0,
		MaxHeaderBytes:    1 << 20,
	}

	go func() {
		serveErr := httpServer.Serve(listener)
		if !errors.Is(serveErr, http.ErrServerClosed) {
			s.mu.Lock()
			s.serveError = serveErr
			s.mu.Unlock()
		}
		s.cancelAll()
		s.workers.Wait()
		close(done)
	}()
	go func() {
		select {
		case <-ctx.Done():
			_ = httpServer.Close()
		case <-done:
		}
	}()
	return address, tok, nil
}

// WaitLocal blocks until the loopback server has fully stopped.
func (s *Server) WaitLocal() error {
	s.mu.Lock()
	done := s.serveDone
	s.mu.Unlock()
	if done == nil {
		return nil
	}
	<-done
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.serveError
}

func (s *Server) cancelAll() {
	s.mu.Lock()
	jobCancel := s.jobCancel
	previewCancel := s.previewCancel
	connCancel := s.connectCancel
	s.mu.Unlock()
	_ = s.engine.ResumeActive()
	if jobCancel != nil {
		jobCancel()
	}
	if previewCancel != nil {
		previewCancel()
	}
	if connCancel != nil {
		connCancel()
	}
}

// Handler returns the HTTP handler for routing and tests.
func (s *Server) Handler() http.Handler {
	return http.HandlerFunc(s.serveHTTP)
}

func (s *Server) serveHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Frame-Options", "DENY")

	remote, _, err := net.SplitHostPort(r.RemoteAddr)
	ip := net.ParseIP(remote)
	s.mu.Lock()
	expectedHost := s.expectedHost
	expectedToken := s.token
	s.mu.Unlock()

	if err != nil || ip == nil || !ip.IsLoopback() || (expectedHost != "" && r.Host != expectedHost) {
		http.Error(w, "Local access only.", http.StatusForbidden)
		return
	}
	if origin := r.Header.Get("Origin"); origin != "" {
		parsed, parseErr := url.Parse(origin)
		if parseErr != nil || parsed.Scheme != "http" || parsed.Host != r.Host {
			http.Error(w, "Cross-origin request denied.", http.StatusForbidden)
			return
		}
	}
	if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		http.Error(w, "Cross-site request denied.", http.StatusForbidden)
		return
	}
	if expectedToken != "" {
		provided := r.Header.Get(tokenHeader)
		if subtle.ConstantTimeCompare([]byte(provided), []byte(expectedToken)) != 1 {
			writeError(w, http.StatusUnauthorized, "Token local invalido.")
			return
		}
	}

	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/api/status":
		s.handleStatus(w, r)
	case r.Method == http.MethodPost && r.URL.Path == "/api/engine/install":
		s.handleEngineInstall(w, r)
	case r.Method == http.MethodPost && r.URL.Path == "/api/deps/install":
		s.handleInstallDependency(w, r)
	case r.Method == http.MethodPost && r.URL.Path == "/api/accounts/connect":
		s.handleConnect(w, r)
	case r.Method == http.MethodPost && r.URL.Path == "/api/accounts/add-local":
		s.handleAddLocal(w, r)
	case r.Method == http.MethodPost && r.URL.Path == "/api/accounts/google-creds":
		s.handleImportGoogleCreds(w, r)
	case r.Method == http.MethodPost && r.URL.Path == "/api/accounts/google-creds-pick":
		s.handlePickGoogleCreds(w, r)
	case r.Method == http.MethodPost && r.URL.Path == "/api/accounts/pick-folder":
		s.handlePickFolder(w, r)
	case r.Method == http.MethodPost && r.URL.Path == "/api/accounts/cancel-connect":
		s.handleCancelConnect(w)
	case r.Method == http.MethodPost && r.URL.Path == "/api/accounts/remove":
		s.handleRemoveAccount(w, r)
	case r.Method == http.MethodPost && r.URL.Path == "/api/accounts/quota":
		s.handleRefreshQuota(w, r)
	case r.Method == http.MethodPost && r.URL.Path == "/api/folders":
		s.handleListFolders(w, r)
	case r.Method == http.MethodPost && r.URL.Path == "/api/preview":
		s.handlePreview(w, r)
	case r.Method == http.MethodPost && r.URL.Path == "/api/preview/cancel":
		s.handlePreviewCancel(w)
	case r.Method == http.MethodPost && r.URL.Path == "/api/migrate/start":
		s.handleMigrateStart(w, r)
	case r.Method == http.MethodPost && r.URL.Path == "/api/migrate/pause":
		s.handleMigratePause(w)
	case r.Method == http.MethodPost && r.URL.Path == "/api/migrate/resume":
		s.handleMigrateResume(w)
	case r.Method == http.MethodPost && r.URL.Path == "/api/migrate/stop":
		s.handleMigrateStop(w)
	case r.Method == http.MethodGet && r.URL.Path == "/api/migrate/status":
		s.handleMigrateStatus(w)
	case r.Method == http.MethodPost && r.URL.Path == "/api/settings":
		s.handleSaveSettings(w, r)
	case r.Method == http.MethodPost && r.URL.Path == "/api/history/clear":
		s.handleClearHistory(w)
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	status := s.engine.Status(r.Context())
	deps := s.engine.CheckDependencies(r.Context())
	if deps == nil {
		deps = []engine.DependencyStatus{}
	}
	accounts := []engine.Account{}
	if list, err := s.engine.ListAccounts(r.Context()); err == nil && list != nil {
		accounts = list
	}
	detected := s.engine.DetectLocalDrives()
	if detected == nil {
		detected = []engine.DetectedDrive{}
	}
	history := s.engine.History()
	if history == nil {
		history = []engine.HistoryRecord{}
	}
	s.mu.Lock()
	job := s.job
	preview := s.preview
	connecting := s.connecting
	s.mu.Unlock()

	writeJSON(w, http.StatusOK, map[string]any{
		"engine":              status,
		"dependencies":        deps,
		"accounts":            accounts,
		"detectedDrives":      detected,
		"hasGoogleCreds":      s.engine.HasSavedGoogleCredentials(),
		"googleClientPreview": s.engine.GoogleClientIDPreview(),
		"preferences":         s.engine.GetPreferences(),
		"job":                 job,
		"previewProgress":     preview,
		"connecting":          connecting,
		"history":             history,
	})
}

func (s *Server) handleEngineInstall(w http.ResponseWriter, r *http.Request) {
	status, err := s.engine.Install(r.Context())
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, status)
}

func (s *Server) handleInstallDependency(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ID string `json:"id"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if body.ID == "" {
		body.ID = "rclone"
	}
	deps, err := s.engine.InstallDependency(r.Context(), body.ID)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"dependencies": deps,
		"engine":       s.engine.Status(r.Context()),
	})
}

func (s *Server) handleConnect(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Provider     string `json:"provider"`
		ClientID     string `json:"clientId"`
		ClientSecret string `json:"clientSecret"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	connCtx, cancel := context.WithCancel(r.Context())
	s.mu.Lock()
	if s.connecting {
		s.mu.Unlock()
		cancel()
		writeError(w, http.StatusConflict, "Ja existe um login em andamento. Cancele antes de iniciar outro.")
		return
	}
	s.connecting = true
	s.connectCancel = cancel
	s.mu.Unlock()

	defer func() {
		cancel()
		s.mu.Lock()
		s.connecting = false
		s.connectCancel = nil
		s.mu.Unlock()
	}()

	account, err := s.engine.Connect(connCtx, body.Provider, body.ClientID, body.ClientSecret)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, account)
}

func (s *Server) handleAddLocal(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Label string `json:"label"`
		Path  string `json:"path"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	acc, err := s.engine.AddLocalAccount(r.Context(), body.Label, body.Path)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, acc)
}

func (s *Server) handleImportGoogleCreds(w http.ResponseWriter, r *http.Request) {
	var body struct {
		JSON string `json:"json"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	clientID, err := s.engine.ImportGoogleCredentials(body.JSON)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"saved":           clientID != "",
		"clientId":        clientID,
		"clientIdPreview": s.engine.GoogleClientIDPreview(),
	})
}

func (s *Server) handlePickGoogleCreds(w http.ResponseWriter, r *http.Request) {
	filePath, err := pickJSONFile(r.Context())
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	if filePath == "" {
		writeJSON(w, http.StatusOK, map[string]any{"cancelled": true, "saved": s.engine.HasSavedGoogleCredentials(), "clientIdPreview": s.engine.GoogleClientIDPreview()})
		return
	}
	preview, err := s.engine.ImportGoogleCredentialsFromFile(filePath)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"cancelled": false, "saved": true, "clientIdPreview": preview})
}

func (s *Server) handlePickFolder(w http.ResponseWriter, r *http.Request) {
	folderPath, err := pickFolder(r.Context())
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	if folderPath == "" {
		writeJSON(w, http.StatusOK, map[string]any{"cancelled": true, "path": ""})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"cancelled": false, "path": folderPath})
}

func (s *Server) handleCancelConnect(w http.ResponseWriter) {
	s.mu.Lock()
	cancel := s.connectCancel
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	writeJSON(w, http.StatusOK, map[string]string{"state": "cancelled"})
}

func (s *Server) handleRemoveAccount(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ID string `json:"id"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	s.mu.Lock()
	if s.job.State == "running" && (s.job.SourceAccount == body.ID || s.job.DestinationAccount == body.ID) {
		s.mu.Unlock()
		writeError(w, http.StatusConflict, "Pause a migracao antes de remover esta conta.")
		return
	}
	s.mu.Unlock()

	if err := s.engine.RemoveAccount(r.Context(), body.ID); err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"removed": body.ID})
}

func (s *Server) handleRefreshQuota(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ID string `json:"id"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	acc, err := s.engine.RefreshQuota(r.Context(), body.ID)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, acc)
}

func (s *Server) handleListFolders(w http.ResponseWriter, r *http.Request) {
	var body struct {
		AccountID string `json:"accountId"`
		Path      string `json:"path"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	folders, err := s.engine.ListFolders(r.Context(), body.AccountID, body.Path)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"folders": folders})
}

func (s *Server) handlePreview(w http.ResponseWriter, r *http.Request) {
	var body engine.MigrateRequest
	if !decodeJSON(w, r, &body) {
		return
	}
	prevCtx, cancel := context.WithCancel(r.Context())
	s.mu.Lock()
	if s.preview.Active {
		s.mu.Unlock()
		cancel()
		writeError(w, http.StatusConflict, "Ja existe uma analise em andamento.")
		return
	}
	s.preview = engine.PreviewProgress{
		Active:    true,
		StartedAt: time.Now().UTC(),
	}
	s.previewCancel = cancel
	s.mu.Unlock()

	defer func() {
		cancel()
		s.mu.Lock()
		s.preview = engine.PreviewProgress{}
		s.previewCancel = nil
		s.mu.Unlock()
	}()

	preview, err := s.engine.PreviewWithProgress(prevCtx, body, func(p engine.PreviewProgress) {
		s.mu.Lock()
		p.Active = true
		s.preview = p
		s.mu.Unlock()
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, preview)
}

func (s *Server) handlePreviewCancel(w http.ResponseWriter) {
	s.mu.Lock()
	cancel := s.previewCancel
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	writeJSON(w, http.StatusOK, map[string]string{"state": "cancelled"})
}

func (s *Server) handleMigrateStart(w http.ResponseWriter, r *http.Request) {
	var body engine.MigrateRequest
	if !decodeJSON(w, r, &body) {
		return
	}
	if body.SourceAccount == "" || body.DestinationAccount == "" {
		writeError(w, http.StatusBadRequest, "Selecione origem e destino antes de iniciar.")
		return
	}

	s.mu.Lock()
	if s.job.State == "running" || (s.job.State == "paused" && s.job.CanResume) {
		msg := "Outra migracao ja esta em execucao."
		if s.job.State == "paused" {
			msg = "Existe uma migracao pausada. Clique em Retomar ou Parar antes de iniciar outra."
		}
		s.mu.Unlock()
		writeError(w, http.StatusConflict, msg)
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.job = engine.JobProgress{
		State:              "running",
		SourceAccount:      body.SourceAccount,
		DestinationAccount: body.DestinationAccount,
		SourcePath:         body.SourcePath,
		DestinationPath:    body.DestinationPath,
		Mode:               body.Mode,
		StartedAt:          time.Now().UTC(),
	}
	s.jobCancel = cancel
	s.workers.Add(1)
	s.mu.Unlock()

	go func() {
		defer s.workers.Done()
		final, err := s.engine.Migrate(ctx, body, func(p engine.JobProgress) {
			s.mu.Lock()
			if s.job.State == "paused" && s.job.CanResume {
				p.State = "paused"
				p.CanResume = true
				p.Speed = 0
			}
			s.job = p
			s.mu.Unlock()
		})
		s.mu.Lock()
		if final.State != "" {
			final.CanResume = false
			s.job = final
		} else if err != nil {
			s.job.State = "failed"
			s.job.CanResume = false
			s.job.LastError = err.Error()
		}
		s.jobCancel = nil
		s.mu.Unlock()
	}()

	writeJSON(w, http.StatusAccepted, map[string]string{"state": "running"})
}

func (s *Server) handleMigratePause(w http.ResponseWriter) {
	if err := s.engine.PauseActive(); err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	s.mu.Lock()
	if s.job.State == "running" {
		s.job.State = "paused"
		s.job.CanResume = true
		s.job.Speed = 0
	}
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"state": "paused", "canResume": true})
}

func (s *Server) handleMigrateResume(w http.ResponseWriter) {
	if err := s.engine.ResumeActive(); err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	s.mu.Lock()
	if s.job.State == "paused" && s.job.CanResume {
		s.job.State = "running"
		s.job.CanResume = false
	}
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"state": "running", "canResume": false})
}

func (s *Server) handleMigrateStop(w http.ResponseWriter) {
	_ = s.engine.ResumeActive()
	s.mu.Lock()
	cancel := s.jobCancel
	s.job.CanResume = false
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	writeJSON(w, http.StatusOK, map[string]string{"state": "stopping"})
}

func (s *Server) handleMigrateStatus(w http.ResponseWriter) {
	s.mu.Lock()
	job := s.job
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, job)
}

func (s *Server) handleSaveSettings(w http.ResponseWriter, r *http.Request) {
	var body engine.Preferences
	if !decodeJSON(w, r, &body) {
		return
	}
	saved, err := s.engine.SavePreferences(body)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleClearHistory(w http.ResponseWriter) {
	if err := s.engine.ClearHistory(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"cleared": true})
}

func randomToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "Pedido JSON invalido.")
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
