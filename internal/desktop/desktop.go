package desktop

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"

	gio "gioui.org/app"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"one2drive/internal/app"
	"one2drive/internal/engine"
)

type statusResponse struct {
	Engine              engine.EngineStatus       `json:"engine"`
	Dependencies        []engine.DependencyStatus `json:"dependencies"`
	Accounts            []engine.Account          `json:"accounts"`
	DetectedDrives      []engine.DetectedDrive `json:"detectedDrives"`
	HasGoogleCreds      bool                   `json:"hasGoogleCreds"`
	GoogleClientPreview string                 `json:"googleClientPreview"`
	Preferences         engine.Preferences     `json:"preferences"`
	Job                 engine.JobProgress     `json:"job"`
	PreviewProgress     engine.PreviewProgress `json:"previewProgress"`
	Connecting          bool                   `json:"connecting"`
	History             []engine.HistoryRecord `json:"history"`
}

type folderResponse struct {
	Folders []engine.Folder `json:"folders"`
}

type uiState struct {
	engineStatus        engine.EngineStatus
	dependencies        []engine.DependencyStatus
	accounts            []engine.Account
	detectedDrives      []engine.DetectedDrive
	hasGoogleCreds      bool
	googleClientPreview string
	preferences         engine.Preferences
	job                 engine.JobProgress
	previewProgress     engine.PreviewProgress
	previewRunning      bool
	busyStartedAt       time.Time
	connecting          bool
	history             []engine.HistoryRecord

	page            int // 0=Overview, 1=Migrate, 2=Accounts, 3=History, 4=Settings
	googleTab       int // 0=Cloud JSON, 1=Drive Virtual
	historyFilter   int // 0=All, 1=Completed, 2=Paused, 3=Failed
	clearHistArmed  bool
	busy            bool
	message         string
	messageIsError  bool
	showAdvanced    bool
	sourcePath      string
	destPath        string
	hasPreview      bool
	preview         engine.PreviewResult
	browserOpen     bool
	browserFor      string // "source" | "dest"
	browserPath     string
	browserFolders  []engine.Folder
	browserLoading  bool
	browserError    string
	defaultSelected bool
	prefsLoaded     bool
	themeName       string
}

