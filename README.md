<div align="center">

# ☁️ One2Drive

**Migração bidirecional inteligente em streaming entre OneDrive e Google Drive**  
Interface desktop nativa · Streaming puro em RAM · Pausa real em memória · Originais sempre intactos

<p>
  <a href="https://github.com/jnrtec/one2drive/actions/workflows/ci.yml">
    <img src="https://img.shields.io/github/actions/workflow/status/jnrtec/one2drive/ci.yml?branch=main&style=flat-square&logo=githubactions&logoColor=white&label=CI" alt="CI Status" />
  </a>
  <a href="https://github.com/jnrtec/one2drive/releases">
    <img src="https://img.shields.io/github/v/release/jnrtec/one2drive?include_prereleases&style=flat-square&logo=github&label=Release&color=2563EB" alt="Latest Release" />
  </a>
  <a href="LICENSE">
    <img src="https://img.shields.io/github/license/jnrtec/one2drive?style=flat-square&color=10B981" alt="License" />
  </a>
  <img src="https://img.shields.io/badge/Windows-x64-0078D4?style=flat-square&logo=windows11&logoColor=white" alt="Windows x64" />
  <img src="https://img.shields.io/badge/Linux-x64-FCC624?style=flat-square&logo=linux&logoColor=black" alt="Linux x64" />
</p>

<p>
  <a href="#-download-e-execução-rápida">Download</a> ·
  <a href="#-dependências-automáticas">Dependências</a> ·
  <a href="#-como-conectar-suas-contas">Conectar Contas</a> ·
  <a href="#-como-gerar-o-json-oauth-do-google-cloud">Gerar ID do Google</a> ·
  <a href="#-como-migrar-passo-a-passo">Como Migrar</a> ·
  <a href="#-compilar-do-código-fonte">Compilar</a> ·
  <a href="#-solução-de-problemas-faq">FAQ</a>
</p>

</div>

---

> 🛡️ **Segurança total dos seus dados:** o One2Drive **nunca move e nunca apaga** arquivos na origem nem no destino. Toda transferência usa cópia incremental em streaming direto na memória RAM (`rclone`), sem gravar arquivos temporários gigantes no seu SSD/HD.

---

## 🧰 Tecnologias Utilizadas

<p align="center">
  <img src="https://img.shields.io/badge/Go-1.24-00ADD8?style=for-the-badge&logo=go&logoColor=white" alt="Go 1.24" />
  <img src="https://img.shields.io/badge/Gio_UI-v0.10.3-1E293B?style=for-the-badge&logo=opengl&logoColor=38BDF8" alt="Gio UI" />
  <img src="https://img.shields.io/badge/rclone-RAM_Streaming-3D5AFE?style=for-the-badge&logo=rclone&logoColor=white" alt="rclone" />
  <img src="https://img.shields.io/badge/Google_Drive-API_v3-4285F4?style=for-the-badge&logo=googledrive&logoColor=white" alt="Google Drive" />
  <img src="https://img.shields.io/badge/Microsoft_OneDrive-Graph_API-0078D4?style=for-the-badge&logo=microsoftonedrive&logoColor=white" alt="OneDrive" />
  <img src="https://img.shields.io/badge/Windows-10%2F11_x64-0078D4?style=for-the-badge&logo=windows11&logoColor=white" alt="Windows x64" />
  <img src="https://img.shields.io/badge/Linux-Wayland_%2F_X11-FCC624?style=for-the-badge&logo=linux&logoColor=black" alt="Linux x64" />
  <img src="https://img.shields.io/badge/GitHub_Actions-CI%2FCD-2088FF?style=for-the-badge&logo=githubactions&logoColor=white" alt="GitHub Actions" />
</p>

| Camada | Tecnologia | Papel no One2Drive |
| --- | --- | --- |
| **Linguagem & Runtime** | **Go 1.24** | Binário nativo único, leve e sem necessidade de runtime externo (`.NET`, JVM, Electron ou Node.js). |
| **Interface Nativa** | **Gio UI (`gioui.org v0.10.3`)** | Renderização GPU fluida, ícones e logotipos vetoriais próprios, tema Escuro/Claro e animações a 30 fps. |
| **Motor de Streaming** | **rclone** | Cópia incremental em RAM (`--buffer-size 16M`, `--checkers 16`, `--modify-window 2s`), baixado automaticamente dentro do app. |
| **Nuvens & Local** | **Google Drive API / Microsoft Graph / Pastas Locais** | Suporte bidirecional entre nuvens e unidades virtuais montadas (ex.: `G:\Meu Drive` e `OneDrive Local`). |
| **API Interna** | **HTTP Loopback (`127.0.0.1`)** | Comunicação isolada entre UI e motor, protegida por token de sessão aleatório a cada abertura. |
| **Automação** | **GitHub Actions** | `ci.yml` (testes + build) e `release.yml` (empacotamento Windows x64, Linux x64 e `SHA256SUMS.txt`). |

