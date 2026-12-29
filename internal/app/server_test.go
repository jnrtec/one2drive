package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"one2drive/internal/engine"
)

type fakeBackend struct {
	accounts         []engine.Account
	history          []engine.HistoryRecord
	startedCh        chan struct{}
	previewStartedCh chan struct{}
	hasGoogleCreds   bool
	rcloneInstalled  bool
	detected       []engine.DetectedDrive
	paused         bool
	prefs          engine.Preferences
}

func (f *fakeBackend) Status(context.Context) engine.EngineStatus {
	return engine.EngineStatus{Available: true, Version: "rclone v1.76.1"}
}

func (f *fakeBackend) Install(context.Context) (engine.EngineStatus, error) {
	f.rcloneInstalled = true
	return engine.EngineStatus{Available: true, Version: "rclone v1.76.1"}, nil
}

func (f *fakeBackend) CheckDependencies(context.Context) []engine.DependencyStatus {
	return []engine.DependencyStatus{
		{ID: "rclone", Name: "Motor de streaming (rclone)", Required: true, Installed: f.rcloneInstalled, CanInstall: true, Version: "rclone v1.76.1"},
	}
}

func (f *fakeBackend) InstallDependency(_ context.Context, id string) ([]engine.DependencyStatus, error) {
	if id == "" || id == "rclone" || id == "all" {
		f.rcloneInstalled = true
	}
	return f.CheckDependencies(context.Background()), nil
}

func (f *fakeBackend) Connect(_ context.Context, provider, _, _ string) (engine.Account, error) {
	acc := engine.Account{ID: provider + "_1", Provider: provider, Email: "user@example.com", AddedAt: time.Now()}
	f.accounts = append(f.accounts, acc)
	return acc, nil
}

func (f *fakeBackend) AddLocalAccount(_ context.Context, label, localPath string) (engine.Account, error) {
	acc := engine.Account{ID: "local_1", Provider: engine.ProviderLocal, Email: label, LocalPath: localPath, AddedAt: time.Now()}
	f.accounts = append(f.accounts, acc)
	return acc, nil
}

func (f *fakeBackend) DetectLocalDrives() []engine.DetectedDrive {
	return f.detected
}

func (f *fakeBackend) ImportGoogleCredentials(rawJSON string) (string, error) {
	if rawJSON == "" {
		f.hasGoogleCreds = false
		return "", nil
	}
	id, _, err := engine.ParseGoogleCredentialsJSON(rawJSON)
	if err != nil {
		return "", err
	}
	f.hasGoogleCreds = true
	return id, nil
}

func (f *fakeBackend) HasSavedGoogleCredentials() bool {
	return f.hasGoogleCreds
}

func (f *fakeBackend) ImportGoogleCredentialsFromFile(_ string) (string, error) {
	f.hasGoogleCreds = true
	return "cid...test", nil
}

func (f *fakeBackend) GoogleClientIDPreview() string {
	if !f.hasGoogleCreds {
		return ""
	}
	return "cid...test"
}

func (f *fakeBackend) ListAccounts(context.Context) ([]engine.Account, error) {
	return f.accounts, nil
}

func (f *fakeBackend) RefreshQuota(_ context.Context, id string) (engine.Account, error) {
	return engine.Account{ID: id, Quota: engine.Quota{Known: true, Total: 1000, Free: 500}}, nil
}

func (f *fakeBackend) RemoveAccount(_ context.Context, id string) error {
	next := make([]engine.Account, 0, len(f.accounts))
	for _, a := range f.accounts {
		if a.ID != id {
			next = append(next, a)
		}
	}
	f.accounts = next
	return nil
}

func (f *fakeBackend) ListFolders(_ context.Context, _, rel string) ([]engine.Folder, error) {
	return []engine.Folder{{Name: "Fotos", Path: "Fotos"}}, nil
}

func (f *fakeBackend) Preview(_ context.Context, req engine.MigrateRequest) (engine.PreviewResult, error) {
	return engine.PreviewResult{
		ID:                 "prev_1",
		SourceAccount:      req.SourceAccount,
		DestinationAccount: req.DestinationAccount,
		Transfers:          3,
		TotalBytes:         4096,
		Checked:            10,
	}, nil
}

