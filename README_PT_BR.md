# Multigravity 📱✨

<p align="center">
  <a href="README.md">English</a> &nbsp;|&nbsp; <a href="README_ZH.md">简体中文</a> &nbsp;|&nbsp; <a href="README_ZH_HANT.md">繁體中文</a> &nbsp;|&nbsp; <a href="README_JA.md">日本語</a>
  <br />
  <sub><a href="README_TR.md">Türkçe</a> &nbsp;|&nbsp; <a href="README_VI.md">Tiếng Việt</a> &nbsp;|&nbsp; <a href="README_KO.md">한국어</a> &nbsp;|&nbsp; <b>Português (BR)</b> &nbsp;|&nbsp; <a href="README_RU.md">Русский</a> &nbsp;|&nbsp; <a href="README_ES.md">Español</a> &nbsp;|&nbsp; <a href="README_DE.md">Deutsch</a> &nbsp;|&nbsp; <a href="README_FR.md">Français</a> &nbsp;|&nbsp; <a href="README_ID.md">Bahasa Indonesia</a> &nbsp;|&nbsp; <a href="README_TH.md">ไทย</a> &nbsp;|&nbsp; <a href="README_IT.md">Italiano</a> &nbsp;|&nbsp; <a href="README_PL.md">Polski</a> &nbsp;|&nbsp; <a href="README_AR.md">العربية</a> &nbsp;|&nbsp; <a href="README_UK.md">Українська</a> &nbsp;|&nbsp; <a href="README_HE.md">עברית</a> &nbsp;|&nbsp; <a href="README_MS.md">Bahasa Melayu</a></sub></p>

**Continue trabalhando com o Antigravity longe da sua mesa.**

O Multigravity é um app independente e de código aberto para o Google Antigravity, com licença MIT. Revise alterações pelo celular, aprove comandos na tela bloqueada ou no Apple Watch e acompanhe as cotas de cinco horas e da semana em um widget.

**iOS 17+ · watchOS 11+ · Android 8.0+ · Web / PWA**

