package engine

import "time"

// SyncMode controls how existing destination files are handled.
type SyncMode string

const (
	// ModeSmart skips identical files, copies new ones, and updates only when source is newer.
	ModeSmart SyncMode = "smart"
	// ModeNewOnly skips any file that already exists on destination.
	ModeNewOnly SyncMode = "new-only"
)

const (
	ProviderGoogle    = "google"
	ProviderMicrosoft = "microsoft"
	ProviderLocal     = "local"
)

// EngineStatus reports whether the underlying streaming engine binary is available.
type EngineStatus struct {
	Available  bool   `json:"available"`
	Version    string `json:"version"`
	BinaryPath string `json:"binaryPath"`
	ConfigPath string `json:"configPath"`
	DataDir    string `json:"dataDir,omitempty"`
}

// DependencyStatus describes an external runtime dependency and its install state.
type DependencyStatus struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Required    bool   `json:"required"`
	Installed   bool   `json:"installed"`
	CanInstall  bool   `json:"canInstall"`
	Version     string `json:"version,omitempty"`
	Path        string `json:"path,omitempty"`
	ActionLabel string `json:"actionLabel,omitempty"`
	ActionURL   string `json:"actionUrl,omitempty"`
	Hint        string `json:"hint,omitempty"`
}

// Quota holds storage space metrics returned by a cloud provider.
type Quota struct {
	Total int64 `json:"total"`
	Used  int64 `json:"used"`
	Free  int64 `json:"free"`
	Known bool  `json:"known"`
}

// Account represents a connected Google Drive, OneDrive, or local/virtual drive account.
type Account struct {
	ID        string    `json:"id"`
	Provider  string    `json:"provider"`
	Email     string    `json:"email"`
	Name      string    `json:"name"`
	LocalPath string    `json:"localPath,omitempty"`
	Quota     Quota     `json:"quota"`
	AddedAt   time.Time `json:"addedAt"`
}

// DetectedDrive represents a locally mounted cloud drive or folder detected automatically.
type DetectedDrive struct {
	Label string `json:"label"`
	Path  string `json:"path"`
	Kind  string `json:"kind"` // "google-virtual", "onedrive-local", "local"
}

// Folder represents a cloud directory inside a remote path.
type Folder struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// MigrateRequest defines a preview or copy operation.
type MigrateRequest struct {
	SourceAccount      string `json:"sourceAccount"`
	DestinationAccount string `json:"destinationAccount"`
	SourcePath         string `json:"sourcePath"`
	DestinationPath    string `json:"destinationPath"`
	Mode               string `json:"mode"`
	Transfers          int    `json:"transfers"`
	AutoSubfolder      bool   `json:"autoSubfolder,omitempty"`
}

// PreviewItem describes one file scheduled to be copied.
type PreviewItem struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
}

// PreviewResult summarizes a dry-run migration analysis.
type PreviewResult struct {
	ID                 string        `json:"id"`
	SourceAccount      string        `json:"sourceAccount"`
	DestinationAccount string        `json:"destinationAccount"`
	SourcePath         string        `json:"sourcePath"`
	DestinationPath    string        `json:"destinationPath"`
	Mode               string        `json:"mode"`
	Transfers          int           `json:"transfers"`
	TotalBytes         int64         `json:"totalBytes"`
	Checked            int           `json:"checked"`
	Errors             int           `json:"errors"`
	DestFreeBytes      int64         `json:"destFreeBytes"`
	DestQuotaKnown     bool          `json:"destQuotaKnown"`
	InsufficientSpace  bool          `json:"insufficientSpace"`
	Items              []PreviewItem `json:"items"`
	Truncated          bool          `json:"truncated"`
}

// PreviewProgress reports live incremental dry-run scanning metrics.
type PreviewProgress struct {
	Active     bool      `json:"active"`
	Checked    int       `json:"checked"`
	Transfers  int       `json:"transfers"`
	TotalBytes int64     `json:"totalBytes"`
	ElapsedSec float64   `json:"elapsedSec"`
	Current    string    `json:"current,omitempty"`
	StartedAt  time.Time `json:"startedAt,omitempty"`
}

// ActiveTransfer represents a file currently streaming in memory.
type ActiveTransfer struct {
	Name       string  `json:"name"`
	Bytes      int64   `json:"bytes"`
	Size       int64   `json:"size"`
	Percentage int     `json:"percentage"`
	Speed      float64 `json:"speed"`
	ETA        *int64  `json:"eta,omitempty"`
}

// JobProgress represents the live or final state of a migration job.
type JobProgress struct {
	ID                 string           `json:"id"`
	State              string           `json:"state"`
	SourceAccount      string           `json:"sourceAccount"`
	DestinationAccount string           `json:"destinationAccount"`
	SourcePath         string           `json:"sourcePath"`
	DestinationPath    string           `json:"destinationPath"`
	Mode               string           `json:"mode"`
	Bytes              int64            `json:"bytes"`
	TotalBytes         int64            `json:"totalBytes"`
	Transfers          int              `json:"transfers"`
	TotalTransfers     int              `json:"totalTransfers"`
	Checks             int              `json:"checks"`
	Errors             int              `json:"errors"`
	Speed              float64          `json:"speed"`
	ETA                *int64           `json:"eta,omitempty"`
	ElapsedSec         float64          `json:"elapsedSec"`
	Active             []ActiveTransfer `json:"active"`
	LastError          string           `json:"lastError,omitempty"`
	CanResume          bool             `json:"canResume,omitempty"`
	StartedAt          time.Time        `json:"startedAt"`
	FinishedAt         *time.Time       `json:"finishedAt,omitempty"`
}

// HistoryRecord stores a completed, paused, or failed migration run.
type HistoryRecord struct {
	ID                 string    `json:"id"`
	SourceAccount      string    `json:"sourceAccount"`
	SourceLabel        string    `json:"sourceLabel"`
	DestinationAccount string    `json:"destinationAccount"`
	DestinationLabel   string    `json:"destinationLabel"`
	SourcePath         string    `json:"sourcePath"`
	DestinationPath    string    `json:"destinationPath"`
	Mode               string    `json:"mode"`
	State              string    `json:"state"`
	CopiedFiles        int       `json:"copiedFiles"`
	SkippedChecks      int       `json:"skippedChecks"`
	BytesCopied        int64     `json:"bytesCopied"`
	Errors             int       `json:"errors"`
	LastError          string    `json:"lastError,omitempty"`
	StartedAt          time.Time `json:"startedAt"`
	FinishedAt         time.Time `json:"finishedAt"`
}

// Preferences stores user UI and default migration settings.
type Preferences struct {
	Theme            string `json:"theme,omitempty"` // "dark" | "light"
	DefaultMode      string `json:"defaultMode,omitempty"`
	DefaultTransfers int    `json:"defaultTransfers,omitempty"`
	AutoSubfolder    *bool  `json:"autoSubfolder,omitempty"`
}

// AppState holds local account metadata, preferences, optional saved Google OAuth client, and migration history.
type AppState struct {
	Accounts           map[string]Account `json:"accounts"`
	History            []HistoryRecord    `json:"history"`
	Preferences        Preferences        `json:"preferences,omitempty"`
	GoogleClientID     string             `json:"googleClientId,omitempty"`
	GoogleClientSecret string             `json:"googleClientSecret,omitempty"`
}
