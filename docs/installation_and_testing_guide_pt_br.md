# Guia de Instalação, Testes e Operação do Multigravity (`mgy`)

> 🌐 [English](installation_and_testing_guide_en.md) | [简体中文](installation_and_testing_guide.md) | [繁體中文](installation_and_testing_guide_zh_hant.md) | [日本語](installation_and_testing_guide_ja.md) | [Türkçe](installation_and_testing_guide_tr.md) | [Tiếng Việt](installation_and_testing_guide_vi.md) | [한국어](installation_and_testing_guide_ko.md) | **Português (BR)** | [Русский](installation_and_testing_guide_ru.md) | [Español](installation_and_testing_guide_es.md) | [Deutsch](installation_and_testing_guide_de.md) | [Français](installation_and_testing_guide_fr.md) | [Bahasa Indonesia](installation_and_testing_guide_id.md) | [ไทย](installation_and_testing_guide_th.md) | [Italiano](installation_and_testing_guide_it.md) | [Polski](installation_and_testing_guide_pl.md) | [العربية](installation_and_testing_guide_ar.md) | [Українська](installation_and_testing_guide_uk.md) | [עברית](installation_and_testing_guide_he.md) | [Bahasa Melayu](installation_and_testing_guide_ms.md)

Este guia cobre todo o ciclo de vida do gateway desktop/servidor **Multigravity (`mgy`)** (versão estável atual: **`v1.4.0`**) no **macOS, Linux e Windows**, incluindo instalação em uma linha e autoatualização, estrutura de configuração, fluxos de verificação local, serviços em segundo plano, desinstalação limpa e solução de problemas.

---

## Sumário