type windowUI struct {
	window       *gio.Window
	hwnd         uintptr
	theme        *material.Theme
	pal          palette
	appliedTheme string
	brandImg     paint.ImageOp
	hasBrandImg bool
	api         *http.Client
	base        string
	token       string

	stateMu sync.Mutex
	state   uiState

	// Sidebar navigation
	navOverview    widget.Clickable
	navMigrate     widget.Clickable
	navAccounts    widget.Clickable
	navHistory     widget.Clickable
	navSettings    widget.Clickable
	sidebarLiveBtn widget.Clickable
	toggleThemeBtn widget.Clickable
	installEngine  widget.Clickable
	dismissMsgBtn  widget.Clickable

	// Overview CTAs
	ctaConnectBtn     widget.Clickable
	ctaMigrateBtn     widget.Clickable
	ctaManageAccounts widget.Clickable
	ctaViewHistory    widget.Clickable
	heroStartBtn      widget.Clickable
	heroStudioBtn     widget.Clickable

	// Accounts controls
	connectGoogle        widget.Clickable
	connectMS            widget.Clickable
	cancelConnect        widget.Clickable
	segGoogleCloud       widget.Clickable
	segGoogleVirtual     widget.Clickable
	refreshDetectBtn     widget.Clickable
	downloadGDriveBtn    widget.Clickable
	pickFolderBtn        widget.Clickable
	localPathEditor      widget.Editor
	addLocalBtn          widget.Clickable
	toggleAdvanced       widget.Clickable
	openGoogleConsoleBtn widget.Clickable
	pickGoogleJSONBtn    widget.Clickable
	clearGoogleJSONBtn   widget.Clickable
	googleJSONEditor     widget.Editor
	saveGoogleJSONBtn    widget.Clickable
	customClientID       widget.Editor
	customSecret         widget.Editor

	// Migrate controls
	sourceAccount  widget.Enum
	destAccount    widget.Enum
	syncMode       widget.Enum
	streamCount    widget.Enum
	autoSubfolder  widget.Bool
	segModeSmart   widget.Clickable
	segModeNewOnly widget.Clickable
	segStream2     widget.Clickable
	segStream4     widget.Clickable
	segStream6     widget.Clickable
	swapDir         widget.Clickable
	pickSource      widget.Clickable
	pickDest        widget.Clickable
	quickRootSrcBtn widget.Clickable
	quickRootDstBtn widget.Clickable
	browserRoot     widget.Clickable
	browserUp      widget.Clickable
	browserUse     widget.Clickable
	browserClose   widget.Clickable
	previewBtn       widget.Clickable
	cancelPreviewBtn widget.Clickable
	bannerCancelBtn  widget.Clickable
	startBtn         widget.Clickable
	pauseBtn       widget.Clickable
	resumeBtn      widget.Clickable
	stopBtn        widget.Clickable

	// History filters
	segHistAll    widget.Clickable
	segHistDone   widget.Clickable
	segHistPaused widget.Clickable
	segHistFailed widget.Clickable

	// Settings controls
	segThemeDark          widget.Clickable
	segThemeLight         widget.Clickable
	openDataDirBtn        widget.Clickable
	installMissingDepsBtn widget.Clickable
	refreshDepsBtn        widget.Clickable
	clearHistBtn          widget.Clickable
	confirmClearHistBtn   widget.Clickable
	cancelClearHistBtn    widget.Clickable

	// Per-item stable clickables
	clickMu          sync.Mutex
	quotaClicks      map[string]*widget.Clickable
	removeClicks     map[string]*widget.Clickable
	detectedClicks   map[string]*widget.Clickable
	folderClicks     map[string]*widget.Clickable
	historyClicks    map[string]*widget.Clickable
	sourceCardClicks map[string]*widget.Clickable
	destCardClicks   map[string]*widget.Clickable
	depClicks        map[string]*widget.Clickable

	// Scroll containers
	mainList    widget.List
	previewList widget.List
	browserList widget.List

	ops op.Ops
}

// Start launches the loopback API server and opens the native Gio window.
func Start(dataDir string) (func(), error) {
	ctx, cancel := context.WithCancel(context.Background())
	backend := app.New(dataDir)
	base, token, err := backend.StartLocal(ctx)
	if err != nil {
		cancel()
		return nil, err
	}

	th := material.NewTheme()
	brandOp, hasBrand := loadBrandImageOp()
	ui := &windowUI{
		base:           base,
		token:          token,
		api:            &http.Client{},
		theme:          th,
		brandImg:       brandOp,
		hasBrandImg:    hasBrand,
		quotaClicks:      make(map[string]*widget.Clickable),
		removeClicks:     make(map[string]*widget.Clickable),
		detectedClicks:   make(map[string]*widget.Clickable),
		folderClicks:     make(map[string]*widget.Clickable),
		historyClicks:    make(map[string]*widget.Clickable),
		sourceCardClicks: make(map[string]*widget.Clickable),
		destCardClicks:   make(map[string]*widget.Clickable),
		depClicks:        make(map[string]*widget.Clickable),
		state:            uiState{themeName: "dark"},
		appliedTheme:   "dark",
	}
	ui.syncMaterialTheme("dark")
	ui.localPathEditor.SingleLine = true
	ui.googleJSONEditor.SingleLine = false
	ui.customClientID.SingleLine = true
	ui.customSecret.SingleLine = true
	ui.customSecret.Mask = '*'
	ui.syncMode.Value = string(engine.ModeSmart)
	ui.streamCount.Value = "4"
	ui.autoSubfolder.Value = true
	ui.mainList.Axis = layout.Vertical
	ui.previewList.Axis = layout.Vertical
	ui.browserList.Axis = layout.Vertical

	window := new(gio.Window)
	window.Option(
		gio.Title("One2Drive"),
		gio.Size(unit.Dp(1240), unit.Dp(820)),
		gio.MinSize(unit.Dp(920), unit.Dp(620)),
	)
	ui.window = window

	windowDone := make(chan struct{})
	go func() {
		window.Run(ui.loop)
		close(windowDone)
	}()
	go ui.refreshStatus()
	go ui.poll(ctx)

	cleanup := func() {
		cancel()
		window.Perform(system.ActionClose)
		<-windowDone
		_ = backend.WaitLocal()
	}
	return cleanup, nil
}

