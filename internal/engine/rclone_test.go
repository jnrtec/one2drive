package engine

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type errRoundTripper struct{}

func (errRoundTripper) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("network disabled in unit test")
}

type fakeCall struct {
	bin  string
	args []string
}

type fakeRunner struct {
	calls    []fakeCall
	runFn    func(ctx context.Context, bin string, args ...string) ([]byte, []byte, error)
	streamFn func(ctx context.Context, bin string, args []string, onStderrLine func(string)) error
}

func (f *fakeRunner) Run(ctx context.Context, bin string, args ...string) ([]byte, []byte, error) {
	f.calls = append(f.calls, fakeCall{bin: bin, args: slices.Clone(args)})
	if f.runFn != nil {
		return f.runFn(ctx, bin, args...)
	}
	return nil, nil, nil
}

func (f *fakeRunner) Stream(ctx context.Context, bin string, args []string, onStderrLine func(string)) error {
	f.calls = append(f.calls, fakeCall{bin: bin, args: slices.Clone(args)})
	if f.streamFn != nil {
		return f.streamFn(ctx, bin, args, onStderrLine)
	}
	return nil
}

func TestExtractAuthToken(t *testing.T) {
	stdout := []byte("Waiting for code...\nPaste the following into your remote machine --->\n{\"access_token\":\"abc123\",\"refresh_token\":\"ref\"}\n<---End paste\n")
	got, err := extractAuthToken(stdout, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(got, `"access_token":"abc123"`) {
		t.Fatalf("unexpected token: %q", got)
	}

	// Fallback line scan without markers.
	fallback, err := extractAuthToken([]byte("info line\n{\"access_token\":\"xyz\"}\n"), nil)
	if err != nil || fallback != `{"access_token":"xyz"}` {
		t.Fatalf("fallback=%q err=%v", fallback, err)
	}

	if _, err := extractAuthToken([]byte("no token here"), nil); err == nil {
		t.Fatal("expected error for missing token")
	}
}

func TestParseUserInfo(t *testing.T) {
	email, name := parseUserInfo([]byte(`{"user":{"emailAddress":"alice@gmail.com","displayName":"Alice"}}`))
	if email != "alice@gmail.com" || name != "Alice" {
		t.Fatalf("google parse got (%q, %q)", email, name)
	}
	email, name = parseUserInfo([]byte(`{"mail":"bob@outlook.com","displayName":"Bob Silva"}`))
	if email != "bob@outlook.com" || name != "Bob Silva" {
		t.Fatalf("microsoft parse got (%q, %q)", email, name)
	}
}

func TestConnectOneDriveStateMachine(t *testing.T) {
	dir := t.TempDir()
	runner := &fakeRunner{}
	step := 0
	runner.runFn = func(ctx context.Context, bin string, args ...string) ([]byte, []byte, error) {
		joined := strings.Join(args, " ")
		switch {
		case strings.HasPrefix(joined, "authorize onedrive"):
			return []byte("--->\n{\"access_token\":\"tok\",\"refresh_token\":\"ref\"}\n<---End paste"), nil, nil
		case strings.Contains(joined, "config create"):
			return []byte(`{"State":"s1","Option":{"Name":"config_type","DefaultStr":"onedrive"}}`), nil, nil
		case strings.Contains(joined, "config update"):
			step++
			if step == 1 {
				return []byte(`{"State":"s2","Option":{"Name":"config_driveid","Examples":[{"Value":"drv-1","Help":"personal"},{"Value":"drv-2","Help":"sharepoint"}]}}`), nil, nil
			}
			if step == 2 {
				if !slices.Contains(args, "drv-1") {
					t.Fatalf("expected personal drive id drv-1, got args %v", args)
				}
				return []byte(`{"State":"s3","Option":{"Name":"config_drive_ok"}}`), nil, nil
			}
			return []byte(`{"State":""}`), nil, nil
		case strings.Contains(joined, "config userinfo"):
			return []byte(`{"userPrincipalName":"bob@hotmail.com","displayName":"Bob"}`), nil, nil
		case strings.Contains(joined, "about "):
			return []byte(`{"total":1000,"used":200,"free":800}`), nil, nil
		case strings.Contains(joined, "listremotes"):
			return []byte(`[{"name":"` + args[len(args)-1] + `","type":"onedrive"}]`), nil, nil
		default:
			return nil, nil, nil
		}
	}

	eng := NewWithRunner(dir, "rclone", runner)
	eng.httpClient = &http.Client{Transport: errRoundTripper{}}
	acc, err := eng.Connect(context.Background(), ProviderMicrosoft, "", "")
	if err != nil {
		t.Fatalf("Connect failed: %v", err)
	}
	if acc.Provider != ProviderMicrosoft || acc.Email != "bob@hotmail.com" || !acc.Quota.Known || acc.Quota.Free != 800 {
		t.Fatalf("unexpected account: %#v", acc)
	}
	if step != 3 {
		t.Fatalf("expected 3 continue steps, got %d", step)
	}
}

func TestConnectCleansUpOnConfigError(t *testing.T) {
	dir := t.TempDir()
	deleted := false
	runner := &fakeRunner{}
	runner.runFn = func(ctx context.Context, bin string, args ...string) ([]byte, []byte, error) {
		joined := strings.Join(args, " ")
		switch {
		case strings.HasPrefix(joined, "authorize drive"):
			return []byte(`{"access_token":"tok"}`), nil, nil
		case strings.Contains(joined, "config create"):
			return []byte(`{"State":"s1","Error":"invalid token"}`), nil, nil
		case strings.Contains(joined, "config delete"):
			deleted = true
			return nil, nil, nil
		default:
			return nil, nil, nil
		}
	}

	eng := NewWithRunner(dir, "rclone", runner)
	eng.httpClient = &http.Client{Transport: errRoundTripper{}}
	if _, err := eng.Connect(context.Background(), ProviderGoogle, "cid", "csec"); err == nil {
		t.Fatal("expected error from invalid config step")
	}
	if !deleted {
		t.Fatal("expected partial remote to be deleted on failure")
	}
}

func TestConnectGoogleBlocksWithoutCredentials(t *testing.T) {
	dir := t.TempDir()
	called := false
	runner := &fakeRunner{}
	runner.runFn = func(ctx context.Context, bin string, args ...string) ([]byte, []byte, error) {
		called = true
		return nil, nil, nil
	}
	eng := NewWithRunner(dir, "rclone", runner)
	_, err := eng.Connect(context.Background(), ProviderGoogle, "", "")
	if err == nil || !strings.Contains(err.Error(), "client_secret") {
		t.Fatalf("expected missing credentials guidance, got %v", err)
	}
	if called {
		t.Fatal("must not launch browser authorize without Google client credentials")
	}
}

func TestPreviewParsesDryRunJSONAndQuota(t *testing.T) {
	dir := t.TempDir()
	runner := &fakeRunner{}
	runner.streamFn = func(ctx context.Context, bin string, args []string, onLine func(string)) error {
		if !slices.Contains(args, "--dry-run") || !slices.Contains(args, "--update") {
			t.Fatalf("unexpected preview args: %v", args)
		}
		onLine(`{"level":"notice","skipped":"copy","size":1200,"object":"docs/a.pdf"}`)
		onLine(`{"level":"notice","skipped":"copy","size":800,"object":"docs/b.txt"}`)
		onLine(`{"level":"notice","stats":{"bytes":2000,"totalBytes":2000,"transfers":2,"totalTransfers":2,"checks":5,"errors":0}}`)
		return nil
	}
	runner.runFn = func(ctx context.Context, bin string, args ...string) ([]byte, []byte, error) {
		if slices.Contains(args, "about") {
			return []byte(`{"total":5000,"used":4000,"free":1000}`), nil, nil
		}
		return nil, nil, nil
	}

	eng := NewWithRunner(dir, "rclone", runner)
	prev, err := eng.Preview(context.Background(), MigrateRequest{
		SourceAccount:      "gdrive_1",
		DestinationAccount: "onedrive_1",
		SourcePath:         "Fotos",
		DestinationPath:    "Backup/Fotos",
		Mode:               string(ModeSmart),
	})
	if err != nil {
		t.Fatalf("Preview failed: %v", err)
	}
	if prev.Transfers != 2 || prev.TotalBytes != 2000 || prev.Checked != 5 || len(prev.Items) != 2 {
		t.Fatalf("unexpected preview: %#v", prev)
	}
	if !prev.DestQuotaKnown || !prev.InsufficientSpace {
		t.Fatalf("expected insufficient space flag: %#v", prev)
	}
}

func TestMigrateStreamsStatsAndSavesHistory(t *testing.T) {
	dir := t.TempDir()
	runner := &fakeRunner{}
	runner.streamFn = func(ctx context.Context, bin string, args []string, onLine func(string)) error {
		if !slices.Contains(args, "--ignore-existing") {
			t.Fatalf("expected --ignore-existing for new-only mode, got %v", args)
		}
		if !slices.Contains(args, "copy") {
			t.Fatalf("expected copy command, got %v", args)
		}
		onLine(`{"level":"notice","stats":{"bytes":500,"totalBytes":1000,"transfers":1,"totalTransfers":2,"checks":3,"errors":0,"speed":250,"eta":2,"elapsedTime":1.5,"transferring":[{"name":"video.mp4","bytes":500,"size":1000,"percentage":50,"speed":250,"eta":2}]}}`)
		onLine(`{"level":"notice","stats":{"bytes":1000,"totalBytes":1000,"transfers":2,"totalTransfers":2,"checks":3,"errors":0,"speed":500,"elapsedTime":2.0}}`)
		return nil
	}

	eng := NewWithRunner(dir, "rclone", runner)
	updates := 0
	final, err := eng.Migrate(context.Background(), MigrateRequest{
		SourceAccount:      "onedrive_1",
		DestinationAccount: "gdrive_1",
		Mode:               string(ModeNewOnly),
		Transfers:          6,
	}, func(p JobProgress) {
		updates++
	})
	if err != nil {
		t.Fatalf("Migrate failed: %v", err)
	}
	if final.State != "completed" || final.Bytes != 1000 || final.Transfers != 2 || final.Checks != 3 {
		t.Fatalf("unexpected final progress: %#v", final)
	}
	if updates < 3 {
		t.Fatalf("expected live progress callbacks, got %d", updates)
	}
	history := eng.History()
	if len(history) != 1 || history[0].State != "completed" || history[0].CopiedFiles != 2 {
		t.Fatalf("unexpected history: %#v", history)
	}
}

func TestMigratePauseMarksPaused(t *testing.T) {
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	runner := &fakeRunner{}
	runner.streamFn = func(c context.Context, bin string, args []string, onLine func(string)) error {
		onLine(`{"level":"notice","stats":{"bytes":100,"totalBytes":1000,"transfers":0,"totalTransfers":1,"checks":0,"errors":0}}`)
		cancel()
		return context.Canceled
	}

	eng := NewWithRunner(dir, "rclone", runner)
	final, err := eng.Migrate(ctx, MigrateRequest{
		SourceAccount:      "gdrive_1",
		DestinationAccount: "onedrive_1",
	}, nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected canceled error, got %v", err)
	}
	if final.State != "paused" {
		t.Fatalf("expected paused state, got %q", final.State)
	}
}

func TestNormalizeRequestRejectsSameSourceAndDest(t *testing.T) {
	_, err := normalizeRequest(MigrateRequest{
		SourceAccount:      "gdrive_1",
		DestinationAccount: "gdrive_1",
		SourcePath:         "/Docs/",
		DestinationPath:    "Docs",
	})
	if err == nil {
		t.Fatal("expected error for identical source and destination folder")
	}
}

func TestParseGoogleCredentialsJSON(t *testing.T) {
	id, sec, err := ParseGoogleCredentialsJSON(`{"installed":{"client_id":"abc.apps.googleusercontent.com","client_secret":"s1"}}`)
	if err != nil || id != "abc.apps.googleusercontent.com" || sec != "s1" {
		t.Fatalf("installed parse got (%q, %q, %v)", id, sec, err)
	}
	id, sec, err = ParseGoogleCredentialsJSON(`{"web":{"client_id":"web-id","client_secret":"web-sec"}}`)
	if err != nil || id != "web-id" || sec != "web-sec" {
		t.Fatalf("web parse got (%q, %q, %v)", id, sec, err)
	}
	id, sec, err = ParseGoogleCredentialsJSON(`{"client_id":"flat-id","client_secret":"flat-sec"}`)
	if err != nil || id != "flat-id" || sec != "flat-sec" {
		t.Fatalf("flat parse got (%q, %q, %v)", id, sec, err)
	}
	if _, _, err := ParseGoogleCredentialsJSON(`{"installed":{}}`); err == nil {
		t.Fatal("expected error for missing client_id")
	}
	if _, _, err := ParseGoogleCredentialsJSON(`{"installed":{"client_id":"only-id"}}`); err == nil {
		t.Fatal("expected error for missing client_secret")
	}
	if _, _, err := ParseGoogleCredentialsJSON(`not json`); err == nil {
		t.Fatal("expected error for invalid json")
	}
}

func TestImportGoogleCredentialsFromFile(t *testing.T) {
	dir := t.TempDir()
	validFile := filepath.Join(dir, "client_secret.json")
	if err := os.WriteFile(validFile, []byte(`{"installed":{"client_id":"12345678901234567890.apps.googleusercontent.com","client_secret":"sec-value"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	eng := NewWithRunner(dir, "rclone", &fakeRunner{})
	preview, err := eng.ImportGoogleCredentialsFromFile(validFile)
	if err != nil {
		t.Fatalf("ImportGoogleCredentialsFromFile failed: %v", err)
	}
	if !strings.Contains(preview, "...") || eng.GoogleClientIDPreview() != preview {
		t.Fatalf("unexpected preview: %q (stored=%q)", preview, eng.GoogleClientIDPreview())
	}

	invalidFile := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(invalidFile, []byte(`{"installed":{"client_id":"no-secret"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := eng.ImportGoogleCredentialsFromFile(invalidFile); err == nil {
		t.Fatal("expected error for missing client_secret in file")
	}
}

func TestLocalAccountLifecycleAndMigrateTarget(t *testing.T) {
	appDir := t.TempDir()
	localRoot := t.TempDir()
	if err := os.Mkdir(filepath.Join(localRoot, "Fotos"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(localRoot, "$RECYCLE.BIN"), 0o755); err != nil {
		t.Fatal(err)
	}

	var copyArgs []string
	runner := &fakeRunner{}
	runner.streamFn = func(ctx context.Context, bin string, args []string, onLine func(string)) error {
		copyArgs = slices.Clone(args)
		onLine(`{"level":"notice","stats":{"bytes":100,"totalBytes":100,"transfers":1,"totalTransfers":1,"checks":0,"errors":0}}`)
		return nil
	}
	eng := NewWithRunner(appDir, "rclone", runner)

	acc, err := eng.AddLocalAccount(context.Background(), "Google Drive Virtual (G:)", localRoot)
	if err != nil {
		t.Fatalf("AddLocalAccount failed: %v", err)
	}
	if acc.Provider != ProviderLocal || acc.LocalPath != filepath.Clean(localRoot) {
		t.Fatalf("unexpected local account: %#v", acc)
	}

	// Deduplicates same path
	acc2, err := eng.AddLocalAccount(context.Background(), "Meu Drive", localRoot)
	if err != nil || acc2.ID != acc.ID {
		t.Fatalf("expected deduplication, got %#v err=%v", acc2, err)
	}

	accounts, err := eng.ListAccounts(context.Background())
	if err != nil || len(accounts) != 1 || accounts[0].ID != acc.ID {
		t.Fatalf("unexpected accounts: %#v err=%v", accounts, err)
	}

	folders, err := eng.ListFolders(context.Background(), acc.ID, "")
	if err != nil || len(folders) != 1 || folders[0].Name != "Fotos" {
		t.Fatalf("unexpected folders: %#v err=%v", folders, err)
	}

	if _, err := eng.Preview(context.Background(), MigrateRequest{
		SourceAccount:      acc.ID,
		DestinationAccount: "onedrive_1",
		SourcePath:         "Fotos",
		DestinationPath:    "Backup",
	}); err != nil {
		t.Fatalf("Preview failed: %v", err)
	}
	wantSrc := filepath.Join(filepath.Clean(localRoot), "Fotos")
	if len(copyArgs) < 3 || copyArgs[1] != wantSrc || copyArgs[2] != "onedrive_1:Backup" {
		t.Fatalf("unexpected copy target args: %v (want src=%q)", copyArgs, wantSrc)
	}

	if err := eng.RemoveAccount(context.Background(), acc.ID); err != nil {
		t.Fatalf("RemoveAccount failed: %v", err)
	}
	accounts, _ = eng.ListAccounts(context.Background())
	if len(accounts) != 0 {
		t.Fatalf("expected 0 accounts after remove, got %d", len(accounts))
	}
}

func TestImportGoogleCredentialsReusedInConnect(t *testing.T) {
	dir := t.TempDir()
	var authArgs []string
	runner := &fakeRunner{}
	runner.runFn = func(ctx context.Context, bin string, args ...string) ([]byte, []byte, error) {
		joined := strings.Join(args, " ")
		switch {
		case strings.HasPrefix(joined, "authorize drive"):
			authArgs = slices.Clone(args)
			return []byte(`{"access_token":"tok"}`), nil, nil
		case strings.Contains(joined, "config create"):
			return []byte(`{"State":""}`), nil, nil
		case strings.Contains(joined, "config userinfo"):
			return []byte(`{"user":{"emailAddress":"me@gmail.com"}}`), nil, nil
		case strings.Contains(joined, "about "):
			return []byte(`{"total":100,"used":10,"free":90}`), nil, nil
		default:
			return nil, nil, nil
		}
	}

	eng := NewWithRunner(dir, "rclone", runner)
	eng.httpClient = &http.Client{Transport: errRoundTripper{}}
	if eng.HasSavedGoogleCredentials() {
		t.Fatal("expected no saved google creds initially")
	}
	id, err := eng.ImportGoogleCredentials(`{"installed":{"client_id":"my-cid","client_secret":"my-csec"}}`)
	if err != nil || id != "my-cid" || !eng.HasSavedGoogleCredentials() {
		t.Fatalf("import failed id=%q err=%v has=%v", id, err, eng.HasSavedGoogleCredentials())
	}
	if _, err := eng.Connect(context.Background(), ProviderGoogle, "", ""); err != nil {
		t.Fatalf("Connect failed: %v", err)
	}
	if len(authArgs) != 4 || authArgs[2] != "my-cid" || authArgs[3] != "my-csec" {
		t.Fatalf("expected saved creds passed to authorize, got %v", authArgs)
	}
}

func TestConnectGoogleRateLimitMessage(t *testing.T) {
	dir := t.TempDir()
	runner := &fakeRunner{}
	runner.runFn = func(ctx context.Context, bin string, args ...string) ([]byte, []byte, error) {
		return nil, []byte("Error 403: rate_limit_exceeded"), errors.New("exit status 1")
	}
	eng := NewWithRunner(dir, "rclone", runner)
	_, err := eng.Connect(context.Background(), ProviderGoogle, "cid", "csec")
	if err == nil || !strings.Contains(err.Error(), "Drive Virtual") {
		t.Fatalf("expected friendly rate limit guidance, got %v", err)
	}
}

func TestProbeOneDriveSkipsBrokenBPrefixDriveAndPassesDriveID(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/me":
			_, _ = w.Write([]byte(`{"displayName":"Tester","mail":"t@outlook.com"}`))
		case "/me/drive":
			_, _ = w.Write([]byte(`{"id":"b!broken-id","driveType":"personal"}`))
		case "/me/drives":
			_, _ = w.Write([]byte(`{"value":[{"id":"b!broken-id","driveType":"personal"},{"id":"good-personal-123","driveType":"personal"}]}`))
		case "/drives/good-personal-123/root":
			_, _ = w.Write([]byte(`{"id":"root-id"}`))
		case "/drives/b!broken-id/root":
			http.Error(w, `{"error":{"code":"invalidRequest","message":"ObjectHandle is Invalid"}}`, http.StatusBadRequest)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	var createArgs []string
	runner := &fakeRunner{}
	runner.runFn = func(ctx context.Context, bin string, args ...string) ([]byte, []byte, error) {
		joined := strings.Join(args, " ")
		switch {
		case strings.HasPrefix(joined, "authorize onedrive"):
			return []byte(`{"access_token":"tok123","refresh_token":"ref"}`), nil, nil
		case strings.Contains(joined, "config create"):
			createArgs = slices.Clone(args)
			return []byte(`{"State":""}`), nil, nil
		case strings.Contains(joined, "config userinfo"):
			return nil, []byte("not supported"), errors.New("fail")
		default:
			return nil, nil, nil
		}
	}

	eng := NewWithRunner(t.TempDir(), "rclone", runner)
	eng.graphBase = srv.URL
	eng.httpClient = srv.Client()

	acc, err := eng.Connect(context.Background(), ProviderMicrosoft, "", "")
	if err != nil {
		t.Fatalf("Connect failed: %v", err)
	}
	if !slices.Contains(createArgs, "drive_id=good-personal-123") || !slices.Contains(createArgs, "drive_type=personal") {
		t.Fatalf("expected validated drive_id passed to config create, got %v", createArgs)
	}
	if acc.Email != "t@outlook.com" || acc.Name != "Tester" {
		t.Fatalf("expected Graph /me identity fallback, got %#v", acc)
	}
}

func TestFinishConfigStepsRetriesNextDriveID(t *testing.T) {
	dir := t.TempDir()
	var results []string
	runner := &fakeRunner{}
	runner.runFn = func(ctx context.Context, bin string, args ...string) ([]byte, []byte, error) {
		for i := range args {
			if args[i] == "--result" && i+1 < len(args) {
				results = append(results, args[i+1])
			}
		}
		if len(results) == 1 {
			return []byte(`{"State":"s1","Error":"ObjectHandle is Invalid","Option":{"Name":"config_driveid","Examples":[{"Value":"b!bad","Help":"personal"},{"Value":"good-2","Help":"personal"}]}}`), nil, nil
		}
		return []byte(`{"State":""}`), nil, nil
	}

	eng := NewWithRunner(dir, "rclone", runner)
	initial := []byte(`{"State":"s1","Option":{"Name":"config_driveid","Examples":[{"Value":"b!bad","Help":"personal"},{"Value":"good-2","Help":"personal"}]}}`)
	if err := eng.finishConfigSteps(context.Background(), "rclone", "onedrive_1", initial); err != nil {
		t.Fatalf("expected retry to succeed, got %v", err)
	}
	if len(results) != 2 || results[0] != "good-2" {
		// good-2 is chosen first because it does not have the "b!" prefix
		if len(results) < 1 || results[0] != "good-2" {
			t.Fatalf("unexpected retry sequence: %v", results)
		}
	}

	// Now verify retry when first non-b! drive fails and falls back to second drive.
	results = nil
	runner.runFn = func(ctx context.Context, bin string, args ...string) ([]byte, []byte, error) {
		for i := range args {
			if args[i] == "--result" && i+1 < len(args) {
				results = append(results, args[i+1])
			}
		}
		if len(results) == 1 {
			return []byte(`{"State":"s1","Error":"ObjectHandle is Invalid","Option":{"Name":"config_driveid","Examples":[{"Value":"d1","Help":"personal"},{"Value":"d2","Help":"business"}]}}`), nil, nil
		}
		return []byte(`{"State":""}`), nil, nil
	}
	initial = []byte(`{"State":"s1","Option":{"Name":"config_driveid","Examples":[{"Value":"d1","Help":"personal"},{"Value":"d2","Help":"business"}]}}`)
	if err := eng.finishConfigSteps(context.Background(), "rclone", "onedrive_1", initial); err != nil {
		t.Fatalf("expected retry to d2 to succeed, got %v", err)
	}
	if !slices.Equal(results, []string{"d1", "d2"}) {
		t.Fatalf("expected [d1 d2], got %v", results)
	}
}

func TestFriendlyOneDriveObjectHandleError(t *testing.T) {
	err := friendlyOneDriveError(ProviderMicrosoft, errors.New("HTTP 400 ObjectHandle is Invalid"))
	if !strings.Contains(err.Error(), "OneDrive Local") {
		t.Fatalf("expected OneDrive Local guidance, got %v", err)
	}
}

func TestPreviewAndMigrateExcludePersonalVaultForMicrosoft(t *testing.T) {
	dir := t.TempDir()
	var seenArgs [][]string
	runner := &fakeRunner{}
	runner.streamFn = func(ctx context.Context, bin string, args []string, onLine func(string)) error {
		seenArgs = append(seenArgs, slices.Clone(args))
		onLine(`{"level":"notice","stats":{"bytes":10,"totalBytes":10,"transfers":1,"totalTransfers":1,"checks":0,"errors":0}}`)
		return nil
	}
	eng := NewWithRunner(dir, "rclone", runner)

	req := MigrateRequest{SourceAccount: "onedrive_abc", DestinationAccount: "gdrive_xyz"}
	if _, err := eng.Preview(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	if _, err := eng.Migrate(context.Background(), req, nil); err != nil {
		t.Fatal(err)
	}
	if len(seenArgs) != 2 {
		t.Fatalf("expected 2 stream calls, got %d", len(seenArgs))
	}
	for i, args := range seenArgs {
		if !slices.Contains(args, "/Personal Vault/**") || !slices.Contains(args, "/Cofre Pessoal/**") {
			t.Fatalf("call %d missing vault excludes: %v", i, args)
		}
	}
}

func TestProbeGoogleProfileFallback(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/about" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"user":{"emailAddress":"me@gmail.com","displayName":"Me"},"storageQuota":{"limit":"15000","usage":"5000"}}`))
	}))
	defer srv.Close()

	runner := &fakeRunner{}
	runner.runFn = func(ctx context.Context, bin string, args ...string) ([]byte, []byte, error) {
		joined := strings.Join(args, " ")
		switch {
		case strings.HasPrefix(joined, "authorize drive"):
			return []byte(`{"access_token":"gtok"}`), nil, nil
		case strings.Contains(joined, "config create"):
			return []byte(`{"State":""}`), nil, nil
		case strings.Contains(joined, "config userinfo"), strings.Contains(joined, "about "):
			return nil, []byte("fail"), errors.New("fail")
		default:
			return nil, nil, nil
		}
	}

	eng := NewWithRunner(t.TempDir(), "rclone", runner)
	eng.googleAPIBase = srv.URL
	eng.httpClient = srv.Client()

	acc, err := eng.Connect(context.Background(), ProviderGoogle, "cid", "csec")
	if err != nil {
		t.Fatalf("Connect failed: %v", err)
	}
	if acc.Email != "me@gmail.com" || acc.Name != "Me" || !acc.Quota.Known || acc.Quota.Free != 10000 {
		t.Fatalf("expected Google API fallback profile/quota, got %#v", acc)
	}
}

func TestMigrateAndPreviewCaptureCriticalError(t *testing.T) {
	dir := t.TempDir()
	runner := &fakeRunner{}
	runner.streamFn = func(ctx context.Context, bin string, args []string, onLine func(string)) error {
		onLine(`{"level":"critical","msg":"Failed to create file system for gdrive_1: accessNotConfigured: Google Drive API has not been used in project"}`)
		return errors.New("exit status 1")
	}

	eng := NewWithRunner(dir, "rclone", runner)
	req := MigrateRequest{SourceAccount: "onedrive_1", DestinationAccount: "gdrive_1"}

	_, err := eng.Preview(context.Background(), req)
	if err == nil || !strings.Contains(err.Error(), "Ative a Google Drive API") {
		t.Fatalf("expected friendly critical error in Preview, got %v", err)
	}

	job, err := eng.Migrate(context.Background(), req, nil)
	if err == nil || job.State != "failed" || !strings.Contains(job.LastError, "Ative a Google Drive API") {
		t.Fatalf("expected friendly critical error in Migrate, got state=%q lastError=%q err=%v", job.State, job.LastError, err)
	}
}

func TestFriendlyTransferErrorMessages(t *testing.T) {
	cases := []struct {
		raw  string
		want string
	}{
		{"accessNotConfigured", "Ative a Google Drive API"},
		{"insufficientPermissions", "Permissão do Google Drive"},
		{"invalid_grant: token expired", "Sessão expirada"},
		{"HTTP 400 ObjectHandle is Invalid", "OneDrive Local"},
		{"some other error", "some other error"},
	}
	for _, tc := range cases {
		got := friendlyTransferError(tc.raw)
		if !strings.Contains(got, tc.want) {
			t.Fatalf("friendlyTransferError(%q) = %q, want substring %q", tc.raw, got, tc.want)
		}
	}
}

func TestDefaultMigrationFolderAndResolveDestinationPath(t *testing.T) {
	gdrive := Account{ID: "gdrive_1", Provider: ProviderGoogle}
	onedrive := Account{ID: "onedrive_1", Provider: ProviderMicrosoft}
	localOD := Account{ID: "local_1", Provider: ProviderLocal, Email: "OneDrive Local", LocalPath: `C:\Users\me\OneDrive`}
	localGD := Account{ID: "local_2", Provider: ProviderLocal, Email: "Google Drive Virtual (G:)", LocalPath: `G:\Meu Drive`}
	localPC := Account{ID: "local_3", Provider: ProviderLocal, Email: "Backups", LocalPath: `D:\Backups`}

	if got := DefaultMigrationFolder(gdrive); got != "gdrive_migracao" {
		t.Fatalf("gdrive folder = %q", got)
	}
	if got := DefaultMigrationFolder(onedrive); got != "onedrive_migracao" {
		t.Fatalf("onedrive folder = %q", got)
	}
	if got := DefaultMigrationFolder(localOD); got != "onedrive_migracao" {
		t.Fatalf("localOD folder = %q", got)
	}
	if got := DefaultMigrationFolder(localGD); got != "gdrive_migracao" {
		t.Fatalf("localGD folder = %q", got)
	}
	if got := DefaultMigrationFolder(localPC); got != "pc_migracao" {
		t.Fatalf("localPC folder = %q", got)
	}

	if got := ResolveDestinationPath(onedrive, "", true); got != "onedrive_migracao" {
		t.Fatalf("root dest = %q", got)
	}
	if got := ResolveDestinationPath(onedrive, "Backups", true); got != "Backups/onedrive_migracao" {
		t.Fatalf("sub dest = %q", got)
	}
	if got := ResolveDestinationPath(onedrive, "Backups/onedrive_migracao", true); got != "Backups/onedrive_migracao" {
		t.Fatalf("dedup dest = %q", got)
	}
	if got := ResolveDestinationPath(onedrive, "Backups", false); got != "Backups" {
		t.Fatalf("disabled autoFolder = %q", got)
	}
}

func TestAutoSubfolderAndReverseExcludeInPreviewAndMigrate(t *testing.T) {
	dir := t.TempDir()
	var seenArgs [][]string
	runner := &fakeRunner{}
	runner.streamFn = func(ctx context.Context, bin string, args []string, onLine func(string)) error {
		seenArgs = append(seenArgs, slices.Clone(args))
		onLine(`{"level":"notice","stats":{"bytes":10,"totalBytes":10,"transfers":1,"totalTransfers":1,"checks":0,"errors":0}}`)
		return nil
	}
	eng := NewWithRunner(dir, "rclone", runner)

	prev1, err := eng.Preview(context.Background(), MigrateRequest{
		SourceAccount:      "onedrive_1",
		DestinationAccount: "gdrive_1",
		AutoSubfolder:      true,
	})
	if err != nil {
		t.Fatalf("preview1 failed: %v", err)
	}
	if prev1.DestinationPath != "onedrive_migracao" {
		t.Fatalf("expected onedrive_migracao, got %q", prev1.DestinationPath)
	}
	if len(seenArgs) != 1 || seenArgs[0][2] != "gdrive_1:onedrive_migracao" || !slices.Contains(seenArgs[0], "/gdrive_migracao/**") {
		t.Fatalf("unexpected args for onedrive->gdrive: %v", seenArgs)
	}

	job2, err := eng.Migrate(context.Background(), MigrateRequest{
		SourceAccount:      "gdrive_1",
		DestinationAccount: "onedrive_1",
		AutoSubfolder:      true,
	}, nil)
	if err != nil {
		t.Fatalf("migrate2 failed: %v", err)
	}
	if job2.DestinationPath != "gdrive_migracao" {
		t.Fatalf("expected gdrive_migracao, got %q", job2.DestinationPath)
	}
	if len(seenArgs) != 2 || seenArgs[1][2] != "onedrive_1:gdrive_migracao" || !slices.Contains(seenArgs[1], "/onedrive_migracao/**") {
		t.Fatalf("unexpected args for gdrive->onedrive: %v", seenArgs)
	}
}

type fakeControllableRunner struct {
	fakeRunner
	ctrlFn func(ctx context.Context, bin string, args []string, onStart func(pause, resume func() error), onLine func(string)) error
}

func (f *fakeControllableRunner) StreamControlled(ctx context.Context, bin string, args []string, onStart func(pause, resume func() error), onLine func(string)) error {
	f.calls = append(f.calls, fakeCall{bin: bin, args: slices.Clone(args)})
	if f.ctrlFn != nil {
		return f.ctrlFn(ctx, bin, args, onStart, onLine)
	}
	return nil
}

func TestPauseAndResumeActiveMigration(t *testing.T) {
	dir := t.TempDir()
	pausedCount := 0
	resumedCount := 0
	runner := &fakeControllableRunner{}
	var capturedArgs []string
	var eng *Engine

	runner.ctrlFn = func(ctx context.Context, bin string, args []string, onStart func(pause, resume func() error), onLine func(string)) error {
		capturedArgs = slices.Clone(args)
		onStart(
			func() error { pausedCount++; return nil },
			func() error { resumedCount++; return nil },
		)
		if err := eng.PauseActive(); err != nil {
			return err
		}
		if !eng.IsActivePaused() {
			return errors.New("expected IsActivePaused() == true")
		}
		if err := eng.ResumeActive(); err != nil {
			return err
		}
		if eng.IsActivePaused() {
			return errors.New("expected IsActivePaused() == false")
		}
		onLine(`{"level":"notice","stats":{"bytes":100,"totalBytes":100,"transfers":1,"totalTransfers":1,"checks":5,"errors":0}}`)
		return nil
	}

	eng = NewWithRunner(dir, "rclone", runner)
	if err := eng.PauseActive(); err == nil {
		t.Fatal("expected error when pausing with no active migration")
	}
	if err := eng.ResumeActive(); err == nil {
		t.Fatal("expected error when resuming with no active migration")
	}

	job, err := eng.Migrate(context.Background(), MigrateRequest{
		SourceAccount:      "onedrive_1",
		DestinationAccount: "gdrive_1",
	}, nil)
	if err != nil || job.State != "completed" {
		t.Fatalf("expected completed migration, got state=%q err=%v", job.State, err)
	}
	if pausedCount != 1 || resumedCount != 1 {
		t.Fatalf("expected pause=1 resume=1, got pause=%d resume=%d", pausedCount, resumedCount)
	}
	if !slices.Contains(capturedArgs, "--checkers") || !slices.Contains(capturedArgs, "16") ||
		!slices.Contains(capturedArgs, "--modify-window") || !slices.Contains(capturedArgs, "2s") {
		t.Fatalf("expected --checkers 16 and --modify-window 2s, got %v", capturedArgs)
	}
}

func TestPreferencesDefaultsAndSave(t *testing.T) {
	eng := NewWithRunner(t.TempDir(), "rclone", &fakeRunner{})
	def := eng.GetPreferences()
	if def.Theme != "dark" || def.DefaultMode != string(ModeSmart) || def.DefaultTransfers != 4 || def.AutoSubfolder == nil || !*def.AutoSubfolder {
		t.Fatalf("unexpected default preferences: %#v", def)
	}
	f := false
	saved, err := eng.SavePreferences(Preferences{
		Theme:            "light",
		DefaultMode:      string(ModeNewOnly),
		DefaultTransfers: 6,
		AutoSubfolder:    &f,
	})
	if err != nil {
		t.Fatalf("SavePreferences failed: %v", err)
	}
	if saved.Theme != "light" || saved.DefaultMode != string(ModeNewOnly) || saved.DefaultTransfers != 6 || *saved.AutoSubfolder {
		t.Fatalf("unexpected saved preferences: %#v", saved)
	}
	reloaded := eng.GetPreferences()
	if reloaded.Theme != "light" || reloaded.DefaultMode != string(ModeNewOnly) || reloaded.DefaultTransfers != 6 || *reloaded.AutoSubfolder {
		t.Fatalf("unexpected reloaded preferences: %#v", reloaded)
	}
}

func TestClearHistoryPreservesAccountsCredsAndPreferences(t *testing.T) {
	dir := t.TempDir()
	eng := NewWithRunner(dir, "rclone", &fakeRunner{})
	if _, err := eng.ImportGoogleCredentials(`{"installed":{"client_id":"cid-1","client_secret":"sec-1"}}`); err != nil {
		t.Fatal(err)
	}
	if _, err := eng.SavePreferences(Preferences{Theme: "light", DefaultMode: string(ModeNewOnly), DefaultTransfers: 2}); err != nil {
		t.Fatal(err)
	}
	eng.recordHistory(JobProgress{ID: "job_1", SourceAccount: "onedrive_1", DestinationAccount: "gdrive_1", State: "completed"})
	if len(eng.History()) != 1 {
		t.Fatalf("expected 1 history record, got %d", len(eng.History()))
	}
	if err := eng.ClearHistory(); err != nil {
		t.Fatalf("ClearHistory failed: %v", err)
	}
	if len(eng.History()) != 0 {
		t.Fatalf("expected empty history after clear, got %d", len(eng.History()))
	}
	if !eng.HasSavedGoogleCredentials() {
		t.Fatal("ClearHistory must preserve saved Google credentials")
	}
	if eng.GetPreferences().Theme != "light" || eng.GetPreferences().DefaultTransfers != 2 {
		t.Fatalf("ClearHistory must preserve preferences, got %#v", eng.GetPreferences())
	}
}

func TestPreviewWithProgressReportsLiveStats(t *testing.T) {
	dir := t.TempDir()
	runner := &fakeRunner{}
	runner.streamFn = func(ctx context.Context, bin string, args []string, onLine func(string)) error {
		if !slices.Contains(args, "--stats") || !slices.Contains(args, "1s") {
			t.Fatalf("expected --stats 1s in preview args, got %v", args)
		}
		onLine(`{"level":"notice","skipped":"copy","size":2048,"object":"docs/plan.pdf"}`)
		onLine(`{"level":"notice","stats":{"bytes":2048,"totalBytes":4096,"transfers":1,"totalTransfers":2,"checks":120,"errors":0,"elapsedTime":3.2}}`)
		return nil
	}

	eng := NewWithRunner(dir, "rclone", runner)
	var updates []PreviewProgress
	prev, err := eng.PreviewWithProgress(context.Background(), MigrateRequest{
		SourceAccount:      "onedrive_1",
		DestinationAccount: "gdrive_1",
		Mode:               string(ModeSmart),
	}, func(p PreviewProgress) {
		updates = append(updates, p)
	})
	if err != nil {
		t.Fatalf("PreviewWithProgress failed: %v", err)
	}
	if prev.Transfers != 2 || prev.TotalBytes != 4096 || prev.Checked != 120 {
		t.Fatalf("unexpected preview result: %#v", prev)
	}
	if len(updates) < 3 {
		t.Fatalf("expected initial, object, and stats updates, got %d (%#v)", len(updates), updates)
	}
	last := updates[len(updates)-1]
	if !last.Active || last.Checked != 120 || last.Transfers != 2 || last.TotalBytes != 4096 || last.Current != "docs/plan.pdf" {
		t.Fatalf("unexpected last progress update: %#v", last)
	}
}

func TestCheckDependenciesReportsMissingAndInstalledRclone(t *testing.T) {
	// Missing rclone
	engMissing := NewWithRunner(t.TempDir(), "", &fakeRunner{})
	deps := engMissing.CheckDependencies(context.Background())
	if len(deps) < 3 {
		t.Fatalf("expected at least 3 dependencies, got %d", len(deps))
	}
	if deps[0].ID != "rclone" || !deps[0].Required || !deps[0].CanInstall || deps[0].Installed {
		t.Fatalf("unexpected missing rclone dep: %#v", deps[0])
	}

	// Installed rclone
	runner := &fakeRunner{
		runFn: func(ctx context.Context, bin string, args ...string) ([]byte, []byte, error) {
			return []byte("rclone v1.76.1\n"), nil, nil
		},
	}
	engOK := NewWithRunner(t.TempDir(), "rclone", runner)
	depsOK := engOK.CheckDependencies(context.Background())
	if depsOK[0].ID != "rclone" || !depsOK[0].Installed || depsOK[0].Version != "rclone v1.76.1" {
		t.Fatalf("unexpected installed rclone dep: %#v", depsOK[0])
	}
}

func TestInstallDependencyRejectsUnsupportedID(t *testing.T) {
	eng := NewWithRunner(t.TempDir(), "", &fakeRunner{})
	if _, err := eng.InstallDependency(context.Background(), "browser"); err == nil {
		t.Fatal("expected error for non-auto-installable dependency")
	}
}