func (f *fakeBackend) PreviewWithProgress(ctx context.Context, req engine.MigrateRequest, onProgress func(engine.PreviewProgress)) (engine.PreviewResult, error) {
	if onProgress != nil {
		onProgress(engine.PreviewProgress{
			Active:     true,
			Checked:    42,
			Transfers:  3,
			TotalBytes: 4096,
			Current:    "docs/report.pdf",
			StartedAt:  time.Now().UTC(),
		})
	}
	if f.previewStartedCh != nil {
		close(f.previewStartedCh)
		<-ctx.Done()
		return engine.PreviewResult{}, errors.New("analise cancelada")
	}
	return f.Preview(ctx, req)
}

func (f *fakeBackend) Migrate(ctx context.Context, req engine.MigrateRequest, onProgress func(engine.JobProgress)) (engine.JobProgress, error) {
	if f.startedCh != nil {
		close(f.startedCh)
	}
	<-ctx.Done()
	p := engine.JobProgress{
		ID:                 "job_1",
		State:              "paused",
		SourceAccount:      req.SourceAccount,
		DestinationAccount: req.DestinationAccount,
		Bytes:              1024,
		TotalBytes:         4096,
	}
	if onProgress != nil {
		onProgress(p)
	}
	f.history = append(f.history, engine.HistoryRecord{ID: "job_1", State: "paused"})
	return p, ctx.Err()
}

func (f *fakeBackend) PauseActive() error {
	f.paused = true
	return nil
}

func (f *fakeBackend) ResumeActive() error {
	f.paused = false
	return nil
}

func (f *fakeBackend) GetPreferences() engine.Preferences {
	if f.prefs.Theme == "" {
		t := true
		return engine.Preferences{Theme: "dark", DefaultMode: "smart", DefaultTransfers: 4, AutoSubfolder: &t}
	}
	return f.prefs
}

func (f *fakeBackend) SavePreferences(p engine.Preferences) (engine.Preferences, error) {
	f.prefs = p
	return p, nil
}

func (f *fakeBackend) History() []engine.HistoryRecord { return f.history }

func (f *fakeBackend) ClearHistory() error {
	f.history = nil
	return nil
}

func makeReq(method, target string, body string, token string) *http.Request {
	var r io.Reader
	if body != "" {
		r = bytes.NewReader([]byte(body))
	}
	req := httptest.NewRequest(method, target, r)
	req.RemoteAddr = "127.0.0.1:44444"
	if token != "" {
		req.Header.Set(tokenHeader, token)
	}
	return req
}

func TestSecurityRejectsMissingTokenRemoteAndCrossOrigin(t *testing.T) {
	srv := NewWithBackend(&fakeBackend{})
	srv.token = "secret-token"
	h := srv.Handler()

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, makeReq(http.MethodGet, "http://local.test/api/status", "", ""))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("missing token status=%d", rec.Code)
	}

	remote := makeReq(http.MethodGet, "http://local.test/api/status", "", "secret-token")
	remote.RemoteAddr = "192.0.2.9:1234"
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, remote)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("remote status=%d", rec.Code)
	}

	cross := makeReq(http.MethodPost, "http://local.test/api/preview", `{}`, "secret-token")
	cross.Header.Set("Origin", "http://evil.example")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, cross)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross-origin status=%d", rec.Code)
	}
}