func (u *windowUI) loop() {
	for {
		event := u.window.Event()
		if hwnd, ok := extractNativeHWND(event); ok && hwnd != 0 && hwnd != u.hwnd {
			u.hwnd = hwnd
			applyNativeChromeAsync(hwnd, u.appliedTheme != "light")
		}
		switch ev := event.(type) {
		case gio.DestroyEvent:
			return
		case gio.FrameEvent:
			gtx := gio.NewContext(&u.ops, ev)
			u.draw(gtx)
			ev.Frame(gtx.Ops)
		}
	}
}

func (u *windowUI) clickable(m map[string]*widget.Clickable, key string) *widget.Clickable {
	u.clickMu.Lock()
	defer u.clickMu.Unlock()
	if c, ok := m[key]; ok {
		return c
	}
	c := new(widget.Clickable)
	m[key] = c
	return c
}

// --- Actions ---

func (u *windowUI) setPage(p int) {
	u.setState(func(s *uiState) { s.page = p })
}

func (u *windowUI) doToggleTheme() {
	if u.pal.dark {
		u.doSetTheme("light")
	} else {
		u.doSetTheme("dark")
	}
}

func (u *windowUI) doSetTheme(themeName string) {
	if themeName != "light" {
		themeName = "dark"
	}
	u.setState(func(s *uiState) {
		s.themeName = themeName
	})
	auto := u.autoSubfolder.Value
	transfers := 4
	switch u.streamCount.Value {
	case "2":
		transfers = 2
	case "6":
		transfers = 6
	}
	prefs := engine.Preferences{
		Theme:            themeName,
		DefaultMode:      u.syncMode.Value,
		DefaultTransfers: transfers,
		AutoSubfolder:    &auto,
	}
	go func() {
		_ = u.doJSON(http.MethodPost, "/api/settings", prefs, nil)
	}()
}

func (u *windowUI) doInstallEngine() {
	u.doInstallDependency("rclone")
}

func (u *windowUI) doInstallDependency(id string) {
	if id == "" {
		id = "rclone"
	}
	u.runTask("Baixando e instalando dependência oficial ("+id+")...", func() error {
		var resp struct {
			Dependencies []engine.DependencyStatus `json:"dependencies"`
			Engine       engine.EngineStatus       `json:"engine"`
		}
		if err := u.doJSON(http.MethodPost, "/api/deps/install", map[string]string{"id": id}, &resp); err != nil {
			return err
		}
		u.setState(func(s *uiState) {
			s.engineStatus = resp.Engine
			if resp.Dependencies != nil {
				s.dependencies = resp.Dependencies
			}
			s.message = "Dependência instalada com sucesso!"
			s.messageIsError = false
		})
		return u.refreshStatus()
	})
}

func (u *windowUI) doConnect(provider string) {
	body := map[string]string{
		"provider":     provider,
		"clientId":     strings.TrimSpace(u.customClientID.Text()),
		"clientSecret": strings.TrimSpace(u.customSecret.Text()),
	}
	u.setState(func(s *uiState) {
		s.connecting = true
		s.message = "Abrindo navegador para login..."
		s.messageIsError = false
	})
	go func() {
		var acc engine.Account
		err := u.doJSON(http.MethodPost, "/api/accounts/connect", body, &acc)
		_ = u.refreshStatus()
		u.setState(func(s *uiState) {
			s.connecting = false
			if err != nil {
				s.message = err.Error()
				s.messageIsError = true
			} else {
				s.message = fmt.Sprintf("Conta conectada: %s (%s)", cleanAccountLabel(acc), providerLabel(acc.Provider))
				s.messageIsError = false
				u.customSecret.SetText("")
			}
		})
	}()
}

