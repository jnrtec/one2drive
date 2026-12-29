package engine

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const maxHistoryRecords = 100

func loadState(statePath string) (AppState, error) {
	state := AppState{
		Accounts: make(map[string]Account),
		History:  make([]HistoryRecord, 0),
	}
	data, err := os.ReadFile(statePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return state, nil
		}
		return state, fmt.Errorf("ler estado local: %w", err)
	}
	if len(data) == 0 {
		return state, nil
	}
	if err := json.Unmarshal(data, &state); err != nil {
		return AppState{
			Accounts: make(map[string]Account),
			History:  make([]HistoryRecord, 0),
		}, nil
	}
	if state.Accounts == nil {
		state.Accounts = make(map[string]Account)
	}
	if state.History == nil {
		state.History = make([]HistoryRecord, 0)
	}
	return state, nil
}

func saveState(statePath string, state AppState) error {
	if state.Accounts == nil {
		state.Accounts = make(map[string]Account)
	}
	if len(state.History) > maxHistoryRecords {
		state.History = state.History[:maxHistoryRecords]
	}
	encoded, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return fmt.Errorf("serializar estado local: %w", err)
	}
	dir := filepath.Dir(statePath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("criar pasta de configuracao: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".one2drive-state-*")
	if err != nil {
		return fmt.Errorf("criar estado temporario: %w", err)
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)

	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("proteger estado local: %w", err)
	}
	if _, err := tmp.Write(encoded); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("gravar estado local: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sincronizar estado local: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("fechar estado local: %w", err)
	}
	if err := os.Rename(tmpPath, statePath); err != nil {
		return fmt.Errorf("substituir estado local: %w", err)
	}
	return nil
}
