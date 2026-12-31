# Multigravity 📱✨

<p align="center">
  <a href="README.md">English</a> &nbsp;|&nbsp; <a href="README_ZH.md">简体中文</a> &nbsp;|&nbsp; <a href="README_ZH_HANT.md">繁體中文</a> &nbsp;|&nbsp; <a href="README_JA.md">日本語</a>
  <br />
  <sub><a href="README_TR.md">Türkçe</a> &nbsp;|&nbsp; <a href="README_VI.md">Tiếng Việt</a> &nbsp;|&nbsp; <a href="README_KO.md">한국어</a> &nbsp;|&nbsp; <a href="README_PT_BR.md">Português (BR)</a> &nbsp;|&nbsp; <a href="README_RU.md">Русский</a> &nbsp;|&nbsp; <b>Español</b> &nbsp;|&nbsp; <a href="README_DE.md">Deutsch</a> &nbsp;|&nbsp; <a href="README_FR.md">Français</a> &nbsp;|&nbsp; <a href="README_ID.md">Bahasa Indonesia</a> &nbsp;|&nbsp; <a href="README_TH.md">ไทย</a> &nbsp;|&nbsp; <a href="README_IT.md">Italiano</a> &nbsp;|&nbsp; <a href="README_PL.md">Polski</a> &nbsp;|&nbsp; <a href="README_AR.md">العربية</a> &nbsp;|&nbsp; <a href="README_UK.md">Українська</a> &nbsp;|&nbsp; <a href="README_HE.md">עברית</a> &nbsp;|&nbsp; <a href="README_MS.md">Bahasa Melayu</a></sub></p>

**Sigue trabajando con Antigravity cuando te alejes del escritorio.**

Multigravity es una aplicación independiente y de código abierto para Google Antigravity con licencia MIT. Revisa cambios desde el móvil, aprueba comandos desde la pantalla bloqueada o el Apple Watch y consulta en un widget las cuotas de cinco horas y de la semana.

**iOS 17+ · watchOS 11+ · Android 8.0+ · Web / PWA**