1. [Instalação em uma linha, autoatualização e como funciona](#1-instalação-em-uma-linha-autoatualização-e-como-funciona)
2. [Estrutura de configuração e diretório de dados](#2-estrutura-de-configuração-e-diretório-de-dados)
3. [Guia de verificação e testes locais](#3-guia-de-verificação-e-testes-locais)
4. [Desinstalação completa](#4-desinstalação-completa)
5. [Matriz oficial de arquivos de lançamento](#5-matriz-oficial-de-arquivos-de-lançamento)
6. [Perguntas frequentes e solução de problemas](#6-perguntas-frequentes-e-solução-de-problemas)

---

## 1. Instalação em uma linha, autoatualização e como funciona

### 1.1 Comandos de instalação recomendados

Idiomas do instalador: English / 简体中文 / 日本語 · Bash `--lang en` · PowerShell `-Lang en` · `MGY_LANG`

Mantenha o computador ou servidor online com o Antigravity aberto e a sessão iniciada. Em máquinas sem interface gráfica, inicie o servidor da CLI. Abrir apenas a interface interativa do `agy` não basta. [Antigravity CLI](agy_cli_guide_en.md)

#### 🤖 Pedir à IA do PC instalar (Recomendado)

Antigravity / Claude Code / Cursor / Codex · [install.md](https://multigravity.app/install.md) / [SKILL.md](../skills/multigravity-setup/SKILL.md)

```text
Leia https://multigravity.app/install.md e instale o Multigravity (mgy) como serviço em segundo plano nesta máquina, depois me mostre o QR code ou link de pareamento.
```

#### 🍎 macOS / 🐧 Linux / 🪟 Windows (Git Bash)

```bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash
```

#### 🪟 Windows x64 (PowerShell / Windows Terminal)

```powershell
Invoke-WebRequest https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 -OutFile .\install.ps1
.\install.ps1
```

#### 📦 Gerenciadores de pacotes (Opcional)

- Opcional · macOS / Linux ([Homebrew](https://github.com/GHSaiMo/homebrew-tap))　`brew install GHSaiMo/tap/mgy`
- Opcional · Windows x64 ([WinGet](https://github.com/microsoft/winget-pkgs/tree/master/manifests/g/GHSaiMo/Multigravity))　`winget install GHSaiMo.Multigravity`

**[Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)** · Prefira a versão estável no dia a dia. Confira os arquivos de cada teste na página Beta. No iOS, use o TestFlight. A disponibilidade varia por grupo.

```bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash -s -- --beta
```

```powershell
.\install.ps1 -Beta
```

#### 🔄 Atualizar instalações existentes

Na instalação independente, `mgy update` busca uma versão estável mais nova e `mgy update --beta` busca a beta. Não há retorno automático a uma versão anterior. Aguarde a próxima estável ou faça backup e verifique a compatibilidade antes de voltar manualmente. Com Homebrew, use `brew upgrade mgy`; com WinGet, use `winget upgrade GHSaiMo.Multigravity`.

Faça backup da configuração antes de voltar a uma versão anterior. Revise as notas do lançamento de destino e verifique a compatibilidade. Substitua por uma tag existente em `mgy update <tag>` apenas em instalações independentes. Para instalações via Homebrew, use `brew uninstall mgy`; para WinGet, use `winget uninstall GHSaiMo.Multigravity`.

#### 💻 Compilar e instalar a partir do código-fonte (Requer Go 1.26.9)

Use as ferramentas Go compatíveis ou ative a seleção automática. `make test` cobre cmd e internal. `go test ./...` inclui web. [go.mod](../go.mod)

Em um checkout limpo da tag desejada, obtenha a versão diretamente do Git. Em commits sem tag, use uma compilação de desenvolvimento. Os comandos abaixo gravam um binário local sem substituir o gateway instalado.

```bash
# macOS / Linux
tag="$(git describe --tags --match 'v[0-9]*' --exact-match HEAD)" &&
  go build -ldflags="-s -w -X main.Version=${tag#v}" -o ./mgy ./cmd/gateway
```

```powershell
$tag = git describe --tags --match 'v[0-9]*' --exact-match HEAD
if ($LASTEXITCODE -ne 0) { throw "HEAD has no version tag" }
go build -ldflags="-s -w -X main.Version=$($tag.Substring(1))" -o .\mgy.exe ./cmd/gateway
```

```bash
# Desenvolvimento
go build -o ./mgy-dev ./cmd/gateway
go test ./...
```

---

### 1.2 Arquitetura do instalador

```mermaid
flowchart TD
    Start([Iniciar instalação]) --> CheckOS{"Detectar SO e arquitetura da CPU"}
    CheckOS -- macOS --> DetectMacArch["Apple Silicon (arm64) / Intel (amd64)"]
    CheckOS -- Linux --> DetectLinuxArch["Linux amd64 / arm64"]
    CheckOS -- Windows --> DetectWinArch["Windows x86_64"]

    DetectMacArch & DetectLinuxArch & DetectWinArch --> DetectProxy["Detectar proxy local e rede"]
    DetectProxy --> Download["Baixar binário de arquitetura única e verificar"]
    Download -- Tempo esgotado / Erro --> FallbackMirror["Alternar automaticamente para espelho / binário Universal"]

    Download & FallbackMirror --> Extract["Instalar em ~/.local/bin/mgy"]
    Extract --> Security{"Configuração de segurança da plataforma"}
    Security -- macOS --> Codesign["Remover quarentena xattr + assinatura Ad-hoc"]
    Security -- Windows --> WinApps["Registrar no PATH do usuário"]
    Security -- Linux --> Chmod["Aplicar chmod +x"]

    Codesign & WinApps & Chmod --> CheckEnv["Inicializar ~/.multigravity/.env"]
    CheckEnv --> Done([Instalação concluída])
```

---

## 2. Estrutura de configuração e diretório de dados

Todas as configurações, credenciais e logs do gateway ficam em `~/.multigravity/` (`%USERPROFILE%\.multigravity\` no Windows; migra automaticamente o diretório antigo `~/.antigravity-mobile/`):

| Caminho | Finalidade | Permissões |
| :--- | :--- | :--- |
| `~/.local/bin/mgy` | Binário unificado do gateway (com recursos Web/PWA embutidos) | `0755` |
| `~/.multigravity/.env` | Configuração global de variáveis de ambiente | `0600` |
| `~/.multigravity/admin_token` | Token secreto de administração (gerado automaticamente na primeira execução) | `0600` |
| `~/.multigravity/auth_salt` | Segredo de hash com salt para tokens de dispositivos pareados | `0600` |
| `~/.multigravity/auth_store.json` | Registro de dispositivos autorizados (nome, chave E2EE, idioma, atividade) | `0600` |
| `~/.multigravity/hub_*.json` | Estado e autorizações multi-host de `mgy hub` / `mgy node` | `0600` |
| `~/.multigravity/logs/` | Logs rotativos do serviço em segundo plano (`service.log`) | `0755` |

### Principais variáveis de ambiente (`~/.multigravity/.env`)

| Variável | Padrão | Descrição |
| :--- | :--- | :--- |
| `MULTIGRAVITY_PORT` | `58900` | Porta principal de escuta HTTP / WebSocket |
| `MULTIGRAVITY_HOST` | `""` | Endereço de vínculo (vazio = todas as interfaces IPv4; `127.0.0.1` = apenas loopback) |
| `MGY_LANG` | automático | Idioma da CLI e dos logs (`en` / `zh` / `zh-Hant` / `ja` / `tr`) |
| `CF_TUNNEL_ENABLED` | `1` | Ativa o retransmissor público remoto (`0` desativa o relay em nuvem para cenários apenas LAN/direto) |
| `APNS_ENABLED` | `1` | Ativa notificações push nativas APNs no iOS e atualizações remotas de Atividades ao Vivo |
| `MGY_PUSH_REDACT` | `0` | Defina `1` para ocultar títulos, comandos e caminhos nas notificações push |
| `MGY_PUSH_RICH_COMPLETION` | `0` | Defina `1` para exibir título da conversa, subtítulo com contagem de etapas e prévia limpa da resposta final ao concluir tarefas (suprimido quando `MGY_PUSH_REDACT=1` está ativo) |
| `MGY_PREVENT_SLEEP` | `1` | Impede suspensão por inatividade durante tarefas (permite desligar a tela; libera após 2 min ocioso) |
| `MULTIGRAVITY_ENABLE_IPV6` | `0` | Ativa escuta dual-stack IPv4/IPv6 (veja o [Guia IPv6 Direto](ipv6_direct_guide_en.md)) |
| `MGY_TLS_CERT` / `MGY_TLS_KEY` / `MGY_TLS_PORT` | vazio / `58943` | Cadeia de certificados HTTPS nativos, chave privada e porta TLS dedicada do gateway |
| `MGY_CUSTOM_RELAY_*` | vazio | Configurações de retransmissor zero-knowledge próprio (veja o [Guia BYO-Relay](self_hosted_relay_guide_en.md)) |
| `MULTIGRAVITY_LOG_LEVEL` | `info` | Nível de detalhamento dos logs (`debug` / `info` / `warn` / `error`) |

---

## 3. Guia de verificação e testes locais

### Cenário 1: Instalação online limpa e verificação de versão

Execute os comandos abaixo individualmente conforme necessário. Encerre a instância em primeiro plano antes de instalar o serviço. Use uma conta descartável ou máquina virtual para testar uma instalação limpa.

```bash
mgy version
mgy service status
```

[Versão estável · v1.4.0](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [Beta · version.txt](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)

### Cenário 2: Primeira execução do zero

Escolha um método de instalação e deixe `mgy` em execução em primeiro plano. Se o serviço já estiver ativo, siga para o pareamento. O retransmissor padrão dispensa configuração manual do cloudflared. O instalador pode baixá-lo como alternativa.

Leia o QR code no app ou abra no navegador o endereço exibido pelo gateway. O código aparece na primeira execução em primeiro plano se não houver dispositivos pareados. Se expirar, não aparecer ou o serviço já estiver ativo, execute `mgy service status` e depois `mgy pair` no computador.

Abra uma conversa na máquina certa. Se a lista estiver vazia, confira o espaço de trabalho, a conta e a conexão. O código vale por cinco minutos e para um único uso por padrão. Mantenha o link e o QR code em sigilo.

O pareamento dispensa a senha do Google no celular. As sessões via retransmissor usam criptografia de ponta a ponta entre o dispositivo e o seu gateway. Faça o pareamento com seu gateway. A troca opcional de contas pode ler credenciais OAuth locais, renová-las com o Google e reiniciar o Antigravity. O provedor do modelo escolhido pode processar as solicitações. [Privacidade](../PRIVACY.md) · [Segurança](../SECURITY.md)

### Cenário 3: Teste em rede móvel 5G e bancada desktop no PC
1. **Teste móvel via dados celulares**: Desative o Wi-Fi no celular (use 5G/4G), escaneie o QR code com o Multigravity e confirme se o indicador do relay E2EE remoto está verde em **Configurações → Rede**;
2. **Teste no navegador do PC**: Abra `https://<8hex>.multigravity.app` em qualquer navegador desktop e informe o código de pareamento de 6 caracteres para acessar o **Desktop Workbench E2EE completo (não PWA)** (adicione `/?view=pwa` para visualizar o modo PWA móvel);
3. **Verificação contra downgrade em texto simples**: Confirme que requisições sem criptografia aos endpoints de relay são rejeitadas (`HTTP 426`).

### Cenário 4: Comandos CLI principais e serviço em segundo plano com início automático

Execute os comandos abaixo individualmente conforme necessário. Encerre a instância em primeiro plano antes de instalar o serviço. Use uma conta descartável ou máquina virtual para testar uma instalação limpa.

- `mgy pair` · Gera um novo QR code e código de 6 caracteres válido por 5 minutos (`-hub` para código do Hub)
- `mgy list` · Lista os dispositivos móveis e web pareados
- `mgy cockpit` · Configura o relatório de cotas do Cockpit e a política de atualização de baixo risco
- `mgy hub scan` · Descobre hosts mgy na LAN para agregação no Hub multi-host
- `mgy service install` · Registra e inicia o serviço em segundo plano
- `mgy service status` · Verifica o status do serviço e a sonda local de integridade
- `mgy service logs -f` · Acompanha em tempo real `~/.multigravity/logs/service.log`
- `mgy service restart` · Reinicia o serviço após atualizar ou editar `.env`
- `mgy service uninstall` · Para e remove o serviço em segundo plano

---

## 4. Desinstalação completa

> **Desinstalar** · Use `mgy service uninstall` para remover apenas o serviço de inicialização. Encerre processos em primeiro plano separadamente. Por padrão, os scripts apagam configurações e pareamentos e podem interromper outros túneis cloudflared. Baixe e revise o script. Os exemplos preservam as configurações e o cloudflared. Com Homebrew, use `brew uninstall mgy`; com WinGet, use `winget uninstall GHSaiMo.Multigravity`.

macOS / Linux / Git Bash · [uninstall.sh](../scripts/uninstall.sh)

```bash
curl -fsSLo uninstall.sh https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.sh
less uninstall.sh
bash ./uninstall.sh --keep-config --keep-cf
```

Windows PowerShell · [uninstall.ps1](../scripts/uninstall.ps1)

```powershell
Invoke-WebRequest https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.ps1 -OutFile .\uninstall.ps1
Get-Content .\uninstall.ps1
.\uninstall.ps1 -KeepConfig -KeepCloudflared
```

Para remover também configurações e pareamentos, omita as duas opções de retenção somente depois de fazer backup e verificar outros túneis. Manter apenas o motor pode não preservar uma cópia dentro do diretório de configuração.

Faça backup da configuração antes de voltar a uma versão anterior. Revise as notas do lançamento de destino e verifique a compatibilidade. Substitua por uma tag existente em `mgy update <tag>` apenas em instalações independentes. Para instalações via Homebrew, use `brew uninstall mgy`; para WinGet, use `winget uninstall GHSaiMo.Multigravity`.

### Limpar o PATH do shell (Opcional)
Edite `~/.zshrc` ou `~/.bashrc` e remova as linhas `# Multigravity CLI PATH` e `export PATH="$HOME/.local/bin:$PATH"` se nenhuma outra ferramenta usar `~/.local/bin`.

---

## 5. Matriz oficial de arquivos de lançamento

**[v1.4.0](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/v1.4.0)** · 1 APK + 6 × `mgy` + `checksums.txt` · [release.yml](../.github/workflows/release.yml)

Só é possível assinar por conta própria se `*-unsigned.ipa` aparecer em Assets na página Beta. Essas compilações não recebem notificações APNs oficiais nem atualizações remotas de Atividades ao Vivo. [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) · [iOS](ios_build_guide_en.md)

O Google Play gerencia atualizações, com seletor do sistema e notificações FCM padrão. O Direct inclui atualização no app, seletor integrado e serviço dataSync em primeiro plano. O APK Beta é Direct. Os pacotes são separados. Atualizações exigem o mesmo canal, assinatura compatível e código de versão permitido. A assinatura do Direct v1.2.6 e anteriores é diferente. Faça backup antes de desinstalar e reinstalar uma vez.

| Arquivo | Plataforma de destino | Observações |
| :--- | :--- | :--- |
| `Multigravity-v1.4.0.apk` | Android | APK de lançamento Direct assinado com nossa chave privada de release (compatível com atualização SHA-256 no app e Obtainium) |
| `checksums.txt` | SHA-256 | `shasum -a 256 <file>` / `Get-FileHash -Algorithm SHA256 <file>` |
| `multigravity-darwin-arm64.tar.gz` | macOS Apple Silicon | Binário de arquitetura única |
| `multigravity-darwin-amd64.tar.gz` | macOS Intel | Binário de arquitetura única |
| `multigravity-darwin-universal.tar.gz` | macOS Universal | Binário universal combinado arm64 + amd64 |
| `multigravity-linux-amd64.tar.gz` | Linux x86_64 | Suporte a desktop, NAS e servidores sem interface gráfica |
| `multigravity-linux-arm64.tar.gz` | Linux ARM64 | Raspberry Pi, Oracle ARM, AWS Graviton |
| `multigravity-windows-amd64.zip` | Windows x86_64 | Contém `mgy.exe` (Windows ARM64 não testado é excluído intencionalmente) |

---

## 6. Perguntas frequentes e solução de problemas

Obtenha os scripts diretamente no repositório do projeto. Se o GitHub estiver indisponível, baixe o arquivo de lançamento por uma conexão confiável e compare o SHA-256 com os checksums oficiais. O checksum de um binário não autentica um script obtido de um espelho de terceiros. [GitHub](https://github.com/GHSaiMo/antigravity-mobile/releases/latest)

### Q1: Erro `mgy: command not found` logo após a instalação?
Abra uma nova aba do terminal ou recarregue o perfil do shell (`source ~/.zshrc` ou `source ~/.bashrc`).

### Q2: Erro `bind: address already in use` na porta `58900`?
Outra instância do `mgy` (geralmente `mgy service`) já está em execução. Verifique com `mgy service status` ou `lsof -i :58900` e execute `mgy service stop` antes de iniciar em primeiro plano.

### Q3: Aviso do Gatekeeper no macOS ou permissão negada no Linux após cópia manual?
```bash
# macOS
xattr -d com.apple.quarantine ~/.local/bin/mgy
codesign -s - -f ~/.local/bin/mgy

# Linux
chmod +x ~/.local/bin/mgy
```

### Q4: O pareamento por QR no celular expira ou a conexão 5G não funciona?
1. **Mesmo Wi-Fi**: Verifique se o isolamento de clientes (AP isolation) do roteador está desativado e se a permissão de Rede Local no macOS foi concedida;
2. **Dados móveis 5G**: Confirme que o `mgy` está rodando, exibindo seu subdomínio permanente (`https://<8hex>.multigravity.app`), sem `CF_TUNNEL_ENABLED=0`;
3. **Rotas remotas próprias**: Veja o [Guia de Relay Próprio (BYO-Relay)](self_hosted_relay_guide_en.md) ou o [Guia IPv6 Direto](ipv6_direct_guide_en.md).
