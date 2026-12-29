//go:build !windows

package app

import (
	"context"
	"errors"
)

func pickJSONFile(context.Context) (string, error) {
	return "", errors.New("seletor grafico de arquivo indisponivel neste sistema; cole o JSON manualmente")
}

func pickFolder(context.Context) (string, error) {
	return "", errors.New("seletor grafico de pasta indisponivel neste sistema; digite o caminho manualmente")
}