func (u *windowUI) doCancelConnect() {
	go func() {
		_ = u.doJSON(http.MethodPost, "/api/accounts/cancel-connect", map[string]any{}, nil)
	}()
}

func (u *windowUI) doAddLocal(label, rawPath string) {
	rawPath = strings.TrimSpace(rawPath)
	if rawPath == "" {
		u.setState(func(s *uiState) {
			s.message = "Informe o caminho da pasta ou unidade virtual."
			s.messageIsError = true
		})
		return
	}
	u.runTask("Adicionando pasta/unidade virtual...", func() error {
		var acc engine.Account
		if err := u.doJSON(http.MethodPost, "/api/accounts/add-local", map[string]string{
			"label": label,
			"path":  rawPath,
		}, &acc); err != nil {
			return err
		}
		u.localPathEditor.SetText("")
		u.setState(func(s *uiState) {
			s.message = fmt.Sprintf("Pasta adicionada: %s (%s)", acc.Email, acc.LocalPath)
			s.messageIsError = false
		})
		return u.refreshStatus()
	})
}

func (u *windowUI) doSaveGoogleJSON() {
	raw := u.googleJSONEditor.Text()
	u.runTask("Salvando credenciais do Google...", func() error {
		var resp struct {
			Saved           bool   `json:"saved"`
			ClientID        string `json:"clientId"`
			ClientIDPreview string `json:"clientIdPreview"`
		}
		if err := u.doJSON(http.MethodPost, "/api/accounts/google-creds", map[string]string{"json": raw}, &resp); err != nil {
			return err
		}
		u.googleJSONEditor.SetText("")
		u.setState(func(s *uiState) {
			s.hasGoogleCreds = resp.Saved
			s.googleClientPreview = resp.ClientIDPreview
			if resp.Saved {
				s.message = "Credencial Google salva! Clique em '+ Conectar Google'."
			} else {
				s.message = "Credencial Google removida."
			}
			s.messageIsError = false
		})
		return u.refreshStatus()
	})
}

func (u *windowUI) doPickGoogleJSON() {
	u.runTask("Abrindo seletor de arquivo JSON...", func() error {
		var resp struct {
			Cancelled       bool   `json:"cancelled"`
			Saved           bool   `json:"saved"`
			ClientIDPreview string `json:"clientIdPreview"`
		}
		if err := u.doJSON(http.MethodPost, "/api/accounts/google-creds-pick", map[string]any{}, &resp); err != nil {
			return err
		}
		if resp.Cancelled {
			u.setState(func(s *uiState) {
				s.message = ""
				s.messageIsError = false
			})
			return nil
		}
		u.setState(func(s *uiState) {
			s.hasGoogleCreds = resp.Saved
			s.googleClientPreview = resp.ClientIDPreview
			s.message = "JSON importado! Clique em '+ Conectar Google'."
			s.messageIsError = false
		})
		return u.refreshStatus()
	})
}

func (u *windowUI) doClearGoogleJSON() {
	u.runTask("Removendo credencial Google salva...", func() error {
		if err := u.doJSON(http.MethodPost, "/api/accounts/google-creds", map[string]string{"json": ""}, nil); err != nil {
			return err
		}
		u.setState(func(s *uiState) {
			s.hasGoogleCreds = false
			s.googleClientPreview = ""
			s.message = "Credencial Google removida."
			s.messageIsError = false
		})
		return u.refreshStatus()
	})
}

func (u *windowUI) doPickFolder() {
	u.runTask("Abrindo seletor de pasta...", func() error {
		var resp struct {
			Cancelled bool   `json:"cancelled"`
			Path      string `json:"path"`
		}
		if err := u.doJSON(http.MethodPost, "/api/accounts/pick-folder", map[string]any{}, &resp); err != nil {
			return err
		}
		if !resp.Cancelled && resp.Path != "" {
			u.localPathEditor.SetText(resp.Path)
			u.setState(func(s *uiState) {
				s.message = "Pasta selecionada. Clique em 'Adicionar'."
				s.messageIsError = false
			})
		} else {
			u.setState(func(s *uiState) { s.message = "" })
		}
		return nil
	})
}

