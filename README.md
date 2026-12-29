# One2Drive

Aplicativo desktop nativo para migração bidirecional em streaming entre **OneDrive** e **Google Drive** (e pastas/drives virtuais locais) — sem encher o disco, com pausa real em memória e proteção total dos arquivos originais.

> Os arquivos **nunca** são apagados na origem nem no destino. Tudo é copiado em streaming direto em memória RAM via `rclone`.

---

## Principais recursos

| Recurso | Como ajuda você |
| --- | --- |
| **Streaming puro em RAM** | Buffer de `16M` em memória com 2, 4 ou 6 streams paralelos. Sem arquivos temporários gigantes no disco. |
| **Originais sempre intactos** | Usa exclusivamente operação de cópia incremental (`--update` ou `--ignore-existing`), nunca move ou apaga. |
| **Pausa e retomada real** | **Pausar** congela o processo vivo em RAM (`NtSuspendProcess` no Windows / `SIGSTOP` no Linux). **Retomar migração** continua do ponto exato sem re-varrer milhares de arquivos. |
| **Subpasta automática + anti-loop** | Salva em `onedrive_migracao`, `gdrive_migracao` ou `pc_migracao` e ignora automaticamente a subpasta inversa quando a origem é a raiz. |
| **Prévia dinâmica com cancelamento** | Barra animada, ponto pulsante, cronômetro, contadores ao vivo (`Verificados`, `A copiar`, `Volume pendente`) e botão **Cancelar análise**. |
| **Identidade visual completa** | Logotipos vetoriais oficiais, ícones monocromáticos, 5 telas (**Visão Geral**, **Migrar**, **Contas**, **Histórico**, **Configurações**) e tema **Escuro / Claro** sincronizado com o Windows. |
| **Retomada pelo Histórico** | Filtre por `Todas`, `Concluídas`, `Pausadas` ou `Falhas` e retome em 1 clique. |

---

## Download e instalação rápida

Baixe a versão mais recente na página de **Releases** do repositório no GitHub. Cada release inclui `SHA256SUMS.txt` para verificação de integridade.

### Windows x64

1. Baixe `One2Drive-<versão>-windows-x64.zip` e extraia em uma pasta.
2. Execute `One2Drive.exe` diretamente (o ícone oficial acompanha o pacote como `One2Drive.ico`).

### Linux x64

1. Baixe e extraia o pacote:

```sh
tar -xzf One2Drive-<versão>-linux-x64.tar.gz
chmod +x one2drive
./one2drive
```

2. Certifique-se de ter as bibliotecas gráficas de execução do Wayland ou X11 (e Vulkan/OpenGL) instaladas no sistema.

> O pacote inclui `one2drive.desktop` como modelo de atalho para o menu de aplicativos (`~/.local/share/applications/`).

---

## Como usar em 4 passos simples

### Passo 1 — Instalar dependências automaticamente (`rclone`)

O One2Drive verifica automaticamente as dependências ao abrir (em qualquer tela e em **Configurações → Dependências & Motor**):

- Se o motor `rclone` já estiver instalado, aparece o selo verde com a versão (ex.: `rclone v1.76.1`).
- Se faltar alguma dependência obrigatória, um aviso aparece no topo da janela com o botão **Instalar dependências** — basta 1 clique para baixar e validar o `rclone` oficial na pasta de dados do app.
- Em **Configurações → Dependências & Motor**, você também confere o status do navegador OAuth (`xdg-open` no Linux) e do **Google Drive para computador** (opcional), com botões para **Verificar**, **Instalar faltantes** ou **Atualizar**.
- Pelo terminal, também é possível rodar `One2Drive -install-deps`.

### Passo 2 — Conectar o OneDrive

Vá na aba **Contas** e escolha uma das opções no card **Microsoft OneDrive**:

- **Conectar OneDrive (recomendado):** abre o navegador oficial da Microsoft para login em 1 clique, sem criar Client ID.
- **OneDrive Local (alternativa):** se o OneDrive já estiver sincronizado no Windows, o app detecta a pasta automaticamente. Basta clicar em **Adicionar**.

### Passo 3 — Conectar o Google Drive

No card **Google Drive** da aba **Contas**, escolha o modo mais prático:

- **Drive Virtual (Zero ID — mais rápido para começar):**
  1. Instale o Google Drive para computador em modo **"Transmitir arquivos"** (cria uma unidade virtual, como `G:\Meu Drive`, sem ocupar o SSD).
  2. Selecione a aba **Drive Virtual (Zero ID)** e clique em **Adicionar** (ou em **Procurar...**).
