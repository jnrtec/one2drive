package engine_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"one2drive/internal/app"
	"one2drive/internal/engine"
)

func noProxyClient() *http.Client {
	return &http.Client{
		Timeout:   30 * time.Second,
		Transport: &http.Transport{Proxy: nil},
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func startRealAuthorize(t *testing.T, bin string, args ...string) (*exec.Cmd, string, func()) {
	t.Helper()
	cmdArgs := append([]string{"authorize"}, args...)
	cmdArgs = append(cmdArgs, "--auth-no-open-browser")
	cmd := exec.Command(bin, cmdArgs...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("start rclone authorize: %v", err)
	}
	cleanup := func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	}

	re := regexp.MustCompile(`http://127\.0\.0\.1:53682/auth\?state=[A-Za-z0-9_\-=+%]+`)
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		if m := re.FindString(stderr.String()); m != "" {
			return cmd, m, cleanup
		}
		time.Sleep(150 * time.Millisecond)
	}
	cleanup()
	t.Fatalf("timed out waiting for rclone authorize URL; stderr=%s", stderr.String())
	return nil, "", func() {}
}

func TestRealFreeAuthPortKillsStaleAuthorize(t *testing.T) {
	bin, err := engine.ResolveBinary(t.TempDir())
	if err != nil {
		t.Skip("rclone binary not available:", err)
	}
	ctx := context.Background()
	if err := engine.FreeAuthPortForTest(ctx); err != nil {
		t.Fatalf("initial freeAuthPort failed: %v", err)
	}

	_, _, cleanup := startRealAuthorize(t, bin, "onedrive")
	defer cleanup()

	ln, err := net.Listen("tcp", "127.0.0.1:53682")
	if err == nil {
		_ = ln.Close()
		t.Fatal("expected port 53682 to be held by rclone authorize")
	}

	if err := engine.FreeAuthPortForTest(ctx); err != nil {
		t.Fatalf("freeAuthPort failed to release port 53682: %v", err)
	}

	ln, err = net.Listen("tcp", "127.0.0.1:53682")
	if err != nil {
		t.Fatalf("port 53682 still busy after freeAuthPort: %v", err)
	}
	_ = ln.Close()
}

func TestRealOAuthRedirectEndpoints(t *testing.T) {
	bin, err := engine.ResolveBinary(t.TempDir())
	if err != nil {
		t.Skip("rclone binary not available:", err)
	}
	ctx := context.Background()
	if err := engine.FreeAuthPortForTest(ctx); err != nil {
		t.Fatalf("freeAuthPort failed: %v", err)
	}
	client := noProxyClient()

	// 1. OneDrive redirect check
	_, authURL, cleanupMS := startRealAuthorize(t, bin, "onedrive")
	resp, err := client.Get(authURL)
	if err != nil {
		cleanupMS()
		t.Fatalf("GET onedrive authURL failed: %v", err)
	}
	_ = resp.Body.Close()
	locMS := resp.Header.Get("Location")
	cleanupMS()
	if resp.StatusCode != http.StatusFound && resp.StatusCode != http.StatusTemporaryRedirect {
		t.Fatalf("onedrive redirect status=%d loc=%q", resp.StatusCode, locMS)
	}
	uMS, err := url.Parse(locMS)
	if err != nil || !strings.Contains(uMS.Host, "login.microsoftonline.com") {
		t.Fatalf("unexpected OneDrive redirect URL: %q", locMS)
	}
	scopeMS := uMS.Query().Get("scope")
	if !strings.Contains(scopeMS, "Files.ReadWrite") || !strings.Contains(scopeMS, "offline_access") {
		t.Fatalf("unexpected OneDrive scope: %q", scopeMS)
	}

	if err := engine.FreeAuthPortForTest(ctx); err != nil {
		t.Fatalf("freeAuthPort between checks failed: %v", err)
	}

	// 2. Google Drive redirect check with custom client ID
	_, gURL, cleanupG := startRealAuthorize(t, bin, "drive", "fake-cid-test", "fake-csec-test")
	defer cleanupG()
	respG, err := client.Get(gURL)
	if err != nil {
		t.Fatalf("GET drive authURL failed: %v", err)
	}
	_ = respG.Body.Close()
	locG := respG.Header.Get("Location")
	if respG.StatusCode != http.StatusFound && respG.StatusCode != http.StatusTemporaryRedirect {
		t.Fatalf("google redirect status=%d loc=%q", respG.StatusCode, locG)
	}
	uG, err := url.Parse(locG)
	if err != nil || !strings.Contains(uG.Host, "accounts.google.com") {
		t.Fatalf("unexpected Google redirect URL: %q", locG)
	}
	if uG.Query().Get("client_id") != "fake-cid-test" {
		t.Fatalf("expected custom client_id, got %q", uG.Query().Get("client_id"))
	}
	if !strings.Contains(uG.Query().Get("scope"), "https://www.googleapis.com/auth/drive") {
		t.Fatalf("unexpected Google scope: %q", uG.Query().Get("scope"))
	}
}