func (u *windowUI) openURL(address string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", address)
	case "linux":
		cmd = exec.Command("xdg-open", address)
	default:
		u.setState(func(s *uiState) {
			s.message = "Abra manualmente: " + address
			s.messageIsError = false
		})
		return
	}
	if err := cmd.Start(); err != nil {
		u.setState(func(s *uiState) {
			s.message = "Não foi possível abrir o endereço: " + err.Error()
			s.messageIsError = true
		})
		return
	}
	_ = cmd.Process.Release()
}

func (u *windowUI) doRefreshQuota(id string) {
	u.runTask("Atualizando espaço disponível...", func() error {
		if err := u.doJSON(http.MethodPost, "/api/accounts/quota", map[string]string{"id": id}, nil); err != nil {
			return err
		}
		return u.refreshStatus()
	})
}

func (u *windowUI) doRemoveAccount(id string) {
	u.runTask("Removendo conta...", func() error {
		if err := u.doJSON(http.MethodPost, "/api/accounts/remove", map[string]string{"id": id}, nil); err != nil {
			return err
		}
		u.setState(func(s *uiState) {
			s.hasPreview = false
			s.browserOpen = false
		})
		return u.refreshStatus()
	})
}

func (u *windowUI) doSwapDirection() {
	srcAcc := u.sourceAccount.Value
	dstAcc := u.destAccount.Value
	u.sourceAccount.Value = dstAcc
	u.destAccount.Value = srcAcc
	u.setState(func(s *uiState) {
		s.sourcePath, s.destPath = s.destPath, s.sourcePath
		s.hasPreview = false
		s.browserOpen = false
		s.message = "Direção invertida."
		s.messageIsError = false
	})
}

func (u *windowUI) openFolderBrowser(side string) {
	st := u.snapshot()
	startPath := st.sourcePath
	if side == "dest" {
		startPath = st.destPath
	}
	u.setState(func(s *uiState) {
		s.browserOpen = true
		s.browserFor = side
		s.browserPath = startPath
		s.browserError = ""
	})
	u.loadBrowserPath(startPath)
}

func (u *windowUI) loadBrowserPath(rel string) {
	st := u.snapshot()
	accID := u.sourceAccount.Value
	if st.browserFor == "dest" {
		accID = u.destAccount.Value
	}
	u.setState(func(s *uiState) {
		s.browserPath = rel
		s.browserLoading = true
		s.browserError = ""
	})
	go func() {
		var resp folderResponse
		err := u.doJSON(http.MethodPost, "/api/folders", map[string]string{
			"accountId": accID,
			"path":      rel,
		}, &resp)
		u.setState(func(s *uiState) {
			s.browserLoading = false
			if err != nil {
				s.browserError = err.Error()
				s.browserFolders = nil
			} else {
				s.browserFolders = resp.Folders
			}
		})
	}()
}

func (u *windowUI) applyBrowserPath() {
	u.setState(func(s *uiState) {
		if s.browserFor == "dest" {
			s.destPath = s.browserPath
		} else {
			s.sourcePath = s.browserPath
		}
		s.browserOpen = false
		s.hasPreview = false
	})
}

func (u *windowUI) currentMigrateRequest() engine.MigrateRequest {
	st := u.snapshot()
	transfers := 4
	switch u.streamCount.Value {
	case "2":
		transfers = 2
	case "6":
		transfers = 6
	}
	return engine.MigrateRequest{
		SourceAccount:      u.sourceAccount.Value,
		DestinationAccount: u.destAccount.Value,
		SourcePath:         st.sourcePath,
		DestinationPath:    st.destPath,
		Mode:               u.syncMode.Value,
		Transfers:          transfers,
		AutoSubfolder:      u.autoSubfolder.Value,
	}
}