---

## ✨ Principais Recursos

| Recurso | O que faz na prática |
| --- | --- |
| **Streaming puro em RAM** | Transfere arquivos em `2`, `4` (padrão) ou `6` streams paralelos sem ocupar o disco com cache gigante. |
| **Originais 100% intactos** | Usa exclusivamente cópia incremental (`--update` ou `--ignore-existing`). Nada é removido na origem ou destino. |
| **Pausa e retomada real** | **Pausar** congela o processo vivo na memória (`NtSuspendProcess` no Windows / `SIGSTOP` no Linux). **Retomar migração** continua do ponto exato sem re-escanear tudo. |
| **Prévia dinâmica ao vivo** | Barra animada, ponto pulsante, cronômetro, contadores (`Verificados`, `A copiar`, `Volume pendente`), arquivo atual e botão **Cancelar análise**. |
| **Subpasta automática + anti-loop** | Salva em `onedrive_migracao`, `gdrive_migracao` ou `pc_migracao` e ignora automaticamente a subpasta inversa quando a origem é a raiz. |
| **Instalador de dependências** | Detecta automaticamente se o `rclone` (ou `xdg-open` no Linux) está ausente e permite instalar/atualizar em 1 clique. |
| **Tema Escuro & Claro** | Visual de produto com barra de título nativa sincronizada no Windows 11 e ícone oficial PNG/ICO. |

### As 5 telas do app

- **Visão Geral:** KPIs reais (`Total migrado`, `Arquivos copiados`, `Contas prontas`, `Motor streaming`), atalho contextual de migração ou guia de início rápido, contas conectadas e atividade recente.
- **Migrar:** pipeline visual **Origem ──► Inverter ──► Destino**, cards clicáveis com logotipos e cota de espaço, navegador de pastas integrado, prévia animada e progresso detalhado por stream.
- **Contas:** conexão do OneDrive em 1 clique ou pasta local, Google Drive em **Nuvem Direta (JSON)** ou **Drive Virtual (Zero ID)** e gestão de espaço disponível.
- **Histórico:** filtro segmentado (`Todas`, `Concluídas`, `Pausadas`, `Falhas`), mini logotipos de origem/destino e botão **Retomar / Repetir** em 1 clique.
- **Configurações:** tema **Escuro / Claro**, card **Dependências & Motor**, importação/remoção de credencial Google Cloud, limpeza de histórico com confirmação em 2 cliques e detalhes do produto.

---

## 📦 Download e Execução Rápida