func TestConnectPreviewMigratePauseAndHistoryFlow(t *testing.T) {
	fb := &fakeBackend{startedCh: make(chan struct{})}
	srv := NewWithBackend(fb)
	srv.token = "tok"
	h := srv.Handler()

	// Connect Google & Microsoft
	for _, provider := range []string{"google", "microsoft"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, makeReq(http.MethodPost, "http://local.test/api/accounts/connect", `{"provider":"`+provider+`"}`, "tok"))
		if rec.Code != http.StatusOK {
			t.Fatalf("connect %s status=%d body=%s", provider, rec.Code, rec.Body.String())
		}
	}

	// Folders
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, makeReq(http.MethodPost, "http://local.test/api/folders", `{"accountId":"google_1","path":""}`, "tok"))
	if rec.Code != http.StatusOK {
		t.Fatalf("folders status=%d body=%s", rec.Code, rec.Body.String())
	}

	// Preview
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, makeReq(http.MethodPost, "http://local.test/api/preview", `{"sourceAccount":"google_1","destinationAccount":"microsoft_1","mode":"smart"}`, "tok"))
	if rec.Code != http.StatusOK {
		t.Fatalf("preview status=%d body=%s", rec.Code, rec.Body.String())
	}
	var prev engine.PreviewResult
	if err := json.Unmarshal(rec.Body.Bytes(), &prev); err != nil || prev.Transfers != 3 {
		t.Fatalf("unexpected preview: %s err=%v", rec.Body.String(), err)
	}

	// Start migrate
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, makeReq(http.MethodPost, "http://local.test/api/migrate/start", `{"sourceAccount":"google_1","destinationAccount":"microsoft_1","mode":"smart"}`, "tok"))
	if rec.Code != http.StatusAccepted {
		t.Fatalf("start status=%d body=%s", rec.Code, rec.Body.String())
	}
	<-fb.startedCh

	// Pause migrate (keeps process alive in memory, canResume=true)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, makeReq(http.MethodPost, "http://local.test/api/migrate/pause", `{}`, "tok"))
	if rec.Code != http.StatusOK {
		t.Fatalf("pause status=%d", rec.Code)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, makeReq(http.MethodGet, "http://local.test/api/migrate/status", "", "tok"))
	var mid engine.JobProgress
	if err := json.Unmarshal(rec.Body.Bytes(), &mid); err != nil {
		t.Fatal(err)
	}
	if mid.State != "paused" || !mid.CanResume || !fb.paused {
		t.Fatalf("expected live paused state, got %#v (fb.paused=%v)", mid, fb.paused)
	}

	// Resume migrate
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, makeReq(http.MethodPost, "http://local.test/api/migrate/resume", `{}`, "tok"))
	if rec.Code != http.StatusOK || fb.paused {
		t.Fatalf("resume status=%d fb.paused=%v", rec.Code, fb.paused)
	}

	// Stop migrate (terminates cleanly and saves history)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, makeReq(http.MethodPost, "http://local.test/api/migrate/stop", `{}`, "tok"))
	if rec.Code != http.StatusOK {
		t.Fatalf("stop status=%d", rec.Code)
	}
	srv.workers.Wait()

	// Check status contains history and stopped/paused job with canResume=false
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, makeReq(http.MethodGet, "http://local.test/api/status", "", "tok"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d", rec.Code)
	}
	var payload struct {
		Job     engine.JobProgress     `json:"job"`
		History []engine.HistoryRecord `json:"history"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Job.State != "paused" || payload.Job.CanResume || len(payload.History) != 1 {
		t.Fatalf("unexpected status payload: %#v", payload)
	}
}

func TestAddLocalAndImportGoogleCredsEndpoints(t *testing.T) {
	fb := &fakeBackend{
		detected: []engine.DetectedDrive{{Label: "Google Drive Virtual (G:)", Path: `G:\Meu Drive`, Kind: "google-virtual"}},
	}
	srv := NewWithBackend(fb)
	srv.token = "tok"
	h := srv.Handler()

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, makeReq(http.MethodPost, "http://local.test/api/accounts/add-local", `{"label":"GDrive","path":"G:\\Meu Drive"}`, "tok"))
	if rec.Code != http.StatusOK {
		t.Fatalf("add-local status=%d body=%s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, makeReq(http.MethodPost, "http://local.test/api/accounts/google-creds", `{"json":"{\"installed\":{\"client_id\":\"cid\",\"client_secret\":\"csec\"}}"}`, "tok"))
	if rec.Code != http.StatusOK {
		t.Fatalf("google-creds status=%d body=%s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, makeReq(http.MethodGet, "http://local.test/api/status", "", "tok"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d", rec.Code)
	}
	var payload struct {
		HasGoogleCreds      bool                   `json:"hasGoogleCreds"`
		GoogleClientPreview string                 `json:"googleClientPreview"`
		DetectedDrives      []engine.DetectedDrive `json:"detectedDrives"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if !payload.HasGoogleCreds || payload.GoogleClientPreview == "" || len(payload.DetectedDrives) != 1 {
		t.Fatalf("unexpected status payload: %#v", payload)
	}
}