func (u *windowUI) doPreview() {
	req := u.currentMigrateRequest()
	u.setState(func(s *uiState) {
		s.busy = true
		s.previewRunning = true
		s.hasPreview = false
		s.previewProgress = engine.PreviewProgress{Active: true, StartedAt: time.Now().UTC()}
		s.busyStartedAt = time.Now()
		s.message = "Analisando arquivos (prévia incremental sem copiar)..."
		s.messageIsError = false
	})
	go func() {
		var prev engine.PreviewResult
		err := u.doJSON(http.MethodPost, "/api/preview", req, &prev)
		u.setState(func(s *uiState) {
			s.busy = false
			s.previewRunning = false
			s.previewProgress = engine.PreviewProgress{}
			if err != nil {
				if strings.Contains(strings.ToLower(err.Error()), "analise cancelada") {
					s.message = "Análise cancelada."
					s.messageIsError = false
				} else {
					s.message = err.Error()
					s.messageIsError = true
				}
				return
			}
			s.preview = prev
			s.hasPreview = true
			s.message = ""
			s.messageIsError = false
		})
	}()
}

func (u *windowUI) doCancelPreview() {
	go func() {
		_ = u.doJSON(http.MethodPost, "/api/preview/cancel", map[string]any{}, nil)
	}()
}

func (u *windowUI) doStartMigrate() {
	req := u.currentMigrateRequest()
	u.runTask("Iniciando migração em streaming...", func() error {
		if err := u.doJSON(http.MethodPost, "/api/migrate/start", req, nil); err != nil {
			return err
		}
		return u.refreshStatus()
	})
}

func (u *windowUI) doPauseMigrate() {
	go func() {
		if err := u.doJSON(http.MethodPost, "/api/migrate/pause", map[string]any{}, nil); err != nil {
			u.setState(func(s *uiState) {
				s.message = err.Error()
				s.messageIsError = true
			})
			return
		}
		_ = u.refreshStatus()
	}()
}

func (u *windowUI) doResumeMigrate() {
	go func() {
		if err := u.doJSON(http.MethodPost, "/api/migrate/resume", map[string]any{}, nil); err != nil {
			u.setState(func(s *uiState) {
				s.message = err.Error()
				s.messageIsError = true
			})
			return
		}
		_ = u.refreshStatus()
	}()
}

func (u *windowUI) doStopMigrate() {
	go func() {
		if err := u.doJSON(http.MethodPost, "/api/migrate/stop", map[string]any{}, nil); err != nil {
			u.setState(func(s *uiState) {
				s.message = err.Error()
				s.messageIsError = true
			})
			return
		}
		_ = u.refreshStatus()
	}()
}

func (u *windowUI) doClearHistory() {
	u.runTask("Limpando histórico de migrações...", func() error {
		if err := u.doJSON(http.MethodPost, "/api/history/clear", map[string]any{}, nil); err != nil {
			return err
		}
		u.setState(func(s *uiState) {
			s.clearHistArmed = false
			s.historyFilter = 0
			s.message = "Histórico limpo com sucesso."
			s.messageIsError = false
		})
		return u.refreshStatus()
	})
}

// --- Networking & Polling ---

func (u *windowUI) runTask(label string, fn func() error) {
	u.setState(func(s *uiState) {
		s.busy = true
		s.busyStartedAt = time.Now()
		s.message = label
		s.messageIsError = false
	})
	go func() {
		err := fn()
		u.setState(func(s *uiState) {
			s.busy = false
			if err != nil {
				s.message = err.Error()
				s.messageIsError = true
			} else if s.message == label {
				s.message = ""
			}
		})
	}()
}

