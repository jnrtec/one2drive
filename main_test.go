package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestRun(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
		code int
	}{
		{name: "version", args: []string{"-version"}, want: "One2Drive " + version},
		{name: "default", want: "A janela nativa inicia ao abrir o executavel sem argumentos."},
		{name: "help", args: []string{"-help"}, want: "-install-deps"},
		{name: "invalid", args: []string{"--unknown"}, want: "flag provided but not defined", code: 2},
		{name: "unexpected argument", args: []string{"file"}, want: "Argumentos nao reconhecidos.", code: 2},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var output bytes.Buffer
			if code := run(test.args, &output); code != test.code {
				t.Fatalf("exit code = %d, want %d", code, test.code)
			}
			if !strings.Contains(output.String(), test.want) {
				t.Fatalf("output = %q, want %q", output.String(), test.want)
			}
		})
	}
}