[App Store](https://apps.apple.com/app/id6835508934) · [Google Play](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity) · [Direct APK / Versão estável v1.4.0](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [TestFlight](https://testflight.apple.com/join/YM7f4aSK) · [multigravity.app](https://multigravity.app/pt-br.html) · [Kit de Mídia](https://github.com/GHSaiMo/multigravity-media-kit/blob/main/README_EN.md)

> Ainda não tem um computador conectado? Experimente a demonstração offline no app.

<p align="center">
  <img src="images/pt_br/hero.jpg" alt="Multigravity — O Companheiro Móvel Nativo para o Google Antigravity" width="760" />
</p>

## ⚡ Início Rápido

**1.** Mantenha o computador ou servidor online com o Antigravity aberto e a sessão iniciada. Em máquinas sem interface gráfica, inicie o servidor da CLI. Abrir apenas a interface interativa do `agy` não basta. [Antigravity CLI](docs/agy_cli_guide_en.md)

**2.** Escolha um método de instalação e deixe `mgy` em execução em primeiro plano. Se o serviço já estiver ativo, siga para o pareamento.

- **Pedir à IA do PC instalar (Recomendado)** · Antigravity / Claude Code / Cursor / Codex · [install.md](https://multigravity.app/install.md) / [SKILL.md](skills/multigravity-setup/SKILL.md)

```text
Leia https://multigravity.app/install.md e instale o Multigravity (mgy) como serviço em segundo plano nesta máquina, depois me mostre o QR code ou link de pareamento.
```

- macOS / Linux / Git Bash · [install.sh](scripts/install.sh)

```bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash
```

- Windows x64 · [PowerShell](scripts/install.ps1) / [ZIP](https://github.com/GHSaiMo/antigravity-mobile/releases/latest)

```powershell
Invoke-WebRequest https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 -OutFile .\install.ps1
.\install.ps1
```

- Opcional · macOS / Linux (Homebrew)　`brew install GHSaiMo/tap/mgy`
- Opcional · Windows x64 (WinGet)　`winget install GHSaiMo.Multigravity`

**3.** Leia o QR code no app ou abra no navegador o endereço exibido pelo gateway. O código aparece na primeira execução em primeiro plano se não houver dispositivos pareados. Se expirar, não aparecer ou o serviço já estiver ativo, execute `mgy service status` e depois `mgy pair` no computador.

Abra uma conversa na máquina certa. Se a lista estiver vazia, confira o espaço de trabalho, a conta e a conexão. O código vale por cinco minutos e para um único uso por padrão. Mantenha o link e o QR code em sigilo.

> O pareamento dispensa a senha do Google no celular. As sessões via retransmissor usam criptografia de ponta a ponta entre o dispositivo e o seu gateway. [Segurança](SECURITY.md) · [Privacidade](PRIVACY.md)

## ✨ Recursos Principais

O Multigravity acessa seu ambiente por LAN, Tailscale, IPv6 ou um retransmissor que você pode hospedar. Oferece terminal PTY, Git Commit / Push, voz full-duplex e Dynamic Island. A interface e as notificações estão disponíveis em 20 idiomas.

https://github.com/user-attachments/assets/14d96f1a-bed4-4b92-8398-31fa13900489

<details>
<summary>Capturas de tela</summary>

<table>
  <tr>
    <td align="center" valign="top" width="25%"><img src="images/pt_br/screen_01_home_apns.jpg" alt="Visão Geral Unificada e Push APNs Nativo" /><br/><b>Visão Geral & Push APNs</b><br/><sub>Alertas nativos APNs de aprovação, selos de status, tarefas em 2º plano e barra de cota 5h</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/pt_br/screen_02_island_widget.jpg" alt="Dynamic Island e Widgets da Tela de Início" /><br/><b>Dynamic Island & Widgets</b><br/><sub>Dynamic Island compacto + Widget 4×4 de Cotas e Conversas Ativas na Tela de Início</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/pt_br/screen_03_island_approval.jpg" alt="Aprovação em Um Toque na Dynamic Island" /><br/><b>Aprovação Dynamic Island</b><br/><sub>Segure para expandir e Permitir ou Negar comandos críticos longe da mesa</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/pt_br/screen_04_lockscreen_live.jpg" alt="Live Activity na Tela Bloqueada e APNs" /><br/><b>Live Activity Bloqueada</b><br/><sub>Acompanhamento de etapas ao vivo e botões Permitir/Negar junto ao APNs nativo</sub></td>
  </tr>
  <tr>
    <td align="center" valign="top" width="25%"><img src="images/pt_br/screen_05_quota_accounts.jpg" alt="Cotas ao Vivo e Troca de Contas" /><br/><b>Contas & Cotas</b><br/><sub>Medidores de ritmo 5h / semanal e troca instantânea entre contas Ultra / Pro / Free</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/pt_br/screen_06_token_history.jpg" alt="Mapa de Calor de Histórico de Tokens 20 Semanas" /><br/><b>Histórico & Consumo de Tokens</b><br/><sub>Mapa de calor de 20 semanas, taxa de cache e detalhamento Gemini 4 Neon / Opus 5.5</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/pt_br/screen_07_model_picker.jpg" alt="Seletor de Modelos Duas Colunas Gemini 4 Neon" /><br/><b>Seletor em Duas Colunas</b><br/><sub>Deslize para escolher Gemini 4 Neon (Extra/High), Orchestrator e Claude Opus 5.5</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/pt_br/screen_08_cmd_approval.jpg" alt="Gate de Aprovação de Comando em Produção" /><br/><b>Gate de Aprovação Segura</b><br/><sub>Resumo de pré-checagem somente leitura + prévia exata do comando com Permitir/Negar</sub></td>
  </tr>
  <tr>
    <td align="center" valign="top" width="25%"><img src="images/pt_br/screen_09_swarm_hive.jpg" alt="Colmeia Swarm Hive Nativa" /><br/><b>Colmeia Swarm Nativa</b><br/><sub>Topologia `/teamwork` nível desktop, abelhas pixeladas e mural colaborativo ao vivo</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/pt_br/screen_10_plan_mermaid.jpg" alt="Revisão de Plano, Mermaid e Prosseguir" /><br/><b>Plano Mermaid & Prosseguir</b><br/><sub>Fluxogramas Mermaid offline + plano de implementação com Prosseguir em 1 toque</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/pt_br/screen_11_workflow_subagents.jpg" alt="Sub-Agentes Multi-Agente em Paralelo" /><br/><b>Fluxos Multi-Agente</b><br/><sub>Cartões de status de sub-agentes em paralelo, contagem de etapas e inspeção imediata</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/pt_br/screen_12_changes_diff.jpg" alt="Alterações da Sessão e Diff de Código" /><br/><b>Alterações & Code Diff</b><br/><sub>Gaveta compacta de arquivos alterados com delta de linhas e diffs de código inline</sub></td>
  </tr>
</table>

> Capturas de tela · Demo Mode · Antigravity 2.36.0

### 📱 Suporte Nativo a Dobráveis no iPhone Duo

Construído sob medida para o **iPhone Duo** e iOS 27.1+: a tela externa compacta adota a barra lateral vertical nativa e título centralizado; ao desdobrar plano, alterna para um workspace de dois painéis proporcionais (`342pt`) com barra superior unificada; na **postura Book 90°**, o divisor encaixa-se exatamente sobre o vinco físico da dobradiça via `ReservedRegion (.division)`, enquanto o `ChatSessionStore` preserva streams ativos, rascunhos e posição de rolagem sem interrupção ao dobrar, abrir ou girar.

<p align="center">
  <img src="images/pt_br/duo_showcase.jpg" alt="Multigravity para iPhone Duo — Barra Externa e Workspace Dividido Alinhado à Dobradiça" width="760" />
</p>

<table>
  <tr>
    <td align="center" valign="top" width="33%"><img src="images/pt_br/duo_01_inner_workflow.jpg" alt="iPhone Duo Aberto em Dois Painéis com Sub-Agentes" /><br/><b>Tela Aberta · Sub-Agentes</b><br/><sub>Barra lateral 342pt + topo unificado: acompanhe sessões globais e cota 5h junto aos agentes</sub></td>
    <td align="center" valign="top" width="33%"><img src="images/pt_br/duo_02_inner_mermaid.jpg" alt="iPhone Duo Aberto com Plano Mermaid Offline" /><br/><b>Tela Aberta · Plano Mermaid</b><br/><sub>Revise diagramas Mermaid escuros offline e métricas na tela ampla e toque em Prosseguir</sub></td>
    <td align="center" valign="top" width="33%"><img src="images/pt_br/duo_03_inner_step_plan.jpg" alt="iPhone Duo Aberto com Cartão de Etapas e Timer" /><br/><b>Tela Aberta · Plano de Etapas</b><br/><sub>Checklists ao vivo nível desktop, cronômetros de foco e tarefas em 2º plano lado a lado</sub></td>
  </tr>
</table>

</details>

<details>
<summary>Mais recursos</summary>

- **Launchpad de Novo Chat em 2 Estados e Sincronia de Modelos por Conta**: Alterne suavemente entre Foco Compacto e Exploração Expandida com comandos slash fixados, modelos de prompt, lançadores de workflow e atalhos sincronizados entre dispositivos; sincroniza **modelos primário e secundário por conta** entre aparelhos.
- **Cartão de Etapas Nível Desktop, KaTeX Offline e Editor Tela Cheia Sob Demanda**: **Cartões de Plano de Etapas** nativos, linhas expansíveis `Working`, **editor tela cheia não destrutivo**, **modos de ordenação de conversas**, **pausa automática ao rolar manualmente**, **Índice completo de Turnos, cache em disco** e decodificação de trajetórias >64 MiB; destaque de sintaxe para 180+ linguagens, diffs inline por palavra, **renderização matemática KaTeX offline (com `mhchem` e fontes embutidas)**, autorreparo de Mermaid, **prévias HD de imagens em dois níveis**, **cartões interativos de artefatos HTML**, **MCP Apps (`ui://`) / Generative UI** com injeção de tema e prévia PDF sob demanda.
- **Cartões de Decisão Interativos, Permissões por Conversa e Prévia de Diff de Alto Risco**: Suporte completo a `ask_question` de seleção única e **múltipla**, aprovações de comandos críticos com cabeçalhos de resumo e diffs recolhíveis, **fixação de aprovações no Agent Inbox**, aprovações de escrita por escopo, **modos de permissão por conversa** (`Review` / `Auto` / `Turbo`), revogação de permissões de plugins e autorização em 1 toque para workspaces não confiáveis.
- **Aprovação de Planos, Gaveta `/btw`, Múltiplos Comandos Slash e Arquivamento**: Execução `Proceed` em 1 clique, **arquivamento de conversas**, ramificação Fork/Worktree, rollback de código e **múltiplos comandos `/slash` ordenados** por mensagem; **gaveta de ramificação `/btw` redesenhada com espinha de árvore** e inserção em 1 toque no chat principal, além de prévia por toque em pílulas `/skill`.
- **Ciclo Dinâmico de Workflows (`run_workflow`)**: Início rápido a partir de templates embutidos; interceptação de scripts Python de orquestração com cartões de aprovação segura; visualização ao vivo de pipelines em etapas, grades de sub-agentes concorrentes exibindo o **modelo real em execução** de cada agente, logs de terminal e artefatos JSON estruturados. Toque nas barras de status para saltar direto aos detalhes.
- **Mural Swarm e Terminal ao Vivo**: Mural colaborativo `/swarm` nível desktop com paginação, **listas aninhadas em Markdown e botão flutuante para o fim**, além de **sessões Swarm ativas fixadas no topo com selos de abelhas pixeladas animadas**; stream WebSocket nativo de terminal PTY, alternância dinâmica de servidores MCP, CRUD de Agent Memories e controles de browser sub-agent.
- **Automações Alinhadas ao Desktop e Central Global de Tarefas**: Crie automações via **Criar com Prompt** ou editor cron em todas as plataformas (bolhas de prompt agendado recolhidas por padrão, toque para expandir, backup local offline e botão "Executar Agora"); monitore tarefas globais em segundo plano com tail ao vivo de logs de terminal.
- **Chamadas de Voz em Tempo Real, Ditado e Narração**: Protocolo de voz full-duplex do Antigravity suportado em todas as plataformas (iOS inclui Cancelamento de Eco Acústico / AEC por hardware); ditado por streaming, narração em áudio das respostas, legendas ao vivo, interrupção natural na fala e reprodução em múltiplas velocidades.
- **Detalhamento de Contexto em Tempo Real, Resumo de Tokens e Vazão**: A barra superior exibe anéis de uso de contexto ao vivo, **inspeção de consumo com salto clicável para as 3 etapas que mais consomem**, resumo de tokens da sessão, avisos de teto de compactação e taxas `TTFT / TPS`, com cartões automáticos de resgate `/compact` em 1 toque perto do limite.
- **Widgets Completos de Cotas e Conversas Ativas + CarPlay Live Activities (iOS)**: Suíte WidgetKit completa com `QuotaStatusWidget` (`Inline` / `Circular` / `Rectangular` / `Small`–`ExtraLarge`) e **`AgentStatusWidget` (Conversas Ativas `Small`–`Large`)** no iPhone, iPad, StandBy, Widgets CarPlay do iOS 26 e macOS Desktop — mostrando saldos 5h/7d ao vivo, contagem regressiva de reset, atualização em 1 toque e múltiplas sessões; CarPlay Dashboard e Apple Watch Smart Stack também exibem etapas em tempo real de alto contraste em duas linhas e alertas de aprovação.
- **Gestão de Código e Workspaces**: Filtragem inline de projetos/chats na lista inicial, criação de workspaces locais, **clonagem de repositórios GitHub redesenhada com seletor de pasta local, mkdir, progresso assíncrono e registro automático**, busca full-text instantânea nas conversas (SQLite FTS5), exportação em Markdown, diffs em `Changes`, `git status` ultrarrápido em cache + `Commit & Push` nativo e gestão de branches. A lista e as bolhas exibem automaticamente **pílulas de status de GitHub PR ao vivo e popups de detalhes**, junto a comandos `/slash`, Guia de Gestos e painéis de saúde de MCP/skills.
- **Cursor Cross-Device e Periféricos Físicos**: O motor Follow-Me arbitra de forma inteligente a sessão ativa entre desktop e celular. A integração de hardware em `integrations/yoooclaw/` permite que botões vestíveis push-to-talk injetem voz diretamente na sessão ativa.

</details>

## 📊 Multigravity: Widgets de Cota Google Antigravity para iOS e Android (5 Horas e Semanal)

O Multigravity oferece **widgets nativos de tela inicial e tela de bloqueio** para **iOS** (`WidgetKit`: tela de bloqueio, StandBy, iPad, CarPlay e mostradores do Apple Watch) e **Android**:

- **Acompanhamento ao vivo de 5h e cota semanal:** Monitore o saldo restante de Gemini e Claude com contagem regressiva de reset e indicador de ritmo de consumo sem abrir o app.
- **Alertas proativos:** Receba notificações push em português para cota baixa (`≤20%` / `≤5%`) e resets antecipados.
- **Modelo local-first:** No uso padrão, o gateway `mgy` fala diretamente com o Antigravity já autenticado no seu computador via LAN, Tailscale, IPv6 ou relay com criptografia ponta a ponta (`mgy-e2ee-v1`), sem pedir login do Google no celular. [Guia de Widgets de Cota](https://multigravity.app/pt-br-quota-widget.html) · [Segurança e E2EE](https://multigravity.app/pt-br-security.html)

## 🔔 Multigravity: Aprovações na Tela de Bloqueio e Dynamic Island + Google Antigravity `/swarm`

Acompanhe tarefas multiagente `/swarm` do Google Antigravity e aprove comandos de terminal no **iPhone, iPad, Apple Watch e Android** sem depender de VNC/RDP ou SSH/tmux no celular:

- **Aprovação com um toque na Tela de Bloqueio, Dynamic Island e Apple Watch:** Receba alertas APNs/FCM imediatos quando um agente pedir permissão para comandos ou alterações de arquivos, revise o diff e aprove mesmo com o app em segundo plano.
- **Mapa `/swarm` nativo (tela dividida no iPad e dobráveis):** Veja o coordenador, todos os workers paralelos e os modelos reais em execução, entrando direto no histórico de cada agente.
- **Fluxo remoto contínuo:** O Host Sleep Guard evita que o computador entre em repouso durante tarefas ativas e o relay `mgy-e2ee-v1` mantém o acesso resiliente entre Wi-Fi e 5G. [Guia de `/swarm` e Aprovações](https://multigravity.app/pt-br-swarm-mobile.html) · [App Oficial vs Multigravity](https://multigravity.app/pt-br-mobile-guide.html)

## ❓ Perguntas Frequentes (FAQ)

**Posso desligar o computador?**

O espaço de trabalho local exige uma máquina online. O Google Remote Agents pode continuar na nuvem com o computador desligado. O Google Remote Control usa WebRTC criptografado para conectar a uma máquina online diretamente ou por retransmissão. [Remote Control](https://antigravity.google/docs/remote-control/)

**Preciso entrar no Google pelo celular?**

Faça o pareamento com seu gateway. A troca opcional de contas pode ler credenciais OAuth locais, renová-las com o Google e reiniciar o Antigravity. O provedor do modelo escolhido pode processar as solicitações.

Com as notificações ativas, o serviço de retransmissão processa brevemente o conteúdo antes da entrega pela Apple ou pelo Google. A ocultação rigorosa vem desativada. Defina `MGY_PUSH_REDACT=1` ou desligue as notificações. Serviços de IA externos e webhooks recebem os dados configurados. [Segurança](SECURITY.md) · [Privacidade](PRIVACY.md)

**Por que o envio de 100 MiB falha fora de casa?**

Na conexão direta o limite padrão é de 200 MiB por arquivo e pode ser alterado. Via retransmissor, vale o menor valor entre 64 MiB e o limite configurado. O cliente, o tipo de arquivo e o serviço de destino podem impor outras restrições.

**Qual versão devo usar?**

Prefira a versão estável no dia a dia. Confira os arquivos de cada teste na página Beta. No iOS, use o TestFlight. A disponibilidade varia por grupo. [Versão estável](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) · [TestFlight](https://testflight.apple.com/join/YM7f4aSK)

- **iOS** · Só é possível assinar por conta própria se `*-unsigned.ipa` aparecer em Assets na página Beta. Essas compilações não recebem notificações APNs oficiais nem atualizações remotas de Atividades ao Vivo.
- **Android** · O Google Play gerencia atualizações, com seletor do sistema e notificações FCM padrão. O Direct inclui atualização no app, seletor integrado e serviço dataSync em primeiro plano. O APK Beta é Direct. Os pacotes são separados. Atualizações exigem o mesmo canal, assinatura compatível e código de versão permitido. A assinatura do Direct v1.2.6 e anteriores é diferente. Faça backup antes de desinstalar e reinstalar uma vez.
- **Beta** · O aquecimento opcional da janela de cinco horas vem desativado. Ativá-lo envia uma solicitação que pode consumir cota.

## Google Antigravity Mobile e Remote Control Oficial vs Multigravity

Comparação dos apps nativos. O acesso depende também da rede, da região da loja e das políticas da organização. · 2026-12-26

| Recurso | Google Antigravity Mobile (Oficial) | Multigravity (Grátis · MIT Nativo) |
| :--- | :--- | :--- |
| **Plataformas e OS** | iOS / iPadOS 26+ · Android 14+ (celulares, dobráveis, tablets; idioma do aparelho) | iOS 17+ · iPadOS 17+ · watchOS 11+ · Android 8.0+ · Web / PWA (20 idiomas) |
| **Controle remoto e aprovações** | Aprovações, respostas nas notificações Android, diffs, prévia localhost, ditado e Swarm; Remote Agents na nuvem com PC desligado | Aprovações na tela bloqueada e Dynamic Island (APNs / FCM), Apple Watch em 2 toques, diffs, localhost e `/swarm` Hive |
| **Cotas e ferramentas locais** | [Visão geral Google](https://antigravity.google/docs/mobile/overview/) · [Workflows](https://antigravity.google/docs/mobile/workflows/) | Widgets de cota 5h/semanal (conta ativa local, reservas sob demanda, troca automática desativada por padrão), envio agendado, PTY, Git Commit / Push e Live Voice |
| **Conexão e regiões** | Google Cloud / WebRTC criptografado; restrições no EEE, Reino Unido e Suíça; sem Gemini Enterprise | Gateway local `mgy` via LAN, Tailscale, IPv6 ou relay `mgy-e2ee-v1` / próprio; funciona no EEE, Reino Unido, Suíça e Enterprise ([Comparativo completo](https://multigravity.app/pt-br-mobile-guide.html)) |

Os apps nativos do Google têm restrições no EEE, Reino Unido e Suíça e não aceitam Gemini Enterprise. Contas elegíveis do Gemini Team e Workspace com cobrança por uso podem exigir autorização do administrador. A versão web tem condições próprias. [Google](https://antigravity.google/docs/mobile/overview/) · [Web](https://antigravity.google/docs/settings/)

## 🛠️ Comandos CLI e Configuração

**macOS** · Apple Silicon / Intel / Universal　**Linux / NAS** · x86_64 / ARM64　**Windows** · x64

[Versão estável · checksums.txt](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [Instalação e diagnóstico](docs/installation_and_testing_guide_pt_br.md) · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) · [AI · mgy](skills/multigravity-setup/SKILL.md)

Na instalação independente, `mgy update` busca uma versão estável mais nova e `mgy update --beta` busca a beta. Não há retorno automático a uma versão anterior. Aguarde a próxima estável ou faça backup e verifique a compatibilidade antes de voltar manualmente. Com Homebrew, use `brew upgrade mgy`; com WinGet, use `winget upgrade GHSaiMo.Multigravity`.

<details>
<summary>Beta · Bash / PowerShell</summary>

```bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash -s -- --beta
```

```powershell
Invoke-WebRequest https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 -OutFile .\install.ps1
.\install.ps1 -Beta
```

</details>

<details>
<summary>🏛️ Visão Geral da Arquitetura</summary>

```text
iOS / watchOS / Android / Web
  ↳ LAN · Tailscale · IPv6 · HTTPS
  ↳ Relay (mgy-e2ee-v1)
      → mgy → ConnectRPC → Antigravity
```

O retransmissor padrão dispensa configuração manual do cloudflared. O instalador pode baixá-lo como alternativa.

```bash
mgy service install  # Registra serviço em 2º plano com início automático (Windows Task Scheduler / macOS launchd / Linux systemd)
mgy service status   # Inspeciona status e logs do daemon (suporta start / stop / restart / logs -f / uninstall)
mgy pair             # Gera novo QR Code de pareamento (suporta -copy / -uri / -hub para código Hub de 6 caracteres)
mgy hub              # Inicia o Hub multi-host (varre hosts mgy na LAN automaticamente; suporta -headless)
mgy hub pair <name>  # Pareia um host mgy descoberto na LAN com código de confirmação de 6 caracteres
mgy cockpit          # Configura o serviço de relatório Cockpit e o token de acesso
mgy cloudflare       # Configura o túnel Cloudflare (atalho: mgy cf)
mgy list             # Lista os dispositivos pareados
mgy help             # Mostra a lista completa de comandos e opções de inicialização
```

- **Caminho Padrão de Configuração**: `~/.multigravity/.env` (migra automaticamente o antigo `~/.antigravity-mobile/`).
- **Documentação Avançada**: Explore o [Hub de Documentação](docs/README.md) — incluindo [Guia de Integração Antigravity CLI (`agy`)](docs/agy_cli_guide_en.md), [Guia de Relay Próprio (BYO-Relay)](docs/self_hosted_relay_guide_en.md), [Guia IPv6 Direto](docs/ipv6_direct_guide_en.md), [Guia Hub Multi-Host](docs/hub_guide_en.md), [Guia de Instalação e Operação](docs/installation_and_testing_guide_pt_br.md), [Guia de Build iOS](docs/ios_build_guide_en.md) e [Notas de Integração RPC `language_server`](docs/ls_rpc_integration_notes.md).

</details>

<details>
<summary>Desinstalar</summary>

> **Desinstalar** · Use `mgy service uninstall` para remover apenas o serviço de inicialização. Encerre processos em primeiro plano separadamente. Por padrão, os scripts apagam configurações e pareamentos e podem interromper outros túneis cloudflared. Baixe e revise o script. Os exemplos preservam as configurações e o cloudflared. Com Homebrew, use `brew uninstall mgy`; com WinGet, use `winget uninstall GHSaiMo.Multigravity`.

macOS / Linux / Git Bash · [uninstall.sh](scripts/uninstall.sh)

```bash
curl -fsSLo uninstall.sh https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.sh
less uninstall.sh
bash ./uninstall.sh --keep-config --keep-cf
```

Windows PowerShell · [uninstall.ps1](scripts/uninstall.ps1)

```powershell
Invoke-WebRequest https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.ps1 -OutFile .\uninstall.ps1
Get-Content .\uninstall.ps1
.\uninstall.ps1 -KeepConfig -KeepCloudflared
```

</details>

## Compilar e contribuir

[Go 1.26.9](go.mod) · [iOS / watchOS](docs/ios_build_guide_en.md) · [Android](android/docs/build_environment.md) · [RPC](docs/ls_rpc_integration_notes.md) · [CONTRIBUTING.md](CONTRIBUTING.md) · [Segurança](SECURITY.md) · [Privacidade](PRIVACY.md)

Use as ferramentas Go compatíveis ou ative a seleção automática. `make test` cobre cmd e internal. `go test ./...` inclui web.

```bash
make build
go test ./...
python3 scripts/check-docs.py
```

[@MultigravityApp](https://x.com/MultigravityApp) · [Telegram](https://t.me/mgyapp) · [Kit de Mídia](https://github.com/GHSaiMo/multigravity-media-kit/blob/main/README_EN.md) · [WeChat](#wechat-group) · [☕](#sponsor)

---

<a id="community-ecosystem"></a>
## 🧩 Ecossistema da Comunidade

Além do gateway CLI oficial e leve `mgy`, desenvolvedores da comunidade criaram ferramentas complementares open-source independentes com base no [contrato oficial CLI v1 `--json`](docs/cli_json_contract.md):

- **[Multigravity Desktop](https://github.com/HelloWorldGitHub114/multigravity-desktop)** (por [@HelloWorldGitHub114](https://github.com/HelloWorldGitHub114) · MIT · [English README](https://github.com/HelloWorldGitHub114/multigravity-desktop/blob/main/README_EN.md) · [Releases](https://github.com/HelloWorldGitHub114/multigravity-desktop/releases/latest) · [Apresentação #176](https://github.com/GHSaiMo/antigravity-mobile/discussions/176))  
  Um cliente desktop leve com bandeja do sistema para o gateway oficial `mgy` (Tauri v2 + Rust + React). Reutiliza o binário oficial `mgy` e o diretório de dados `~/.multigravity` sem alterar a lógica central do gateway. Oferece permanência na bandeja (liberando o WebView automaticamente ao fechar a janela), execução sem janela de console com proteção contra processos órfãos, assunção em um clique de instâncias externas/serviços em segundo plano, pareamento por QR de alta definição com retorno em tempo real, revogação de dispositivos online/offline, logs ao vivo sanitizados, edição visual de `.env` por lista permitida, download do `mgy` em um clique (com verificação SHA-256), aceleração por proxy/mirror e localização completa em **20 idiomas** para interface e bandeja alinhada ao `mgy` (incluindo RTL para árabe/hebraico). Disponível para **Windows (x64)** (instalador e portátil), **macOS (Apple Silicon)** (`.dmg`) e **Linux (x64)** (`.deb` e `.AppImage`).

> ℹ️ Os projetos listados acima são mantidos de forma independente por contribuidores da comunidade e não são artefatos oficiais de lançamento deste repositório. Abra Issues ou sugestões diretamente no repositório do respectivo projeto.

---

<a id="telegram-group"></a>
## 💬 Comunidade & Feedback

### ✈️ Grupo Telegram (Global)

Entre no nosso grupo oficial do Telegram **[t.me/mgyapp](https://t.me/mgyapp)** para relatar bugs, sugerir recursos, conversar e acompanhar os lançamentos!

<a id="wechat-group"></a>
### 💬 Grupo de Usuários WeChat

Escaneie primeiro o QR Code abaixo no WeChat para adicionar como amigo e informe **`mgy`** na mensagem de solicitação para ser convidado ao **Grupo WeChat de usuários mgy**. Se não conseguir adicionar esta conta, expanda o QR Code alternativo abaixo:

<p align="center">
  <img src="images/wechat_group.jpg" alt="QR Code do grupo WeChat Multigravity (informe mgy para entrar no grupo)" width="260" />
</p>

<details>
  <summary>Não conseguiu adicionar? Ver QR Code alternativo do WeChat</summary>
  <p align="center">
    <img src="images/wechat_group_backup.jpg" alt="QR Code alternativo do WeChat Multigravity (informe mgy para entrar no grupo)" width="260" /><br/>
    <sub>Se a conta acima não puder ser adicionada, escaneie este QR Code alternativo e informe <b>mgy</b> na solicitação.</sub>
  </p>
</details>

---

<a id="sponsor"></a>
## ☕ Apoiar & Patrocinar

O **Multigravity** é totalmente gratuito, de código aberto, sem anúncios e sem paywalls nos recursos principais. Se ele economiza seu tempo no dia a dia, considere pagar um café ao autor no **Ko-fi** (PayPal / Visa / Mastercard, 0% de taxa da plataforma) ou no **Afdian** (WeChat Pay / Alipay) — todo apoio vai diretamente para custear a infraestrutura contínua:

- 🌐 **Pool global multirregional de relays zero-knowledge (`mgy-relay`)** e largura de banda VPS
- 🔔 **Relay de notificações push APNs**, infraestrutura Cloudflare e hospedagem do domínio oficial
- 🍎 **Assinatura anual do Apple Developer Program** (para distribuição oficial na iOS App Store e TestFlight)

<p align="center">
  <a href="https://ko-fi.com/multigravity">
    <img src="https://img.shields.io/badge/Ko--fi-Buy_me_a_coffee-0D9488?style=for-the-badge&logo=ko-fi&logoColor=white" alt="Apoie o Multigravity no Ko-fi" />
  </a>
  &nbsp;
  <a href="https://afdian.com/a/multigravity">
    <img src="https://img.shields.io/badge/Afdian-Sponsor_Multigravity-5E5CE6?style=for-the-badge&logo=afdian&logoColor=white" alt="Apoie o Multigravity no Afdian" />
  </a>
  <br />
  <a href="https://ko-fi.com/multigravity">https://ko-fi.com/multigravity</a> &nbsp;·&nbsp; <a href="https://afdian.com/a/multigravity">https://afdian.com/a/multigravity</a>
</p>

---

<a id="acknowledgments"></a>
## 🙏 Agradecimentos

A jornada do Multigravity desde a ideia inicial até um companheiro multiplataforma completo não teria sido possível sem a inspiração, o apoio comunitário e as contribuições dos seguintes parceiros:

- **[@k7airos](https://github.com/k7airos) (Akang · Fundador da comunidade «Zaozao Jishi / 早早集市»)**: Obrigado por construir e cultivar a comunidade técnica onde o Multigravity nasceu em setembro de 2026 — do primeiro protótipo nativo e lançamento inicial em código aberto aos primeiros testes reais e discussões de conectividade remota. Akang também enviou o primeiro Pull Request da comunidade neste repositório ([#1](https://github.com/GHSaiMo/antigravity-mobile/pull/1)), corrigindo o failover automático para endpoints Tailscale/VPN na rede móvel do iOS.
- **[@tuzkil](https://github.com/tuzkil) (BBB)**: Apoiador e testador inicial fundamental que contribuiu com ideias centrais de design para o E2EE das notificações push e o hub de agregação multi-nó (`mgy hub`), além de auditorias aprofundadas de arquitetura e fronteiras de segurança do Hub ([#54](https://github.com/GHSaiMo/antigravity-mobile/issues/54)).
- **[@SKBL5694](https://github.com/SKBL5694) (Baitouxiang / 白头像)**: Apoiador e coconstrutor inicial fundamental (contribuindo continuamente desde o PR [#2](https://github.com/GHSaiMo/antigravity-mobile/pull/2)), responsável por diversas investigações reais de bugs multiplataforma ([#126](https://github.com/GHSaiMo/antigravity-mobile/issues/126)–[#128](https://github.com/GHSaiMo/antigravity-mobile/issues/128)) e melhorias decisivas de estabilidade e recursos — incluindo a eliminação de travamentos ao digitar em conversas longas no iOS, aprimoramento do Post-Compact Rehydration com filtro por projeto, visualizador/alternador somente leitura de Lifecycle Hooks e correções na sincronização de permissões de notificação e cartões zumbis de Live Activity no iOS ([#4](https://github.com/GHSaiMo/antigravity-mobile/pull/4), [#95](https://github.com/GHSaiMo/antigravity-mobile/pull/95)–[#100](https://github.com/GHSaiMo/antigravity-mobile/pull/100), [#220](https://github.com/GHSaiMo/antigravity-mobile/pull/220), [#222](https://github.com/GHSaiMo/antigravity-mobile/pull/222), [#235](https://github.com/GHSaiMo/antigravity-mobile/pull/235), etc.).
- **[@iamtmac](https://github.com/iamtmac) (39)**: Apoiador e testador inicial fundamental que ajudou a depurar cenários reais desde novembro de 2026 — corrigindo a falha na aba de Plugins no mobile e adicionando compatibilidade com o índice de contas SQLite do Cockpit Tools v1.4 ([#5](https://github.com/GHSaiMo/antigravity-mobile/pull/5), [#6](https://github.com/GHSaiMo/antigravity-mobile/pull/6)) — e posteriormente fortaleceu a confiabilidade do backend em data races do Hub e migração de IP de nós, ordenação de sondagens Relay, consistência de cache do painel de cotas, detecção de instâncias inativas no Inspector e rotação de logs no Windows ([#224](https://github.com/GHSaiMo/antigravity-mobile/pull/224)–[#229](https://github.com/GHSaiMo/antigravity-mobile/pull/229)).
- **[@Miles0liu](https://github.com/Miles0liu) (Baiya)**: Contribuidor open-source essencial com melhorias amplas em toda a stack, com destaque para o polimento da **UX e dos detalhes de interação do frontend iOS** — incluindo o compositor em tela cheia in-place com visual de vidro fosco, menções `@` sensíveis ao cursor, proteção contra parada acidental após o envio, correções no botão de rolagem para o fim, modos de permissão por conversa, tradução sob demanda de etapas e raciocínio ao expandir, gesto de deslize a 120 Hz para revelar timestamps precisos e duração de resposta da IA, reordenação de conversas por arrastar e soltar, compatibilidade com iOS 18+, otimizações de renderização com `@Observable` e parametrização de build para autoassinatura — além de contribuições decisivas no motor de rascunhos sincronizados entre dispositivos, APIs personalizadas para o AI Assist, localização do Desktop/Web e endurecimento de concorrência, segurança e desempenho do gateway em Go.

Também agradecemos profundamente a **[todos os contribuidores de código aberto](https://github.com/GHSaiMo/antigravity-mobile/graphs/contributors)** que enviaram Pull Requests, relataram bugs, aprimoraram documentação e traduções ou compartilharam feedback na comunidade — cada contribuição ajuda o Multigravity a evoluir.

---

## 📄 Licença

Este projeto é licenciado sob a [Licença MIT](LICENSE). Issues e Pull Requests são muito bem-vindos!
