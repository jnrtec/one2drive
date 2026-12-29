package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"

	gio "gioui.org/app"

	"one2drive/internal/app"
	"one2drive/internal/desktop"
	"one2drive/internal/engine"
)

var version = "1.0.0"

func run(args []string, output io.Writer) int {
	flags := flag.NewFlagSet("one2drive", flag.ContinueOnError)
	flags.SetOutput(output)
	showVersion := flags.Bool("version", false, "exibe a versao")
	installDeps := flags.Bool("install-deps", false, "baixa e instala dependencias obrigatorias (rclone)")
	importGoogleJSON := flags.String("import-google-json", "", "importa credenciais OAuth do Google Cloud (.json)")
	exportIcon := flags.String("export-icon", "", "exporta o icone oficial (.ico) para o caminho informado")
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 {
		fmt.Fprintln(output, "Argumentos nao reconhecidos.")
		return 2
	}
	if *exportIcon != "" {
		if err := desktop.WriteICOFile(*exportIcon); err != nil {
			fmt.Fprintln(output, "Falha ao exportar icone:", err)
			return 1
		}
		fmt.Fprintln(output, "Icone exportado:", *exportIcon)
		return 0
	}
	if *importGoogleJSON != "" {
		dataDir, err := app.DefaultDataDir()
		if err != nil {
			fmt.Fprintln(output, "Nao foi possivel encontrar a pasta de configuracao:", err)
			return 1
		}
		preview, err := engine.New(dataDir).ImportGoogleCredentialsFromFile(*importGoogleJSON)
		if err != nil {
			fmt.Fprintln(output, "Falha ao importar JSON Google:", err)
			return 1
		}
		fmt.Fprintln(output, "Credencial Google salva: "+preview)
		return 0
	}
	if *installDeps {
		dataDir, err := app.DefaultDataDir()
		if err != nil {
			fmt.Fprintln(output, "Nao foi possivel encontrar a pasta de configuracao:", err)
			return 1
		}
		fmt.Fprintln(output, "Verificando e instalando dependencias...")
		deps, err := engine.New(dataDir).InstallDependency(context.Background(), "rclone")
		for _, d := range deps {
			status := "ausente"
			if d.Installed {
				status = "ok"
				if d.Version != "" {
					status = d.Version
				}
			}
			fmt.Fprintf(output, "- %s: %s\n", d.Name, status)
		}
		if err != nil {
			fmt.Fprintln(output, "Falha ao instalar dependencias:", err)
			return 1
		}
		return 0
	}
	if *showVersion {
		fmt.Fprintln(output, "One2Drive "+version)
		return 0
	}
	fmt.Fprintln(output, "One2Drive "+version)
	fmt.Fprintln(output, "A janela nativa inicia ao abrir o executavel sem argumentos.")
	return 0
}

func main() {
	if len(os.Args) > 1 {
		os.Exit(run(os.Args[1:], os.Stdout))
	}
	dataDir, err := app.DefaultDataDir()
	if err != nil {
		fmt.Fprintln(os.Stderr, "Nao foi possivel encontrar a pasta de configuracao:", err)
		os.Exit(1)
	}
	cleanup, err := desktop.Start(dataDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Nao foi possivel abrir a janela:", err)
		os.Exit(1)
	}
	gio.Main()
	cleanup()
}