[App Store](https://apps.apple.com/app/id6835508934) · [Google Play](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity) · [Direct APK / Versión estable v1.4.0](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [TestFlight](https://testflight.apple.com/join/YM7f4aSK) · [multigravity.app](https://multigravity.app/es.html) · [Kit de medios](https://github.com/GHSaiMo/multigravity-media-kit/blob/main/README_EN.md)

> ¿Aún no tienes un equipo conectado? Prueba la demostración sin conexión en la aplicación.

<p align="center">
  <img src="images/es/hero.jpg" alt="Multigravity — El compañero móvil nativo para Google Antigravity" width="760" />
</p>

## ⚡ Inicio rápido

**1.** Mantén el ordenador o servidor en línea con la sesión iniciada en la aplicación de escritorio de Antigravity. En equipos sin interfaz gráfica, inicia el servidor de la CLI. Abrir solo la interfaz de `agy` no basta. [Antigravity CLI](docs/agy_cli_guide_en.md)

**2.** Elige un método de instalación y deja `mgy` en ejecución en primer plano. Si el servicio ya está activo, pasa al emparejamiento.

- **Pedir a la IA del PC instalar (Recomendado)** · Antigravity / Claude Code / Cursor / Codex · [install.md](https://multigravity.app/install.md) / [SKILL.md](skills/multigravity-setup/SKILL.md)

```text
Lee https://multigravity.app/install.md e instala Multigravity (mgy) como servicio en segundo plano en este equipo y muéstrame el código QR o enlace de vinculación.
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

**3.** Escanea el QR con la aplicación o abre en el navegador la dirección de la pasarela. El primer inicio en primer plano muestra un código si no hay dispositivos vinculados. Si caduca, no aparece o el servicio ya se ejecuta, comprueba `mgy service status` y ejecuta `mgy pair` en el equipo.

Abre una conversación en el equipo correcto. Si la lista está vacía, revisa el espacio de trabajo, la cuenta y la conexión. El código predeterminado es de un solo uso y dura 5 minutos. No compartas el QR ni el enlace.

> El emparejamiento no requiere introducir la contraseña de Google en el móvil. Las sesiones con retransmisión se cifran de extremo a extremo entre tu dispositivo y tu pasarela. [Seguridad](SECURITY.md) · [Privacidad](PRIVACY.md)

## ✨ Funciones principales

Multigravity conecta con tu espacio de trabajo por LAN, Tailscale, IPv6 o un retransmisor que puedes alojar tú. Incluye terminal PTY, Git Commit / Push, voz dúplex completa y Dynamic Island. Interfaz y avisos en 20 idiomas.

https://github.com/user-attachments/assets/826dfbeb-f7cc-4668-8bdb-9b7aa65a29d7

<details>
<summary>Capturas de pantalla</summary>

<table>
  <tr>
    <td align="center" valign="top" width="25%"><img src="images/es/screen_01_home_apns.jpg" alt="Vista general unificada y push nativo APNs" /><br/><b>Vista general y APNs</b><br/><sub>Alertas nativas APNs de aprobación, insignias de estado, tareas en segundo plano y barra de cuota 5h</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/es/screen_02_island_widget.jpg" alt="Dynamic Island y widgets de pantalla de inicio" /><br/><b>Dynamic Island y widgets</b><br/><sub>Estado compacto en Dynamic Island + widget 4×4 de cuotas y chats activos</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/es/screen_03_island_approval.jpg" alt="Aprobación en un toque desde Dynamic Island" /><br/><b>Aprobación en Dynamic Island</b><br/><sub>Mantén pulsado para expandir y Permitir o Denegar comandos críticos lejos del escritorio</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/es/screen_04_lockscreen_live.jpg" alt="Live Activity en pantalla bloqueada y APNs" /><br/><b>Live Activity en bloqueo</b><br/><sub>Seguimiento de pasos en vivo y botones Permitir/Denegar junto con APNs nativo</sub></td>
  </tr>
  <tr>
    <td align="center" valign="top" width="25%"><img src="images/es/screen_05_quota_accounts.jpg" alt="Cuotas en vivo y selector de cuentas" /><br/><b>Cuentas y cuotas</b><br/><sub>Medidores de ritmo 5h / semanal y cambio en un toque entre cuentas Ultra / Pro / Free</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/es/screen_06_token_history.jpg" alt="Mapa de calor de historial de tokens de 20 semanas" /><br/><b>Historial y gasto de tokens</b><br/><sub>Mapa de calor de 20 semanas, tasa de caché y desglose Gemini 4 Neon / Opus 5.5</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/es/screen_07_model_picker.jpg" alt="Selector de modelos de doble columna Gemini 4 Neon" /><br/><b>Selector en doble columna</b><br/><sub>Desliza para elegir Gemini 4 Neon (Extra/High), Orchestrator y Claude Opus 5.5</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/es/screen_08_cmd_approval.jpg" alt="Aprobación de seguridad para comandos críticos" /><br/><b>Puerta de aprobación segura</b><br/><sub>Resumen previo de solo lectura + vista previa exacta del comando con Permitir/Denegar</sub></td>
  </tr>
  <tr>
    <td align="center" valign="top" width="25%"><img src="images/es/screen_09_swarm_hive.jpg" alt="Grafo nativo de colmena Swarm Hive" /><br/><b>Colmena Swarm nativa</b><br/><sub>Topología `/teamwork` de nivel escritorio, abejas pixeladas y tablero compartido en vivo</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/es/screen_10_plan_mermaid.jpg" alt="Revisión de plan, Mermaid y Proceder" /><br/><b>Plan Mermaid y Proceder</b><br/><sub>Diagramas Mermaid offline + plan de implementación con botón Proceder en un toque</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/es/screen_11_workflow_subagents.jpg" alt="Subagentes multiagente en paralelo" /><br/><b>Flujos multiagente</b><br/><sub>Tarjetas de estado de subagentes en paralelo, conteo de pasos e inspección instantánea</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/es/screen_12_changes_diff.jpg" alt="Cambios de sesión y revisión de diff de código" /><br/><b>Cambios y diff de código</b><br/><sub>Cajón compacto de archivos modificados con delta de líneas y diffs inline</sub></td>
  </tr>
</table>

> Capturas de pantalla · Demo Mode · Antigravity 2.36.0

### 📱 Soporte nativo para plegable iPhone Duo

Diseñado específicamente para **iPhone Duo** e iOS 27.1+: la pantalla externa compacta adopta el riel lateral vertical nativo y el título de navegación centrado; al desplegarse en plano cambia a un espacio de trabajo proporcional de doble panel (`342pt`) con barra superior horizontal unificada; en **postura Libro a 90°**, el divisor se alinea directamente sobre el pliegue físico de la bisagra mediante `ReservedRegion (.division)`, mientras `ChatSessionStore` conserva flujos activos, borradores y posición de desplazamiento sin cortes al plegar, desplegar o rotar.

<p align="center">
  <img src="images/es/duo_showcase.jpg" alt="Multigravity para iPhone Duo — Riel externo compacto y espacio dividido alineado al pliegue" width="760" />
</p>

<table>
  <tr>
    <td align="center" valign="top" width="33%"><img src="images/es/duo_01_inner_workflow.jpg" alt="iPhone Duo desplegado en doble panel con subagentes en paralelo" /><br/><b>Desplegado · Subagentes</b><br/><sub>Barra lateral de 342pt + barra superior unificada: supervisa sesiones y cuota 5h junto a agentes paralelos</sub></td>
    <td align="center" valign="top" width="33%"><img src="images/es/duo_02_inner_mermaid.jpg" alt="iPhone Duo desplegado con plan Mermaid offline y Proceder" /><br/><b>Desplegado · Plan Mermaid</b><br/><sub>Revisa diagramas Mermaid oscuros offline y métricas en el lienzo amplio, luego toca Proceder</sub></td>
    <td align="center" valign="top" width="33%"><img src="images/es/duo_03_inner_step_plan.jpg" alt="iPhone Duo desplegado con tarjeta de plan de pasos y temporizador" /><br/><b>Desplegado · Plan de pasos</b><br/><sub>Listas de pasos en vivo de nivel escritorio, cronómetros de enfoque y tareas en segundo plano lado a lado</sub></td>
  </tr>
</table>

</details>

<details>
<summary>Más funciones</summary>

- **Launchpad de nuevo chat en dos estados y sincronización de modelos por cuenta**: Alterna con fluidez entre Foco Compacto y Exploración Expandida con comandos slash fijados, plantillas de prompts, lanzadores de flujos y atajos sincronizados entre dispositivos; sincroniza **preferencias de modelo primario y secundario por cuenta**.
- **Tarjeta de plan de pasos de nivel escritorio, KaTeX offline y editor en pantalla completa bajo demanda**: **Tarjetas de plan de pasos** nativas, filas de progreso `Working` expandibles, **editor en pantalla completa no destructivo**, **modos de ordenación de conversaciones**, **pausa automática al desplazar manualmente**, **índice completo de turnos, caché en disco** y decodificación de trayectorias >64 MiB; resaltado de sintaxis para más de 180 lenguajes, código inline de alto contraste en modo claro (`#D97706`), diffs inline palabra por palabra, **renderizado matemático KaTeX offline (con `mhchem` y fuentes integradas)**, autorreparación de Mermaid, **vistas previas HD de imágenes en dos niveles**, **tarjetas interactivas de artefactos HTML**, **MCP Apps (`ui://`) / Generative UI** con inyección de tema y vista previa de PDF bajo demanda.
- **Tarjetas de decisión interactivas, permisos por conversación y vista previa de diff de alto riesgo**: Soporte completo para `ask_question` de selección única y **múltiple**, aprobaciones de comandos críticos con encabezados de resumen y diffs plegables, **fijación de aprobaciones en Agent Inbox**, aprobaciones de escritura acotadas, **modos de permiso por conversación** (`Review` / `Auto` / `Turbo` con toque para alternar y selector deslizable), revocación de permisos de plugins y autorización en un clic para workspaces no confiables.
- **Aprobación de planes, cajón `/btw`, múltiples comandos slash y archivo**: Ejecución `Proceder` en un clic, **archivo de conversaciones**, ramificación Fork/Worktree, reversión de código y **múltiples comandos `/slash` ordenados** por mensaje; **cajón de ramificación `/btw` rediseñado con línea de árbol** e inserción en un toque al chat principal, además de vista previa al tocar píldoras `/skill`.
- **Ciclo de vida dinámico de flujos (`run_workflow`)**: Inicio rápido desde plantillas integradas; interceptación de scripts Python de orquestación con tarjetas de aprobación de seguridad; visualización en vivo de pipelines por etapas, cuadrículas de subagentes concurrentes que muestran el **modelo real en ejecución** de cada agente, logs de terminal y artefactos JSON estructurados. Salta directo a los detalles tocando las barras de estado activas.
- **Tablero Swarm y terminal en vivo**: Tablero colaborativo `/swarm` de nivel escritorio con paginación, **listas anidadas en Markdown y botón flotante para bajar al final**, además de **sesiones Swarm activas elevadas al principio con insignias animadas de abejas pixeladas**; flujo WebSocket nativo de terminal PTY, activación dinámica de servidores MCP, CRUD de Agent Memories y controles del subagente de navegador.
- **Automatizaciones alineadas al escritorio y centro global de tareas**: Crea automatizaciones con **Crear con prompt** o editor cron en todas las plataformas (burbujas de prompts programados plegadas por defecto, toque para expandir, respaldo local offline y botón «Ejecutar ahora»); supervisa tareas globales en segundo plano con seguimiento en vivo de logs de terminal.
- **Llamadas de voz en tiempo real, dictado y narración**: Protocolo de voz full-duplex de Antigravity compatible con todas las plataformas (iOS incluye cancelación de eco acústico / AEC por hardware); dictado en streaming, narración por audio de respuestas, subtítulos en vivo, interrupción conversacional natural y reproducción a múltiples velocidades.
- **Desglose de contexto en tiempo real, resumen de tokens y rendimiento**: La barra superior del chat muestra anillos de uso de contexto en vivo, **inspección de desglose con saltos clicables a los 3 pasos de mayor consumo**, resúmenes de tokens por sesión, avisos de límite de compactación y tasas `TTFT / TPS`, con tarjetas automáticas de rescate `/compact` en un toque cerca del límite.
- **Widgets completos de cuotas y chats activos + Live Activities en CarPlay (iOS)**: Suite completa de WidgetKit con `QuotaStatusWidget` (`Inline` / `Circular` / `Rectangular` / `Small`–`ExtraLarge`) y **`AgentStatusWidget` (Chats activos `Small`–`Large`)** en iPhone, iPad, StandBy, widgets de CarPlay en iOS 26 y escritorio macOS — mostrando saldos 5h/7d en vivo, cuentas regresivas de reinicio, actualización en un toque y estado multisesión; CarPlay Dashboard y Apple Watch Smart Stack también muestran pasos en vivo de alto contraste en dos filas y alertas de aprobación.
- **Gestión de código y workspaces**: Filtrado inline de proyectos/chats en la lista principal, creación de workspaces locales, **clonación rediseñada de repositorios de GitHub con selector de carpeta local, `mkdir`, progreso asíncrono y registro automático**, búsqueda de texto completo instantánea en conversaciones (SQLite FTS5), exportación a Markdown, diffs en `Changes`, `git status` rápido en caché + `Commit & Push` nativo y gestión de ramas. La lista y las burbujas muestran automáticamente **píldoras de estado de PRs de GitHub en vivo y ventanas de detalle**, junto con comandos `/slash`, guía de gestos y paneles de salud de MCP/skills.
- **Cursor multidispositivo y periféricos físicos**: El motor Follow-Me arbitra de forma inteligente la sesión activa entre escritorio y móvil. La integración de hardware en `integrations/yoooclaw/` permite que botones vestibles push-to-talk inyecten voz directamente en la sesión activa.

</details>

## 📊 Multigravity: Widgets de Cuota Google Antigravity para iOS y Android (5 Horas y Semanal)

Multigravity incluye **widgets nativos para la pantalla de inicio y de bloqueo** en **iOS** (`WidgetKit`: pantalla de bloqueo, StandBy, iPad, CarPlay y complicaciones de Apple Watch) y **Android**:

- **Control en vivo de 5 horas y cuota semanal:** Consulta el porcentaje restante de Gemini y Claude, la cuenta regresiva de reinicio y el ritmo de consumo sin abrir la app.
- **Alertas proactivas:** Recibe avisos push de cuota baja (`≤20%` / `≤5%`) y reinicios anticipados en español.
- **Modelo local-first:** En uso normal, la pasarela `mgy` se conecta directamente al Antigravity ya iniciado en tu equipo por LAN, Tailscale, IPv6 o relay cifrado de extremo a extremo (`mgy-e2ee-v1`), sin iniciar sesión con Google en el teléfono. [Guía de Widgets de Cuota](https://multigravity.app/es-quota-widget.html) · [Seguridad y E2EE](https://multigravity.app/es-security.html)

## 🔔 Multigravity: Aprobaciones en Pantalla de Bloqueo y Dynamic Island + Google Antigravity `/swarm`

Supervisa tareas multiagente `/swarm` de Google Antigravity y aprueba comandos de terminal desde **iPhone, iPad, Apple Watch y Android** sin abrir escritorios remotos (VNC/RDP) ni SSH/tmux móvil:

- **Aprobación en un toque en Pantalla de Bloqueo, Dynamic Island y Apple Watch:** Recibe notificaciones APNs/FCM al instante aunque la app esté en segundo plano, revisa el comando y el diff y autoriza o rechaza sin perder la conexión.
- **Panel nativo `/swarm` (vista dividida en iPad y plegables):** Consulta el coordinador, el estado de cada worker paralelo y los modelos reales en ejecución, y entra al detalle de cualquier subagente con un toque.
- **Sesión remota sin cortes:** Host Sleep Guard evita la suspensión del equipo mientras hay tareas activas y el relay `mgy-e2ee-v1` mantiene la conexión estable al cambiar entre Wi-Fi y datos móviles. [Guía de `/swarm` y Aprobaciones](https://multigravity.app/es-swarm-mobile.html) · [App Oficial vs Multigravity](https://multigravity.app/es-mobile-guide.html)

## ❓ Preguntas frecuentes (FAQ)

**¿Puedo apagar el ordenador?**

El espacio de trabajo local requiere un equipo en línea. Google Remote Agents puede seguir en la nube con el ordenador apagado. Google Remote Control conecta con un equipo en línea mediante WebRTC cifrado, directamente o por retransmisión. [Remote Control](https://antigravity.google/docs/remote-control/)

**¿Tengo que iniciar sesión en Google en el móvil?**

Vincula el móvil con tu pasarela. El cambio opcional de cuenta puede leer credenciales OAuth locales, renovarlas con Google y reiniciar Antigravity. El proveedor del modelo elegido puede procesar las solicitudes.

Si activas los avisos, el servicio de retransmisión procesa brevemente el contenido antes de que Apple o Google lo entregue. La ocultación estricta está desactivada de forma predeterminada. Configura `MGY_PUSH_REDACT=1` o desactiva los avisos. Los servicios de IA externos y webhooks reciben los datos configurados. [Seguridad](SECURITY.md) · [Privacidad](PRIVACY.md)

**¿Por qué falla el envío de 100 MiB fuera de casa?**

La conexión directa admite 200 MiB por archivo de forma predeterminada y se puede ajustar. Por retransmisión se aplica el menor valor entre 64 MiB y el límite configurado. El cliente, el tipo de archivo y el servicio de destino pueden imponer otros límites.

**¿Qué versión uso?**

Para el día a día usa la versión estable. Consulta los archivos de cada prueba en la página Beta. En iOS usa TestFlight. La disponibilidad depende del grupo. [Versión estable](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) · [TestFlight](https://testflight.apple.com/join/YM7f4aSK)

- **iOS** · Solo puedes firmar el paquete si aparece `*-unsigned.ipa` en Assets de la Beta. Las versiones firmadas por ti carecen de avisos APNs oficiales y de actualizaciones remotas de Actividades en vivo.
- **Android** · La versión de Google Play se actualiza en la tienda y utiliza el selector del sistema y avisos FCM estándar. Direct incluye actualizaciones en la aplicación, selector integrado y servicio dataSync en primer plano. El APK Beta es Direct. Son paquetes distintos. Para actualizar sobre la instalación actual deben coincidir el canal y la firma y permitirlo el código de versión. Direct v1.2.6 y anteriores tienen otra firma. Haz una copia antes de desinstalar y reinstalar una vez.
- **Beta** · El precalentamiento de la ventana de cinco horas está desactivado por defecto. Al activarlo se envía una solicitud que puede consumir cuota.

## Google Antigravity Mobile y Remote Control Oficial vs Multigravity

Comparación de aplicaciones nativas. El acceso depende también de la red, la región de la tienda y las políticas de la organización. · 2026-12-26

| Característica | Google Antigravity Mobile (Oficial) | Multigravity (Gratis · MIT Nativo) |
| :--- | :--- | :--- |
| **Plataformas y OS** | iOS / iPadOS 26+ · Android 14+ (móviles, plegables, tabletas; idioma del dispositivo) | iOS 17+ · iPadOS 17+ · watchOS 11+ · Android 8.0+ · Web / PWA (20 idiomas) |
| **Control remoto y aprobaciones** | Aprobaciones, respuestas en avisos Android, diffs, vista previa localhost, dictado y Swarm; Remote Agents en la nube con PC apagado | Aprobaciones con un toque desde pantalla bloqueada y Dynamic Island (APNs / FCM), Apple Watch, diffs, localhost y `/swarm` Hive |
| **Cuotas y herramientas locales** | [Resumen de Google](https://antigravity.google/docs/mobile/overview/) · [Workflows](https://antigravity.google/docs/mobile/workflows/) | Widgets de cuota 5h/semanal (cuota activa local, reserva bajo demanda, cambio automático desactivado por defecto), envío programado, PTY, Git Commit / Push y Live Voice |
| **Conexión y regiones** | Google Cloud / WebRTC cifrado; restricciones en EEE, Reino Unido y Suiza; sin Gemini Enterprise | Pasarela local `mgy` por LAN, Tailscale, IPv6 o relé `mgy-e2ee-v1` / propio; funciona en EEE, Reino Unido, Suiza y Enterprise ([Comparativa completa](https://multigravity.app/es-mobile-guide.html)) |

Google restringe sus aplicaciones nativas en el EEE, Reino Unido y Suiza. Gemini Enterprise no es compatible en móvil. Las cuentas aptas de Gemini Team y Workspace de pago por uso pueden requerir autorización del administrador. La web tiene condiciones propias. [Google](https://antigravity.google/docs/mobile/overview/) · [Web](https://antigravity.google/docs/settings/)

## 🛠️ Comandos CLI y configuración

**macOS** · Apple Silicon / Intel / Universal　**Linux / NAS** · x86_64 / ARM64　**Windows** · x64

[Versión estable · checksums.txt](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [Instalación y diagnóstico](docs/installation_and_testing_guide_es.md) · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) · [AI · mgy](skills/multigravity-setup/SKILL.md)

En instalaciones independientes, `mgy update` busca una versión estable más reciente y `mgy update --beta` una beta. Una beta más reciente no vuelve automáticamente a una versión anterior. Espera a la siguiente estable o haz una copia y comprueba la compatibilidad antes de volver manualmente. Con Homebrew usa `brew upgrade mgy` y con WinGet usa `winget upgrade GHSaiMo.Multigravity`.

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
<summary>🏛️ Vista general de la arquitectura</summary>

```text
iOS / watchOS / Android / Web
  ↳ LAN · Tailscale · IPv6 · HTTPS
  ↳ Relay (mgy-e2ee-v1)
      → mgy → ConnectRPC → Antigravity
```

La retransmisión predeterminada no requiere configurar cloudflared a mano. El instalador puede descargarlo como respaldo.

```bash
mgy service install  # Registra el servicio en segundo plano con inicio automático (Windows Task Scheduler / macOS launchd / Linux systemd)
mgy service status   # Inspecciona estado y logs del servicio (admite start / stop / restart / logs -f / uninstall)
mgy pair             # Genera un nuevo código QR de vinculación (admite -copy / -uri / -hub para un código Hub de 6 caracteres)
mgy hub              # Inicia el Hub multihost (escanea hosts mgy en LAN automáticamente; admite -headless)
mgy hub pair <name>  # Vincula un host mgy detectado en LAN con un código de confirmación de 6 caracteres
mgy cockpit          # Configura el servicio de reportes Cockpit y el token de acceso
mgy cloudflare       # Configura el túnel de Cloudflare (alias: mgy cf)
mgy list             # Lista los dispositivos vinculados
mgy help             # Muestra la lista completa de comandos y opciones de inicio
```

- **Ruta de configuración predeterminada**: `~/.multigravity/.env` (migra automáticamente el antiguo `~/.antigravity-mobile/`).
- **Documentación avanzada**: Explora el [Centro de documentación](docs/README.md) — incluyendo [Guía de integración y solución de problemas de Antigravity CLI (`agy`)](docs/agy_cli_guide_en.md), [Guía de relay propio (BYO-Relay)](docs/self_hosted_relay_guide_en.md), [Guía de IPv6 directo](docs/ipv6_direct_guide_en.md), [Guía de Hub multihost](docs/hub_guide_en.md), [Guía de instalación y operación](docs/installation_and_testing_guide_es.md), [Guía de compilación iOS](docs/ios_build_guide_en.md) y [Notas de integración RPC de `language_server`](docs/ls_rpc_integration_notes.md).

</details>

<details>
<summary>Desinstalación</summary>

> **Desinstalación** · Para quitar solo el servicio de inicio usa `mgy service uninstall`. Detén por separado los procesos en primer plano. Los scripts borran por defecto ajustes y vínculos y pueden detener otros túneles cloudflared. Descarga y revisa el script. Estos ejemplos conservan los ajustes y cloudflared. Con Homebrew usa `brew uninstall mgy` y con WinGet usa `winget uninstall GHSaiMo.Multigravity`.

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

## Compilación y contribuciones

[Go 1.26.9](go.mod) · [iOS / watchOS](docs/ios_build_guide_en.md) · [Android](android/docs/build_environment.md) · [RPC](docs/ls_rpc_integration_notes.md) · [CONTRIBUTING.md](CONTRIBUTING.md) · [Seguridad](SECURITY.md) · [Privacidad](PRIVACY.md)

Usa la versión de Go adecuada o la selección automática. `make test` cubre cmd e internal. `go test ./...` incluye web.

```bash
make build
go test ./...
python3 scripts/check-docs.py
```

[@MultigravityApp](https://x.com/MultigravityApp) · [Telegram](https://t.me/mgyapp) · [Kit de medios](https://github.com/GHSaiMo/multigravity-media-kit/blob/main/README_EN.md) · [WeChat](#wechat-group) · [☕](#sponsor)

---

<a id="community-ecosystem"></a>
## 🧩 Ecosistema de la comunidad

Además del ligero gateway CLI oficial `mgy`, desarrolladores de la comunidad han creado herramientas complementarias de código abierto basadas en el [contrato oficial CLI v1 `--json`](docs/cli_json_contract.md):

- **[Multigravity Desktop](https://github.com/HelloWorldGitHub114/multigravity-desktop)** (por [@HelloWorldGitHub114](https://github.com/HelloWorldGitHub114) · MIT · [English README](https://github.com/HelloWorldGitHub114/multigravity-desktop/blob/main/README_EN.md) · [Releases](https://github.com/HelloWorldGitHub114/multigravity-desktop/releases/latest) · [Presentación #176](https://github.com/GHSaiMo/antigravity-mobile/discussions/176))  
  Cliente ligero con interfaz gráfica y bandeja del sistema para el gateway oficial `mgy` (Tauri v2 + Rust + React). Reutiliza íntegramente el binario oficial `mgy` y el directorio `~/.multigravity` sin modificar la lógica central del gateway. Incluye permanencia en la bandeja (liberando el WebView al cerrar la ventana), gestión de procesos sin ventana de consola con limpieza de procesos huérfanos, toma de control en un clic de instancias externas o servicios en segundo plano, emparejamiento QR en alta definición con estado en vivo, revocación de dispositivos en línea/sin conexión, registros en vivo redactados, edición visual de `.env` con lista blanca, descarga de `mgy` en un clic (verificada con SHA-256), aceleración por proxy/mirror y localización en **20 idiomas** para interfaz y bandeja alineada con `mgy` (incluido RTL para árabe y hebreo). Ofrece paquetes para **Windows (x64)** (instalador y portable), **macOS (Apple Silicon)** (`.dmg`) y **Linux (x64)** (`.deb` y `.AppImage`).

> ℹ️ Los proyectos aquí listados son mantenidos de forma independiente por miembros de la comunidad y no constituyen lanzamientos oficiales de este repositorio. Reporta incidencias o sugerencias directamente en el repositorio de cada proyecto.

---

<a id="telegram-group"></a>
## 💬 Comunidad y comentarios

### ✈️ Grupo de Telegram (Global)

Únete a nuestro grupo oficial de Telegram **[t.me/mgyapp](https://t.me/mgyapp)** para reportar errores, sugerir funciones, debatir y recibir avisos de nuevas versiones.

<a id="wechat-group"></a>
### 💬 Grupo de usuarios en WeChat

Escanea primero el código QR a continuación en WeChat para agregar como amigo e incluye **`mgy`** en la nota de solicitud para que te inviten al **Grupo de usuarios mgy en WeChat**. Si no puedes agregar esta cuenta, despliega el código QR de respaldo abajo:

<p align="center">
  <img src="images/wechat_group.jpg" alt="Código QR del grupo de WeChat de Multigravity (indica mgy para unirte al grupo)" width="260" />
</p>

<details>
  <summary>¿No puedes agregar esta cuenta? Mostrar código QR de WeChat de respaldo</summary>
  <p align="center">
    <img src="images/wechat_group_backup.jpg" alt="Código QR de WeChat de respaldo de Multigravity (indica mgy para unirte al grupo)" width="260" /><br/>
    <sub>Si no puedes agregar la cuenta anterior, escanea este código de respaldo e incluye <b>mgy</b> en la nota de solicitud.</sub>
  </p>
</details>

---

<a id="sponsor"></a>
## ☕ Patrocinar y apoyar

**Multigravity** es completamente gratuito, de código abierto, sin anuncios y sin muros de pago en sus funciones principales. Si te ahorra tiempo en tu flujo de trabajo diario, considera invitar un café al autor en **Ko-fi** (PayPal / Visa / Mastercard, 0% de comisión de plataforma) o en **Afdian** (WeChat Pay / Alipay) — todo el apoyo se destina directamente a cubrir los costos continuos de infraestructura:

- 🌐 **Pool global multirregión de relays de conocimiento cero (`mgy-relay`)** y ancho de banda VPS
- 🔔 **Relay de notificaciones push APNs**, infraestructura de Cloudflare y alojamiento del dominio web
- 🍎 **Membresía anual del Apple Developer Program** (para la distribución oficial en iOS App Store y TestFlight)

<p align="center">
  <a href="https://ko-fi.com/multigravity">
    <img src="https://img.shields.io/badge/Ko--fi-Buy_me_a_coffee-0D9488?style=for-the-badge&logo=ko-fi&logoColor=white" alt="Apoya a Multigravity en Ko-fi" />
  </a>
  &nbsp;
  <a href="https://afdian.com/a/multigravity">
    <img src="https://img.shields.io/badge/Afdian-Sponsor_Multigravity-5E5CE6?style=for-the-badge&logoColor=white" alt="Patrocina a Multigravity en Afdian" />
  </a>
  <br />
  <a href="https://ko-fi.com/multigravity">https://ko-fi.com/multigravity</a> &nbsp;·&nbsp; <a href="https://afdian.com/a/multigravity">https://afdian.com/a/multigravity</a>
</p>

---

<a id="acknowledgments"></a>
## 🙏 Agradecimientos

El camino de Multigravity desde la chispa inicial hasta convertirse en un compañero multiplataforma completo no habría sido posible sin la inspiración, el apoyo comunitario y las contribuciones de los siguientes compañeros:

- **[@k7airos](https://github.com/k7airos) (Akang · Fundador de la comunidad «Zaozao Jishi / 早早集市»)**: Gracias por crear y mantener la comunidad técnica donde nació la idea de Multigravity en septiembre de 2026 — desde el primer prototipo nativo y el lanzamiento inicial de código abierto hasta las primeras pruebas reales y debates sobre conectividad remota. Akang también envió el primer Pull Request comunitario de este repositorio ([#1](https://github.com/GHSaiMo/antigravity-mobile/pull/1)), resolviendo el cambio automático a endpoints Tailscale/VPN bajo red móvil en iOS.
- **[@tuzkil](https://github.com/tuzkil) (BBB)**: Temprano colaborador de pruebas y apoyo clave que aportó ideas esenciales de diseño para el cifrado E2EE de notificaciones push y el hub de agregación multinodo (`mgy hub`), además de realizar auditorías profundas sobre la arquitectura y los límites de seguridad del Hub ([#54](https://github.com/GHSaiMo/antigravity-mobile/issues/54)).
- **[@SKBL5694](https://github.com/SKBL5694) (Baitouxiang / 白头像)**: Temprano colaborador y co-constructor clave (contribuyendo de forma continua desde el PR [#2](https://github.com/GHSaiMo/antigravity-mobile/pull/2)), autor de numerosos diagnósticos reales multiplataforma ([#126](https://github.com/GHSaiMo/antigravity-mobile/issues/126)–[#128](https://github.com/GHSaiMo/antigravity-mobile/issues/128)) y de mejoras decisivas de estabilidad y funcionalidad — como eliminar la latencia al escribir en conversaciones largas en iOS, reforzar Post-Compact Rehydration con filtrado por proyecto, añadir el visor y conmutador de solo lectura para Lifecycle Hooks, y resolver la sincronización de permisos de notificación y tarjetas zombi de Live Activity en iOS ([#4](https://github.com/GHSaiMo/antigravity-mobile/pull/4), [#95](https://github.com/GHSaiMo/antigravity-mobile/pull/95)–[#100](https://github.com/GHSaiMo/antigravity-mobile/pull/100), [#220](https://github.com/GHSaiMo/antigravity-mobile/pull/220), [#222](https://github.com/GHSaiMo/antigravity-mobile/pull/222), [#235](https://github.com/GHSaiMo/antigravity-mobile/pull/235), etc.).
- **[@iamtmac](https://github.com/iamtmac) (39)**: Temprano colaborador de pruebas y apoyo clave que ayudó a depurar casos reales desde noviembre de 2026 — corrigiendo el fallo de la pestaña de Plugins en móvil y añadiendo soporte para el índice de cuentas SQLite de Cockpit Tools v1.4 ([#5](https://github.com/GHSaiMo/antigravity-mobile/pull/5), [#6](https://github.com/GHSaiMo/antigravity-mobile/pull/6)) — y reforzó después la fiabilidad del backend en condiciones de carrera del Hub y migración de IP de nodos, ordenación de sondas Relay, coherencia de caché del panel de cuotas, detección de instancias inactivas en Inspector y rotación de registros en Windows ([#224](https://github.com/GHSaiMo/antigravity-mobile/pull/224)–[#229](https://github.com/GHSaiMo/antigravity-mobile/pull/229)).
- **[@Miles0liu](https://github.com/Miles0liu) (Baiya)**: Colaborador clave de código abierto que ha impulsado amplias mejoras en toda la pila y, en especial, en el refinamiento de la **UX y los detalles de interacción del frontend de iOS** — incluyendo el compositor a pantalla completa in situ con estilo vidrio esmerilado, menciones `@` sensibles al cursor, protección contra detención accidental tras enviar, correcciones del botón de desplazamiento al final, modos de permiso por conversación, traducción bajo demanda de pasos y razonamiento al expandir, marcas de tiempo y duración de respuesta de IA con deslizamiento lateral a 120 Hz, ordenación de conversaciones mediante arrastrar y soltar, compatibilidad con iOS 18+, optimizaciones de renderizado con `@Observable` y parametrización para compilación autofirmada — además de contribuir decisivamente al motor de borradores sincronizados entre dispositivos, APIs personalizadas para AI Assist, localización de Desktop/Web y endurecimiento de concurrencia, seguridad y rendimiento del gateway en Go.

También agradecemos profundamente a **[todos los colaboradores de código abierto](https://github.com/GHSaiMo/antigravity-mobile/graphs/contributors)** que han enviado Pull Requests, reportado errores, mejorado la documentación y traducciones o compartido comentarios en la comunidad: cada aportación impulsa el crecimiento de Multigravity.

---

## 📄 Licencia

Este proyecto está licenciado bajo la [Licencia MIT](LICENSE). ¡Los Issues y Pull Requests son bienvenidos!