- **Nuvem Direta (JSON próprio — 100% nuvem, sem Erro 403):**
  1. Abra o [Google Cloud Console](https://console.cloud.google.com/apis/credentials), ative a **Google Drive API** e crie uma credencial **OAuth Client ID** do tipo **App para computador (Desktop)**.
  2. Baixe o arquivo `client_secret_*.json`.
  3. No One2Drive, clique em **Selecionar .json** (fica salvo localmente para sempre) e depois em **Conectar Google**.

> **Por que o modo Nuvem Direta pede JSON?** O cliente OAuth público compartilhado do `rclone` costuma atingir limite de taxa do Google (`Erro 403: rate_limit_exceeded`). Usando seu próprio `.json` uma única vez ou o Drive Virtual, esse limite desaparece.

### Passo 4 — Analisar e migrar

1. Vá na aba **Migrar**.
2. Confira o banner de direção (`Origem ──► Destino`) e clique em **Inverter** se quiser trocar o sentido.
3. Escolha as contas e, se desejar, uma subpasta específica com **Escolher** (ou clique em **Raiz** para voltar ao topo).
4. Escolha a estratégia:
   - **Incremental inteligente (padrão):** pula arquivos iguais, copia novos e atualiza só os mais recentes.
   - **Somente novos:** pula tudo que já existe no destino.
5. Ajuste o número de **Streams em RAM** (`2`, `4` padrão ou `6`).
6. Clique em **Analisar prévia** para conferir quantos arquivos e quantos bytes faltam (nenhum dado é copiado nessa etapa; dá para acompanhar os contadores ao vivo e cancelar se quiser).
7. Clique em **Iniciar migração**.
   - Use **Pausar** para congelar em memória sem perder o progresso e **Retomar migração** para continuar do ponto exato.
   - Use **Parar** para encerrar de forma limpa e registrar no **Histórico**.

---

## Subpasta automática e proteção anti-loop

Quando a opção **Salvar em subpasta da origem** está ligada (padrão):

| Origem | Pasta criada no destino |
| --- | --- |
| Google Drive | `/gdrive_migracao` |
| OneDrive | `/onedrive_migracao` |
| Pasta local / PC | `/pc_migracao` |

Ao migrar da **raiz**, o One2Drive ignora automaticamente a subpasta da migração inversa (ex.: ao copiar do OneDrive para o Google Drive, ele ignora `/gdrive_migracao/**` dentro do OneDrive). Isso evita cópias circulares duplicadas.

Se você já escolher um destino terminando com essa subpasta (ex.: `/Backups/onedrive_migracao`), o app não duplica o nome.

---

## Segurança e privacidade

- **Sem servidor externo e sem telemetria:** toda a interface desktop conversa apenas com uma API interna em loopback (`127.0.0.1`), protegida por token de sessão aleatório em cada execução.
- **Credenciais ficam só na sua máquina:**
  - Windows: `%APPDATA%\One2Drive\` (`state.json`, `rclone.conf`, `bin\rclone.exe`)
  - Linux: `~/.config/One2Drive/` (`state.json`, `rclone.conf`, `bin/rclone`)
- **Nunca compartilhe** seus arquivos `client_secret_*.json`, `rclone.conf` ou `state.json`. Eles já estão protegidos pelo `.gitignore`.
- **Limpeza segura:** em **Configurações → Histórico de migrações**, você pode limpar o histórico com confirmação em 2 cliques sem apagar contas, credenciais ou preferências.

---

## Compilar do código-fonte

Requer **Go 1.24** ou posterior.

### Windows x64

```powershell
powershell.exe -NoProfile -ExecutionPolicy Bypass -File .\build.ps1
```

O script executa `go test ./...` e gera `dist/One2Drive.exe` e `dist/One2Drive.ico`.

### Linux x64

Instale as dependências de desenvolvimento do [Gio](https://gioui.org/) (exemplo para Ubuntu/Debian):

```sh
sudo apt-get update
sudo apt-get install -y --no-install-recommends \
  gcc pkg-config \
  libwayland-dev libx11-dev libx11-xcb-dev libxkbcommon-x11-dev \
  libgles2-mesa-dev libegl1-mesa-dev libffi-dev libxcursor-dev libvulkan-dev
```

Depois compile e teste:

```sh
go vet ./...
go test -count=1 ./...
CGO_ENABLED=1 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o dist/one2drive .
```

Ou use `./build.sh` para gerar os binários Linux e Windows juntos.

---

## Como publicar uma Release no GitHub

O repositório já inclui dois workflows em `.github/workflows/`:

- **`ci.yml`:** roda `go vet`, `go test -count=1 ./...` e compila **Windows x64** e **Linux x64** a cada `push` ou `pull_request` em `main`/`master`.
- **`release.yml`:** compila, empacota (`One2Drive-<tag>-windows-x64.zip` e `One2Drive-<tag>-linux-x64.tar.gz`), gera `SHA256SUMS.txt` e publica a Release automaticamente no GitHub.

Para criar uma release por tag:

```sh
git tag v1.0.0
git push origin v1.0.0
```

Ou acione manualmente em **Actions → Release → Run workflow**, informando a tag desejada (ex.: `v1.0.0`).

---

## CLI auxiliar

O executável aceita flags utilitárias quando chamado pelo terminal:

| Comando | Função |
| --- | --- |
| `One2Drive -version` | Exibe a versão compilada. |
| `One2Drive -install-deps` | Baixa e instala as dependências obrigatórias (`rclone`). |
| `One2Drive -import-google-json <arquivo.json>` | Importa credenciais OAuth do Google Cloud sem abrir a janela. |
| `One2Drive -export-icon <destino.ico>` | Exporta o ícone oficial `.ico` (256x256 e 32x32). |

---

## Solução de problemas comuns (FAQ)

- **Erro 403 (`rate_limit_exceeded`) ao conectar o Google Drive:** não use login compartilhado; importe seu próprio `client_secret_*.json` (uma única vez) ou use a aba **Drive Virtual (Zero ID)**.
- **`ObjectHandle is Invalid` no OneDrive:** limitação intermitente da Microsoft Graph API em alguns drives `b!...` ou no Cofre Pessoal. O app já ignora `/Personal Vault/**` e `/Cofre Pessoal/**` automaticamente; se persistir na conexão, clique em **Adicionar** no item **OneDrive Local** do card OneDrive.
- **Porta `53682` ocupada no login OAuth:** o One2Drive tenta liberar processos `rclone authorize` órfãos automaticamente. Se outro aplicativo usar a porta `53682`, feche-o e tente conectar novamente.
- **No Linux, a janela não abre:** confira se a sessão gráfica Wayland ou X11 está ativa e se as bibliotecas listadas em *Compilar do código-fonte → Linux x64* estão instaladas.
- **No Linux, os seletores gráficos de arquivo/pasta não abrem:** é esperado fora do Windows; cole o JSON ou digite o caminho da pasta diretamente nos campos.