func TestSettingsEndpointPersistsPreferences(t *testing.T) {
	fb := &fakeBackend{}
	srv := NewWithBackend(fb)
	srv.token = "tok"
	h := srv.Handler()

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, makeReq(http.MethodPost, "http://local.test/api/settings", `{"theme":"light","defaultMode":"new-only","defaultTransfers":6,"autoSubfolder":false}`, "tok"))
	if rec.Code != http.StatusOK {
		t.Fatalf("settings status=%d body=%s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, makeReq(http.MethodGet, "http://local.test/api/status", "", "tok"))
	var payload struct {
		Preferences engine.Preferences `json:"preferences"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Preferences.Theme != "light" || payload.Preferences.DefaultTransfers != 6 {
		t.Fatalf("unexpected persisted preferences: %#v", payload.Preferences)
	}
}

func TestClearHistoryEndpoint(t *testing.T) {
	fb := &fakeBackend{
		history: []engine.HistoryRecord{{ID: "job_1", State: "completed"}},
	}
	srv := NewWithBackend(fb)
	srv.token = "tok"
	h := srv.Handler()

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, makeReq(http.MethodPost, "http://local.test/api/history/clear", `{}`, "tok"))
	if rec.Code != http.StatusOK {
		t.Fatalf("clear history status=%d body=%s", rec.Code, rec.Body.String())
	}
	if len(fb.history) != 0 {
		t.Fatalf("expected empty history, got %#v", fb.history)
	}
}

func TestPreviewProgressAndCancelEndpoint(t *testing.T) {
	fb := &fakeBackend{previewStartedCh: make(chan struct{})}
	srv := NewWithBackend(fb)
	srv.token = "tok"
	h := srv.Handler()

	done := make(chan int, 1)
	go func() {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, makeReq(http.MethodPost, "http://local.test/api/preview", `{"sourceAccount":"google_1","destinationAccount":"microsoft_1","mode":"smart"}`, "tok"))
		done <- rec.Code
	}()

	<-fb.previewStartedCh

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, makeReq(http.MethodGet, "http://local.test/api/status", "", "tok"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d", rec.Code)
	}
	var payload struct {
		PreviewProgress engine.PreviewProgress `json:"previewProgress"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if !payload.PreviewProgress.Active || payload.PreviewProgress.Checked != 42 || payload.PreviewProgress.Current != "docs/report.pdf" {
		t.Fatalf("unexpected previewProgress: %#v", payload.PreviewProgress)
	}

	cancelRec := httptest.NewRecorder()
	h.ServeHTTP(cancelRec, makeReq(http.MethodPost, "http://local.test/api/preview/cancel", `{}`, "tok"))
	if cancelRec.Code != http.StatusOK {
		t.Fatalf("cancel status=%d", cancelRec.Code)
	}

	if code := <-done; code != http.StatusBadRequest {
		t.Fatalf("expected cancelled preview status 400, got %d", code)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, makeReq(http.MethodGet, "http://local.test/api/status", "", "tok"))
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.PreviewProgress.Active {
		t.Fatalf("expected previewProgress cleared after cancel, got %#v", payload.PreviewProgress)
	}
}

func TestDependenciesStatusAndInstallEndpoint(t *testing.T) {
	fb := &fakeBackend{}
	srv := NewWithBackend(fb)
	srv.token = "tok"
	h := srv.Handler()

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, makeReq(http.MethodGet, "http://local.test/api/status", "", "tok"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d", rec.Code)
	}
	var payload struct {
		Dependencies []engine.DependencyStatus `json:"dependencies"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Dependencies) != 1 || payload.Dependencies[0].Installed {
		t.Fatalf("expected missing rclone dep initially, got %#v", payload.Dependencies)
	}

	inst := httptest.NewRecorder()
	h.ServeHTTP(inst, makeReq(http.MethodPost, "http://local.test/api/deps/install", `{"id":"rclone"}`, "tok"))
	if inst.Code != http.StatusOK {
		t.Fatalf("install dep status=%d body=%s", inst.Code, inst.Body.String())
	}
	if !fb.rcloneInstalled {
		t.Fatal("expected rcloneInstalled=true after /api/deps/install")
	}
}