func (u *windowUI) doJSON(method, endpoint string, body, dst any) error {
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(encoded)
	}
	req, err := http.NewRequest(method, u.base+endpoint, reader)
	if err != nil {
		return err
	}
	req.Header.Set("X-One2Drive-Token", u.token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := u.api.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var problem struct {
			Error string `json:"error"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&problem)
		if problem.Error != "" {
			return errors.New(problem.Error)
		}
		return fmt.Errorf("erro interno (HTTP %d)", resp.StatusCode)
	}
	if dst == nil {
		return nil
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 32<<20)).Decode(dst)
}

func (u *windowUI) refreshStatus() error {
	var res statusResponse
	if err := u.doJSON(http.MethodGet, "/api/status", nil, &res); err != nil {
		return err
	}
	u.setState(func(s *uiState) {
		s.engineStatus = res.Engine
		s.dependencies = res.Dependencies
		s.accounts = res.Accounts
		s.detectedDrives = res.DetectedDrives
		s.hasGoogleCreds = res.HasGoogleCreds
		s.googleClientPreview = res.GoogleClientPreview
		s.preferences = res.Preferences
		s.job = res.Job
		s.previewProgress = res.PreviewProgress
		s.connecting = res.Connecting
		s.history = res.History

		if !s.prefsLoaded {
			s.prefsLoaded = true
			if res.Preferences.Theme == "light" || res.Preferences.Theme == "dark" {
				s.themeName = res.Preferences.Theme
			}
			if res.Preferences.DefaultMode == string(engine.ModeNewOnly) || res.Preferences.DefaultMode == string(engine.ModeSmart) {
				u.syncMode.Value = res.Preferences.DefaultMode
			}
			if res.Preferences.DefaultTransfers == 2 || res.Preferences.DefaultTransfers == 4 || res.Preferences.DefaultTransfers == 6 {
				u.streamCount.Value = fmt.Sprintf("%d", res.Preferences.DefaultTransfers)
			}
			if res.Preferences.AutoSubfolder != nil {
				u.autoSubfolder.Value = *res.Preferences.AutoSubfolder
			}
		}

		if len(res.Accounts) >= 2 && (!s.defaultSelected || !hasAccount(res.Accounts, u.sourceAccount.Value) || !hasAccount(res.Accounts, u.destAccount.Value)) {
			u.sourceAccount.Value = res.Accounts[0].ID
			u.destAccount.Value = res.Accounts[1].ID
			for _, a := range res.Accounts {
				if a.Provider != res.Accounts[0].Provider {
					u.destAccount.Value = a.ID
					break
				}
			}
			s.defaultSelected = true
		}
	})
	return nil
}

func (u *windowUI) poll(ctx context.Context) {
	timer := time.NewTimer(1 * time.Second)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			st := u.snapshot()
			_ = u.refreshStatus()
			next := 3 * time.Second
			if st.job.State == "running" || (st.job.State == "paused" && st.job.CanResume) || st.connecting || st.busy || st.previewRunning || st.previewProgress.Active {
				next = 1 * time.Second
			}
			timer.Reset(next)
		}
	}
}

func (u *windowUI) snapshot() uiState {
	u.stateMu.Lock()
	defer u.stateMu.Unlock()
	return u.state
}

func (u *windowUI) setState(fn func(*uiState)) {
	u.stateMu.Lock()
	fn(&u.state)
	u.stateMu.Unlock()
	if u.window != nil {
		u.window.Invalidate()
	}
}

func findAccount(accounts []engine.Account, id string) (engine.Account, bool) {
	for _, a := range accounts {
		if a.ID == id {
			return a, true
		}
	}
	return engine.Account{}, false
}

func hasAccount(accounts []engine.Account, id string) bool {
	_, ok := findAccount(accounts, id)
	return ok
}

func providerLabel(provider string) string {
	switch provider {
	case engine.ProviderGoogle:
		return "Google Drive"
	case engine.ProviderMicrosoft:
		return "OneDrive"
	case engine.ProviderLocal:
		return "Drive Virtual / PC"
	default:
		return provider
	}
}

func formatBytes(v int64) string {
	if v < 0 {
		v = 0
	}
	if v < 1024 {
		return fmt.Sprintf("%d B", v)
	}
	val := float64(v)
	for _, u := range []string{"KiB", "MiB", "GiB", "TiB"} {
		val /= 1024
		if val < 1024 || u == "TiB" {
			return fmt.Sprintf("%.1f %s", val, u)
		}
	}
	return fmt.Sprintf("%d B", v)
}

func formatDuration(seconds int64) string {
	if seconds < 60 {
		return fmt.Sprintf("%ds", seconds)
	}
	if seconds < 3600 {
		return fmt.Sprintf("%dm%02ds", seconds/60, seconds%60)
	}
	return fmt.Sprintf("%dh%02dm", seconds/3600, (seconds%3600)/60)
}