Baixe a versão mais recente na página oficial de **[Releases do One2Drive](https://github.com/jnrtec/one2drive/releases)**.  
Cada release contém pacotes prontos para **Windows x64**, **Linux x64** e o arquivo **`SHA256SUMS.txt`** para verificar a integridade.

### Windows x64

1. Baixe `One2Drive-<versão>-windows-x64.zip`.
2. Extraia o conteúdo em uma pasta da sua preferência.
3. Abra **`One2Drive.exe`** (o ícone oficial acompanha o pacote como `One2Drive.ico`).

### Linux x64

1. Baixe e extraia o arquivo:

```sh
tar -xzf One2Drive-<versão>-linux-x64.tar.gz
chmod +x one2drive
./one2drive
```

2. Certifique-se de ter uma sessão **Wayland** ou **X11** ativa e o utilitário **`xdg-utils`** instalado (usado para abrir o login no navegador).
3. *(Opcional)* Copie o modelo `one2drive.desktop` incluído no pacote para `~/.local/share/applications/` para exibir o app no menu do sistema.

### Verificar integridade (SHA-256)

```sh
# Linux
sha256sum -c SHA256SUMS.txt --ignore-missing
```

```powershell
# Windows (PowerShell)
Get-FileHash .\One2Drive-*-windows-x64.zip -Algorithm SHA256
```

---

## 📥 Dependências Automáticas

Você **não** precisa instalar o `rclone` manualmente antes de abrir o app.

1. Ao iniciar, o One2Drive verifica automaticamente todas as dependências:
   - **Motor de streaming (`rclone`)** — *obrigatória, instalação automática em 1 clique*.
   - **Navegador padrão / launcher OAuth** — *obrigatória* (no Windows é nativo; no Linux verifica `xdg-open`).
   - **Google Drive para computador** — *opcional* (link oficial para quem preferir o modo **Drive Virtual**).
2. Se faltar alguma dependência obrigatória, um **aviso aparece no topo de qualquer tela** com o botão **Instalar dependências**.
3. Você também pode gerenciar tudo em **Configurações → Dependências & Motor** (**Verificar**, **Instalar faltantes**, **Instalar agora / Atualizar**, **Baixar oficial**).
4. Pelo terminal, também existe o comando direto:

```sh
One2Drive -install-deps
```

---

## 🔗 Como Conectar suas Contas

Vá na aba **Contas** na barra lateral esquerda.

### Microsoft OneDrive

- **Modo Nuvem (1 clique — recomendado):** clique em **Conectar OneDrive**. O navegador oficial da Microsoft abre automaticamente; faça login e autorize. Não exige criar Client ID.
- **Modo Local (alternativa):** se você já usa o OneDrive no Windows, o app detecta a pasta automaticamente. Basta clicar em **Adicionar** em **OneDrive Local**.

### Google Drive — escolha o modo ideal

| Modo | Precisa gerar ID no Google? | Como funciona | Quando usar |
| --- | :---: | --- | --- |
| **Drive Virtual (Zero ID)** | ❌ Não | Monta o Google Drive no PC em modo *"Transmitir arquivos"* (ex.: `G:\Meu Drive`) sem ocupar o SSD. | Quer começar rápido, sem configurar Google Cloud. |
| **Nuvem Direta (JSON próprio)** | ✅ 1 única vez | Conecta direto na API do Google Drive com o seu próprio `client_secret_*.json` (salvo localmente para sempre). | Quer migração 100% nuvem-a-nuvem e sem limite de logins (`Erro 403`). |

> **Por que não usar login compartilhado no Google?** O cliente OAuth público do `rclone` (`oauth@rclone.com`) frequentemente bate o limite global do Google (`Erro 403: rate_limit_exceeded`). Usar o **Drive Virtual** ou importar seu próprio `.json` uma única vez resolve isso definitivamente.

#### Conectando pelo Modo Drive Virtual (Zero ID)

1. Instale o [Google Drive para computador](https://www.google.com/drive/download/).
2. Nas preferências do Google Drive, deixe ativado **"Transmitir arquivos"** (isso cria uma unidade virtual como `G:\Meu Drive` sem baixar tudo para o disco).
3. No One2Drive, vá em **Contas → Google Drive → Drive Virtual (Zero ID)**.
4. Clique em **Adicionar** na unidade detectada (ou use **Procurar...** / digite o caminho manualmente).

---

## 🔑 Como Gerar o JSON OAuth do Google Cloud

Faça isso **apenas uma vez** se quiser usar o modo **Nuvem Direta (JSON próprio)** no Google Drive. É gratuito e fica salvo só no seu computador.

1. Acesse o [Google Cloud Console](https://console.cloud.google.com/).
2. Crie um projeto novo (ou selecione um existente) — ex.: `One2Drive`.
3. **Ative a API do Google Drive:**
   - Vá em **APIs e serviços → Biblioteca**.
   - Procure por **`Google Drive API`** e clique em **Ativar**.
4. **Configure a Tela de permissão OAuth:**
   - Vá em **APIs e serviços → Tela de permissão OAuth** (ou **Google Auth Platform → Público-alvo**).
   - Escolha tipo de usuário **Externo**.
   - Preencha **Nome do app** (ex.: `One2Drive`), **E-mail de suporte** e **E-mail do desenvolvedor**.
   - Em **Usuários de teste (Test users)**, adicione o **seu próprio e-mail do Gmail** que será usado na migração. *(Passo essencial enquanto o app estiver em modo de teste!)*
5. **Crie a credencial Desktop e baixe o `.json`:**
   - Vá em **APIs e serviços → Credenciais → + Criar credenciais → ID do cliente OAuth**.
   - Em **Tipo de aplicativo**, selecione **App para computador (Desktop app)**.
   - Dê um nome (ex.: `One2Drive Desktop`) e clique em **Criar**.
   - Clique em **Baixar JSON** para salvar o arquivo `client_secret_*.json`.
6. **Importe no One2Drive:**
   - No app, vá em **Contas → Google Drive → Nuvem Direta (JSON)** e clique em **Selecionar .json**.
   - *(Opcional pelo terminal)*: `One2Drive -import-google-json /caminho/client_secret_*.json`
   - Por fim, clique em **Conectar Google**, faça login no navegador, clique em **Continuar** no aviso de app não verificado (pois o app é seu) e **marque a caixa de permissão do Google Drive**.

> ⚠️ **Importante:** nunca suba nem compartilhe seu arquivo `client_secret_*.json`. O One2Drive salva as credenciais apenas no diretório de dados local do seu usuário.

---

## 🚀 Como Migrar (Passo a Passo)

1. Abra a aba **Migrar**.
2. Confira o banner visual no topo: **`ORIGEM ──► Inverter ──► DESTINO FINAL`**.
3. Clique nos cards das contas desejadas para definir **Origem** e **Destino**.
4. *(Opcional)* Clique em **Escolher** para navegar e selecionar uma subpasta específica. Clique em **Raiz** para voltar a todos os arquivos.
5. Escolha a **Estratégia de cópia**:
   - **Incremental inteligente (padrão):** pula arquivos iguais, copia novos e atualiza apenas os mais recentes.
   - **Somente novos:** pula tudo que já existe no destino.
6. Ajuste os **Streams em RAM** (`2`, `4` padrão ou `6`).
7. Mantenha ativada a opção **Salvar em subpasta da origem** se quiser organização automática:

| Origem | Subpasta criada no destino | Proteção anti-loop (quando origem é a Raiz) |
| --- | --- | --- |
| Google Drive | `/gdrive_migracao` | Ignora `/onedrive_migracao/**` na leitura |
| OneDrive | `/onedrive_migracao` | Ignora `/gdrive_migracao/**` na leitura |
| Pasta local / PC | `/pc_migracao` | Evita aninhamento duplicado |

8. Clique em **Analisar prévia** (nenhum arquivo é copiado). Acompanhe a barra animada, os contadores ao vivo (`Verificados`, `A copiar`, `Volume pendente`) e cancele se precisar.
9. Clique em **Iniciar migração**. Durante a transferência:
   - **Pausar:** congela o `rclone` vivo em memória RAM.
   - **Retomar migração:** continua do ponto exato sem re-varrer a pasta.
   - **Parar:** encerra de forma limpa e registra no **Histórico**.

---

## 🏗️ Arquitetura & Segurança

```mermaid
flowchart LR
    UI["Gio Native UI (GPU)"] -->|"HTTP loopback 127.0.0.1 + Token"| API["API Interna (internal/app)"]
    API --> ENG["Motor (internal/engine)"]
    ENG -->|"RAM Streaming (--buffer-size 16M)"| RC["rclone"]
    RC --> OD["Microsoft OneDrive"]
    RC --> GD["Google Drive"]
    RC --> LC["Drive Virtual / Pasta Local"]
```

- **Isolamento local:** a API interna escuta apenas em `127.0.0.1:0` (porta aleatória) e exige o cabeçalho `X-One2Drive-Token` com validação em tempo constante.
- **Zero telemetria e zero nuvem própria:** nenhum dado ou credencial passa por servidores de terceiros.
- **Onde os dados ficam salvos:**
  - **Windows:** `%APPDATA%\One2Drive\` (`state.json`, `rclone.conf`, `bin\rclone.exe`)
  - **Linux:** `~/.config/One2Drive/` (`state.json`, `rclone.conf`, `bin/rclone`)
- **Arquivos sensíveis protegidos:** `.gitignore` já bloqueia `client_secret*.json`, `rclone.conf`, `state.json`, `dist/`, binários e pacotes de release.

---

## 🛠️ Compilar do Código-Fonte

Requer **Go 1.24** ou posterior.

### Windows x64

```powershell
powershell.exe -NoProfile -ExecutionPolicy Bypass -File .\build.ps1
```

Executa `go test ./...` e gera `dist/One2Drive.exe` (`CGO_ENABLED=0`, `-H=windowsgui`) e `dist/One2Drive.ico`.

### Linux x64

Instale as dependências de desenvolvimento do [Gio UI](https://gioui.org/) (exemplo para Ubuntu/Debian):

```sh
sudo apt-get update
sudo apt-get install -y --no-install-recommends \
  gcc pkg-config \
  libwayland-dev libx11-dev libx11-xcb-dev libxkbcommon-x11-dev \
  libgles2-mesa-dev libegl1-mesa-dev libffi-dev libxcursor-dev libvulkan-dev
```

Depois teste e compile:

```sh
go vet ./...
go test -count=1 ./...
CGO_ENABLED=1 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o dist/one2drive .
```

> Para compilar Linux e Windows no mesmo script em ambiente Linux, use `./build.sh`.

### CLI auxiliar

| Comando | Função |
| --- | --- |
| `One2Drive -version` | Exibe a versão compilada. |
| `One2Drive -install-deps` | Baixa e instala as dependências obrigatórias (`rclone`). |
| `One2Drive -import-google-json <arquivo.json>` | Importa o `client_secret_*.json` do Google Cloud sem abrir a janela. |
| `One2Drive -export-icon <destino.ico>` | Exporta o ícone oficial `.ico` (`256x256` e `32x32`). |

---

## 🚢 Releases Automáticas no GitHub

O repositório inclui dois workflows em `.github/workflows/`:

- **[`ci.yml`](.github/workflows/ci.yml):** roda `go vet`, `go test -count=1 ./...` e compila **Windows x64** e **Linux x64** em todo `push`/`pull_request` na branch `main`/`master`.
- **[`release.yml`](.github/workflows/release.yml):** gera os pacotes `One2Drive-<tag>-windows-x64.zip`, `One2Drive-<tag>-linux-x64.tar.gz` e `SHA256SUMS.txt` e publica a Release automaticamente no GitHub.

Para publicar uma nova versão:

```sh
git tag v1.0.0
git push origin v1.0.0
```

Ou execute manualmente em **Actions → Release → Run workflow**, informando a tag desejada (ex.: `v1.0.0`).

---

## ❓ Solução de Problemas (FAQ)

<details>
<summary><strong>Erro 403 (<code>rate_limit_exceeded</code>) ao conectar o Google Drive</strong></summary>

O cliente OAuth público compartilhado do `rclone` atingiu limite de taxa no Google. Use a aba **Drive Virtual (Zero ID)** ou gere e importe seu próprio `client_secret_*.json` seguindo a seção [Como Gerar o JSON OAuth do Google Cloud](#-como-gerar-o-json-oauth-do-google-cloud).
</details>

<details>
<summary><strong>Google mostra "Acesso bloqueado" ou "App não verificado"</strong></summary>

Se você criou o projeto no Google Cloud Console em modo de teste, confirme se o seu e-mail do Gmail foi adicionado em **Usuários de teste (Test users)** na tela de permissão OAuth. Ao aparecer *"O Google não verificou este app"*, clique em **Avançado → Acessar (não seguro)** — trata-se do seu próprio aplicativo pessoal.
</details>

<details>
<summary><strong>Erro <code>accessNotConfigured</code> ou permissão insuficiente no Google Drive</strong></summary>

Ative a **Google Drive API** em **APIs e serviços → Biblioteca** no projeto do Google Cloud Console. Se for erro de permissão (`insufficientPermissions`), remova a conta no One2Drive, reconecte e **marque a caixa de acesso ao Google Drive** durante a autorização.
</details>

<details>
<summary><strong>Erro <code>ObjectHandle is Invalid</code> no OneDrive</strong></summary>

Limitação intermitente da Microsoft Graph API em alguns drives `b!...` ou no Cofre Pessoal. O One2Drive já exclui `/Personal Vault/**` e `/Cofre Pessoal/**` automaticamente nas transferências; se o erro ocorrer na conexão, use o botão **Adicionar** em **OneDrive Local** no card do OneDrive.
</details>

<details>
<summary><strong>Porta <code>53682</code> ocupada durante o login OAuth</strong></summary>

O One2Drive tenta finalizar processos `rclone authorize` órfãos automaticamente. Se outro programa estiver usando a porta `53682`, feche-o e tente conectar novamente.
</details>

<details>
<summary><strong>No Linux, a janela não abre ou os seletores gráficos de pasta/arquivo não aparecem</strong></summary>

- **Janela:** confirme que há sessão **Wayland** ou **X11** ativa e que as bibliotecas listadas em *Compilar do código-fonte → Linux x64* estão instaladas.
- **Seletores nativos:** fora do Windows, cole o conteúdo do JSON ou digite o caminho da pasta diretamente nos campos.
</details>

---

<div align="center">

Feito com Go, Gio UI e rclone · Licença [MIT](LICENSE) · [Reportar issue](https://github.com/jnrtec/one2drive/issues)

</div>