func TestRealEndToEndPreviewMigrateIncrementalAndAppAPI(t *testing.T) {
	if _, err := engine.ResolveBinary(t.TempDir()); err != nil {
		t.Skip("rclone binary not available:", err)
	}
	appDir := t.TempDir()
	srcDir := t.TempDir()
	dstDir := t.TempDir()

	files := map[string]string{
		"a.txt":            "hello one2drive",
		"sub/b.txt":        "second file content 12345",
		"sub/deep/c.dat":   "binary-like payload 999999999",
	}
	var wantTotal int64
	for rel, content := range files {
		full := filepath.Join(srcDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		wantTotal += int64(len(content))
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	srv := app.New(appDir)
	base, token, err := srv.StartLocal(ctx)
	if err != nil {
		t.Fatalf("StartLocal failed: %v", err)
	}
	client := noProxyClient()

	doAPI := func(method, path string, body any, dst any) int {
		t.Helper()
		var r io.Reader
		if body != nil {
			b, err := json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
			r = bytes.NewReader(b)
		}
		req, err := http.NewRequestWithContext(ctx, method, base+path, r)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("X-One2Drive-Token", token)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("%s %s failed: %v", method, path, err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		if dst != nil && len(raw) > 0 && resp.StatusCode >= 200 && resp.StatusCode < 300 {
			if err := json.Unmarshal(raw, dst); err != nil {
				t.Fatalf("decode %s %s: %v (raw=%s)", method, path, err, string(raw))
			}
		}
		if resp.StatusCode >= 400 {
			t.Fatalf("%s %s returned %d: %s", method, path, resp.StatusCode, string(raw))
		}
		return resp.StatusCode
	}

	var status struct {
		Engine engine.EngineStatus `json:"engine"`
	}
	doAPI(http.MethodGet, "/api/status", nil, &status)
	if !status.Engine.Available {
		t.Fatal("expected real rclone engine available")
	}

	var srcAcc, dstAcc engine.Account
	doAPI(http.MethodPost, "/api/accounts/add-local", map[string]string{"label": "Origem", "path": srcDir}, &srcAcc)
	doAPI(http.MethodPost, "/api/accounts/add-local", map[string]string{"label": "Destino", "path": dstDir}, &dstAcc)

	var folders struct {
		Folders []engine.Folder `json:"folders"`
	}
	doAPI(http.MethodPost, "/api/folders", map[string]string{"accountId": srcAcc.ID, "path": ""}, &folders)
	if len(folders.Folders) != 1 || folders.Folders[0].Name != "sub" {
		t.Fatalf("unexpected folders: %#v", folders.Folders)
	}

	migReq := engine.MigrateRequest{
		SourceAccount:      srcAcc.ID,
		DestinationAccount: dstAcc.ID,
		Mode:               string(engine.ModeSmart),
		Transfers:          2,
	}

	var prev1 engine.PreviewResult
	doAPI(http.MethodPost, "/api/preview", migReq, &prev1)
	if prev1.Transfers != 3 || prev1.TotalBytes != wantTotal {
		t.Fatalf("preview1 got transfers=%d bytes=%d, want transfers=3 bytes=%d", prev1.Transfers, prev1.TotalBytes, wantTotal)
	}

	code := doAPI(http.MethodPost, "/api/migrate/start", migReq, nil)
	if code != http.StatusAccepted {
		t.Fatalf("start returned %d", code)
	}

	deadline := time.Now().Add(20 * time.Second)
	var job engine.JobProgress
	for time.Now().Before(deadline) {
		doAPI(http.MethodGet, "/api/migrate/status", nil, &job)
		if job.State != "running" && job.State != "idle" {
			break
		}
		time.Sleep(150 * time.Millisecond)
	}
	if job.State != "completed" || job.Errors != 0 {
		t.Fatalf("unexpected final job: %#v", job)
	}

	// Verify byte-for-byte copy
	for rel, want := range files {
		got, err := os.ReadFile(filepath.Join(dstDir, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("missing copied file %s: %v", rel, err)
		}
		if string(got) != want {
			t.Fatalf("file %s content mismatch: got %q want %q", rel, string(got), want)
		}
	}

	// Verify history saved
	var stAfter struct {
		History []engine.HistoryRecord `json:"history"`
	}
	doAPI(http.MethodGet, "/api/status", nil, &stAfter)
	if len(stAfter.History) != 1 || stAfter.History[0].State != "completed" {
		t.Fatalf("unexpected history: %#v", stAfter.History)
	}

	// Second preview must skip all 3 identical files
	var prev2 engine.PreviewResult
	doAPI(http.MethodPost, "/api/preview", migReq, &prev2)
	if prev2.Transfers != 0 || prev2.Checked != 3 {
		t.Fatalf("incremental preview2 expected transfers=0 checked=3, got transfers=%d checked=%d", prev2.Transfers, prev2.Checked)
	}
}

func TestRealMigrateSurfacesCriticalErrorMessage(t *testing.T) {
	if _, err := engine.ResolveBinary(t.TempDir()); err != nil {
		t.Skip("rclone binary not available:", err)
	}
	eng := engine.New(t.TempDir())
	job, err := eng.Migrate(context.Background(), engine.MigrateRequest{
		SourceAccount:      "missing_src",
		DestinationAccount: "missing_dst",
	}, nil)
	if err == nil || job.State != "failed" {
		t.Fatalf("expected failed migration, got state=%q err=%v", job.State, err)
	}
	if job.LastError == "exit status 1" || !strings.Contains(job.LastError, "didn't find section in config file") {
		t.Fatalf("expected detailed rclone critical message, got %q", job.LastError)
	}
}

func TestRealAutoSubfolderCreatesFolderAndSkipsReverseLoop(t *testing.T) {
	if _, err := engine.ResolveBinary(t.TempDir()); err != nil {
		t.Skip("rclone binary not available:", err)
	}
	eng := engine.New(t.TempDir())
	odDir := t.TempDir()
	gdDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(odDir, "from_od.txt"), []byte("onedrive data"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gdDir, "from_gd.txt"), []byte("gdrive data"), 0o644); err != nil {
		t.Fatal(err)
	}

	odAcc, err := eng.AddLocalAccount(context.Background(), "OneDrive Local", odDir)
	if err != nil {
		t.Fatal(err)
	}
	gdAcc, err := eng.AddLocalAccount(context.Background(), "Google Drive Virtual (G:)", gdDir)
	if err != nil {
		t.Fatal(err)
	}

	// 1. OneDrive -> Google Drive: lands inside <gdDir>/onedrive_migracao/from_od.txt
	job1, err := eng.Migrate(context.Background(), engine.MigrateRequest{
		SourceAccount:      odAcc.ID,
		DestinationAccount: gdAcc.ID,
		AutoSubfolder:      true,
	}, nil)
	if err != nil || job1.State != "completed" || job1.DestinationPath != "onedrive_migracao" {
		t.Fatalf("job1 failed: %#v err=%v", job1, err)
	}
	if _, err := os.Stat(filepath.Join(gdDir, "onedrive_migracao", "from_od.txt")); err != nil {
		t.Fatalf("expected file inside onedrive_migracao: %v", err)
	}

	// 2. Google Drive -> OneDrive: lands inside <odDir>/gdrive_migracao/from_gd.txt
	//    and MUST NOT copy onedrive_migracao back to OneDrive!
	job2, err := eng.Migrate(context.Background(), engine.MigrateRequest{
		SourceAccount:      gdAcc.ID,
		DestinationAccount: odAcc.ID,
		AutoSubfolder:      true,
	}, nil)
	if err != nil || job2.State != "completed" || job2.DestinationPath != "gdrive_migracao" {
		t.Fatalf("job2 failed: %#v err=%v", job2, err)
	}
	if _, err := os.Stat(filepath.Join(odDir, "gdrive_migracao", "from_gd.txt")); err != nil {
		t.Fatalf("expected file inside gdrive_migracao: %v", err)
	}
	if _, err := os.Stat(filepath.Join(odDir, "gdrive_migracao", "onedrive_migracao")); !os.IsNotExist(err) {
		t.Fatalf("reverse loop detected: onedrive_migracao was copied back into gdrive_migracao")
	}
}

func TestRealLivePauseAndResume(t *testing.T) {
	if _, err := engine.ResolveBinary(t.TempDir()); err != nil {
		t.Skip("rclone binary not available:", err)
	}
	eng := engine.New(t.TempDir())
	srcDir := t.TempDir()
	dstDir := t.TempDir()

	// Create enough small files so rclone stays running long enough to suspend/resume reliably.
	payload := bytes.Repeat([]byte("one2drive-pause-resume-test-"), 2048) // ~56 KiB each
	const fileCount = 80
	for i := 0; i < fileCount; i++ {
		name := filepath.Join(srcDir, "sub", "file_"+string(rune('a'+(i/26)))+string(rune('a'+(i%26)))+".bin")
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, payload, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	srcAcc, err := eng.AddLocalAccount(context.Background(), "Src", srcDir)
	if err != nil {
		t.Fatal(err)
	}
	dstAcc, err := eng.AddLocalAccount(context.Background(), "Dst", dstDir)
	if err != nil {
		t.Fatal(err)
	}

	pausedOnce := false
	resumedOnce := false
	job, err := eng.Migrate(context.Background(), engine.MigrateRequest{
		SourceAccount:      srcAcc.ID,
		DestinationAccount: dstAcc.ID,
		Transfers:          2,
	}, func(p engine.JobProgress) {
		if pausedOnce || p.State != "running" {
			return
		}
		if pErr := eng.PauseActive(); pErr == nil {
			pausedOnce = true
			go func() {
				time.Sleep(300 * time.Millisecond)
				if rErr := eng.ResumeActive(); rErr == nil {
					resumedOnce = true
				}
			}()
		}
	})
	if err != nil || job.State != "completed" || job.Errors != 0 {
		t.Fatalf("live pause/resume migration failed: state=%q errors=%d err=%v", job.State, job.Errors, err)
	}
	if !pausedOnce || !resumedOnce {
		t.Logf("note: copy finished before pause/resume triggered (paused=%v resumed=%v)", pausedOnce, resumedOnce)
	}
}
