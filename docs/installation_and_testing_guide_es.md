# Guía de instalación, pruebas y operación de Multigravity (`mgy`)

> 🌐 [English](installation_and_testing_guide_en.md) | [简体中文](installation_and_testing_guide.md) | [繁體中文](installation_and_testing_guide_zh_hant.md) | [日本語](installation_and_testing_guide_ja.md) | [Türkçe](installation_and_testing_guide_tr.md) | [Tiếng Việt](installation_and_testing_guide_vi.md) | [한국어](installation_and_testing_guide_ko.md) | [Português (BR)](installation_and_testing_guide_pt_br.md) | [Русский](installation_and_testing_guide_ru.md) | **Español** | [Deutsch](installation_and_testing_guide_de.md) | [Français](installation_and_testing_guide_fr.md) | [Bahasa Indonesia](installation_and_testing_guide_id.md) | [ไทย](installation_and_testing_guide_th.md) | [Italiano](installation_and_testing_guide_it.md) | [Polski](installation_and_testing_guide_pl.md) | [العربية](installation_and_testing_guide_ar.md) | [Українська](installation_and_testing_guide_uk.md) | [עברית](installation_and_testing_guide_he.md) | [Bahasa Melayu](installation_and_testing_guide_ms.md)

Esta guía cubre el ciclo de vida completo de la pasarela de escritorio y servidor **Multigravity (`mgy`)** (versión estable actual: **`v1.4.0`**) en **macOS, Linux y Windows**, incluyendo instalación en una línea y actualización automática, estructura de configuración, flujos de verificación local, servicios en segundo plano, desinstalación limpia y solución de problemas.

---

## Índice

1. [Instalación en una línea, actualización automática y funcionamiento](#1-instalación-en-una-línea-actualización-automática-y-funcionamiento)
2. [Estructura de configuración y directorio de datos](#2-estructura-de-configuración-y-directorio-de-datos)
3. [Guía de verificación y pruebas locales](#3-guía-de-verificación-y-pruebas-locales)
4. [Desinstalación completa](#4-desinstalación-completa)
5. [Matriz oficial de archivos de lanzamiento](#5-matriz-oficial-de-archivos-de-lanzamiento)
6. [Preguntas frecuentes y solución de problemas](#6-preguntas-frecuentes-y-solución-de-problemas)

---

## 1. Instalación en una línea, actualización automática y funcionamiento

### 1.1 Comandos de instalación recomendados

Idiomas del instalador: English / 简体中文 / 日本語 · Bash `--lang en` · PowerShell `-Lang en` · `MGY_LANG`

Mantén el ordenador o servidor en línea con la sesión iniciada en la aplicación de escritorio de Antigravity. En equipos sin interfaz gráfica, inicia el servidor de la CLI. Abrir solo la interfaz de `agy` no basta. [Antigravity CLI](agy_cli_guide_en.md)

#### 🤖 Pedir a la IA del PC instalar (Recomendado)

Antigravity / Claude Code / Cursor / Codex · [install.md](https://multigravity.app/install.md) / [SKILL.md](../skills/multigravity-setup/SKILL.md)

```text
Lee https://multigravity.app/install.md e instala Multigravity (mgy) como servicio en segundo plano en este equipo y muéstrame el código QR o enlace de vinculación.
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

#### 📦 Gestores de paquetes (Opcional)

- Opcional · macOS / Linux ([Homebrew](https://github.com/GHSaiMo/homebrew-tap))　`brew install GHSaiMo/tap/mgy`
- Opcional · Windows x64 ([WinGet](https://github.com/microsoft/winget-pkgs/tree/master/manifests/g/GHSaiMo/Multigravity))　`winget install GHSaiMo.Multigravity`

**[Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)** · Para el día a día usa la versión estable. Consulta los archivos de cada prueba en la página Beta. En iOS usa TestFlight. La disponibilidad depende del grupo.

```bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash -s -- --beta
```

```powershell
.\install.ps1 -Beta
```

#### 🔄 Actualizar instalaciones existentes

En instalaciones independientes, `mgy update` busca una versión estable más reciente y `mgy update --beta` una beta. Una beta más reciente no vuelve automáticamente a una versión anterior. Espera a la siguiente estable o haz una copia y comprueba la compatibilidad antes de volver manualmente. Con Homebrew usa `brew upgrade mgy` y con WinGet usa `winget upgrade GHSaiMo.Multigravity`.

Haz una copia de seguridad de la configuración antes de volver a una versión anterior. Revisa la versión de destino y comprueba su compatibilidad. Sustituye una etiqueta existente en `mgy update <tag>` solo en instalaciones independientes. Para instalaciones con Homebrew usa `brew uninstall mgy` y para WinGet usa `winget uninstall GHSaiMo.Multigravity`.

#### 💻 Compilar e instalar desde el código fuente (Requiere Go 1.26.9)

Usa la versión de Go adecuada o la selección automática. `make test` cubre cmd e internal. `go test ./...` incluye web. [go.mod](../go.mod)

En una copia de trabajo limpia de la etiqueta deseada, obtén la versión directamente desde Git. En commits sin etiqueta usa una compilación de desarrollo. Estos comandos generan un binario local sin reemplazar la pasarela instalada.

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
# Desarrollo
go build -o ./mgy-dev ./cmd/gateway
go test ./...
```

---

### 1.2 Arquitectura del instalador

```mermaid
flowchart TD
    Start([Iniciar instalación]) --> CheckOS{"Detectar SO y arquitectura de CPU"}
    CheckOS -- macOS --> DetectMacArch["Apple Silicon (arm64) / Intel (amd64)"]
    CheckOS -- Linux --> DetectLinuxArch["Linux amd64 / arm64"]
    CheckOS -- Windows --> DetectWinArch["Windows x86_64"]

    DetectMacArch & DetectLinuxArch & DetectWinArch --> DetectProxy["Detectar proxy local y red"]
    DetectProxy --> Download["Descargar binario de arquitectura única y verificar"]
    Download -- Tiempo agotado / Error --> FallbackMirror["Cambio automático a espejo / binario Universal"]

    Download & FallbackMirror --> Extract["Instalar en ~/.local/bin/mgy"]
    Extract --> Security{"Configuración de seguridad del sistema"}
    Security -- macOS --> Codesign["Quitar cuarentena xattr + firma Ad-hoc"]
    Security -- Windows --> WinApps["Registrar en el PATH de usuario"]
    Security -- Linux --> Chmod["Aplicar chmod +x"]

    Codesign & WinApps & Chmod --> CheckEnv["Inicializar ~/.multigravity/.env"]
    CheckEnv --> Done([Instalación completada])
```

---

## 2. Estructura de configuración y directorio de datos

Toda la configuración, las credenciales y los registros de la pasarela residen en `~/.multigravity/` (`%USERPROFILE%\.multigravity\` en Windows; migra automáticamente el antiguo `~/.antigravity-mobile/`):

| Ruta | Propósito | Permisos |
| :--- | :--- | :--- |
| `~/.local/bin/mgy` | Binario unificado de la pasarela (con recursos Web/PWA integrados) | `0755` |
| `~/.multigravity/.env` | Configuración global de variables de entorno | `0600` |
| `~/.multigravity/admin_token` | Token secreto de administración (generado automáticamente en el primer inicio) | `0600` |
| `~/.multigravity/auth_salt` | Sal secreta de hash para los tokens de dispositivos vinculados | `0600` |
| `~/.multigravity/auth_store.json` | Registro de dispositivos autorizados (nombre, clave E2EE, idioma, actividad) | `0600` |
| `~/.multigravity/hub_*.json` | Estado y autorizaciones multihost de `mgy hub` / `mgy node` | `0600` |
| `~/.multigravity/logs/` | Registros rotativos del servicio en segundo plano (`service.log`) | `0755` |

### Variables de entorno principales (`~/.multigravity/.env`)

| Variable | Predeterminado | Descripción |
| :--- | :--- | :--- |
| `MULTIGRAVITY_PORT` | `58900` | Puerto principal de escucha HTTP / WebSocket |
| `MULTIGRAVITY_HOST` | `""` | Dirección de enlace (vacío = todas las interfaces IPv4; `127.0.0.1` = solo loopback) |
| `MGY_LANG` | automático | Idioma de la CLI y los registros (`en` / `zh` / `zh-Hant` / `ja` / `tr`) |
| `CF_TUNNEL_ENABLED` | `1` | Habilita el retransmisor público remoto (`0` desactiva el relay en la nube para entornos solo LAN/directo) |
| `APNS_ENABLED` | `1` | Habilita avisos push nativos APNs en iOS y actualizaciones remotas de Actividades en vivo |
| `MGY_PUSH_REDACT` | `0` | Configura `1` para ocultar títulos, comandos y rutas en el contenido de los avisos push |
| `MGY_PUSH_RICH_COMPLETION` | `0` | Configura `1` para mostrar el título de la conversación, el subtítulo con el recuento de pasos y una vista previa limpia de la respuesta final al completar tareas (se suprime cuando `MGY_PUSH_REDACT=1` está activo) |
| `MGY_PREVENT_SLEEP` | `1` | Evita la suspensión por inactividad durante tareas activas (permite apagar la pantalla; se libera tras 2 min de inactividad) |
| `MULTIGRAVITY_ENABLE_IPV6` | `0` | Habilita escucha dual-stack IPv4/IPv6 (consulta la [Guía de IPv6 directo](ipv6_direct_guide_en.md)) |
| `MGY_TLS_CERT` / `MGY_TLS_KEY` / `MGY_TLS_PORT` | vacío / `58943` | Cadena de certificados HTTPS nativa, clave privada y puerto TLS dedicado de la pasarela |
| `MGY_CUSTOM_RELAY_*` | vacío | Ajustes del retransmisor propio de conocimiento cero (consulta la [Guía de BYO-Relay](self_hosted_relay_guide_en.md)) |
| `MULTIGRAVITY_LOG_LEVEL` | `info` | Nivel de detalle de registros (`debug` / `info` / `warn` / `error`) |

---

## 3. Guía de verificación y pruebas locales

### Escenario 1: Instalación en línea limpia y comprobación de versión

Ejecuta los siguientes comandos por separado según necesites. Detén la instancia en primer plano antes de instalar el servicio. Usa una cuenta temporal o una máquina virtual para probar una instalación limpia.

```bash
mgy version
mgy service status
```

[Versión estable · v1.4.0](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [Beta · version.txt](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)

### Escenario 2: Primer inicio desde cero

Elige un método de instalación y deja `mgy` en ejecución en primer plano. Si el servicio ya está activo, pasa al emparejamiento. La retransmisión predeterminada no requiere configurar cloudflared a mano. El instalador puede descargarlo como respaldo.

Escanea el QR con la aplicación o abre en el navegador la dirección de la pasarela. El primer inicio en primer plano muestra un código si no hay dispositivos vinculados. Si caduca, no aparece o el servicio ya se ejecuta, comprueba `mgy service status` y ejecuta `mgy pair` en el equipo.

Abre una conversación en el equipo correcto. Si la lista está vacía, revisa el espacio de trabajo, la cuenta y la conexión. El código predeterminado es de un solo uso y dura 5 minutos. No compartas el QR ni el enlace.

El emparejamiento no requiere introducir la contraseña de Google en el móvil. Las sesiones con retransmisión se cifran de extremo a extremo entre tu dispositivo y tu pasarela. Vincula el móvil con tu pasarela. El cambio opcional de cuenta puede leer credenciales OAuth locales, renovarlas con Google y reiniciar Antigravity. El proveedor del modelo elegido puede procesar las solicitudes. [Privacidad](../PRIVACY.md) · [Seguridad](../SECURITY.md)

### Escenario 3: Prueba en red móvil 5G y escritorio web en PC
1. **Prueba con datos móviles**: Desactiva el Wi-Fi en el móvil (usa 5G/4G), escanea el código QR con Multigravity y comprueba que el indicador del relay remoto E2EE esté en verde en **Ajustes → Red**;
2. **Prueba en navegador de PC**: Abre `https://<8hex>.multigravity.app` en cualquier navegador de escritorio e introduce el código de vinculación de 6 caracteres para acceder al **Desktop Workbench E2EE completo (no PWA)** (añade `/?view=pwa` para previsualizar la vista móvil PWA);
3. **Comprobación contra degradación a texto plano**: Verifica que las peticiones sin cifrar a los endpoints de retransmisión sean rechazadas (`HTTP 426`).

### Escenario 4: CLI principal y servicio en segundo plano con inicio automático

Ejecuta los siguientes comandos por separado según necesites. Detén la instancia en primer plano antes de instalar el servicio. Usa una cuenta temporal o una máquina virtual para probar una instalación limpia.

- `mgy pair` · Genera un nuevo código QR y código de 6 caracteres válido durante 5 minutos (`-hub` para código Hub)
- `mgy list` · Lista los dispositivos móviles y web vinculados
- `mgy cockpit` · Configura los informes de cuota de Cockpit y la política de actualización de bajo riesgo
- `mgy hub scan` · Descubre hosts mgy en la LAN para la agregación en Hub multihost
- `mgy service install` · Registra e inicia el servicio en segundo plano
- `mgy service status` · Comprueba el estado del servicio y la sonda de salud local
- `mgy service logs -f` · Sigue en tiempo real `~/.multigravity/logs/service.log`
- `mgy service restart` · Reinicia el servicio tras actualizar o editar `.env`
- `mgy service uninstall` · Detiene y elimina el servicio en segundo plano

---

## 4. Desinstalación completa

> **Desinstalación** · Para quitar solo el servicio de inicio usa `mgy service uninstall`. Detén por separado los procesos en primer plano. Los scripts borran por defecto ajustes y vínculos y pueden detener otros túneles cloudflared. Descarga y revisa el script. Estos ejemplos conservan los ajustes y cloudflared. Con Homebrew usa `brew uninstall mgy` y con WinGet usa `winget uninstall GHSaiMo.Multigravity`.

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

Para eliminar también los ajustes y vínculos, omite ambas opciones de conservación únicamente después de hacer una copia de seguridad y revisar otros túneles. Conservar solo el motor puede no preservar una copia dentro del directorio de configuración.

Haz una copia de seguridad de la configuración antes de volver a una versión anterior. Revisa la versión de destino y comprueba su compatibilidad. Sustituye una etiqueta existente en `mgy update <tag>` solo en instalaciones independientes. Para instalaciones con Homebrew usa `brew uninstall mgy` y para WinGet usa `winget uninstall GHSaiMo.Multigravity`.

### Limpiar el PATH del shell (Opcional)
Edita `~/.zshrc` o `~/.bashrc` y elimina las líneas `# Multigravity CLI PATH` y `export PATH="$HOME/.local/bin:$PATH"` si ninguna otra herramienta utiliza `~/.local/bin`.

---

## 5. Matriz oficial de archivos de lanzamiento

**[v1.4.0](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/v1.4.0)** · 1 APK + 6 × `mgy` + `checksums.txt` · [release.yml](../.github/workflows/release.yml)

Solo puedes firmar el paquete si aparece `*-unsigned.ipa` en Assets de la Beta. Las versiones firmadas por ti carecen de avisos APNs oficiales y de actualizaciones remotas de Actividades en vivo. [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) · [iOS](ios_build_guide_en.md)

La versión de Google Play se actualiza en la tienda y utiliza el selector del sistema y avisos FCM estándar. Direct incluye actualizaciones en la aplicación, selector integrado y servicio dataSync en primer plano. El APK Beta es Direct. Son paquetes distintos. Para actualizar sobre la instalación actual deben coincidir el canal y la firma y permitirlo el código de versión. Direct v1.2.6 y anteriores tienen otra firma. Haz una copia antes de desinstalar y reinstalar una vez.

| Archivo | Plataforma de destino | Notas |
| :--- | :--- | :--- |
| `Multigravity-v1.4.0.apk` | Android | APK de lanzamiento Direct firmado con nuestra clave privada de release (compatible con actualizador SHA-256 integrado y Obtainium) |
| `checksums.txt` | SHA-256 | `shasum -a 256 <file>` / `Get-FileHash -Algorithm SHA256 <file>` |
| `multigravity-darwin-arm64.tar.gz` | macOS Apple Silicon | Binario de arquitectura única |
| `multigravity-darwin-amd64.tar.gz` | macOS Intel | Binario de arquitectura única |
| `multigravity-darwin-universal.tar.gz` | macOS Universal | Binario universal combinado arm64 + amd64 |
| `multigravity-linux-amd64.tar.gz` | Linux x86_64 | Soporte para escritorio, NAS y servidores sin interfaz gráfica |
| `multigravity-linux-arm64.tar.gz` | Linux ARM64 | Raspberry Pi, Oracle ARM, AWS Graviton |
| `multigravity-windows-amd64.zip` | Windows x86_64 | Contiene `mgy.exe` (Windows ARM64 sin pruebas queda excluido intencionadamente) |

---

## 6. Preguntas frecuentes y solución de problemas

Obtén los scripts desde el repositorio del proyecto. Si GitHub no está disponible, descarga el archivo de lanzamiento mediante una conexión de confianza y compara su SHA-256 con las sumas de comprobación oficiales. La suma de comprobación de un binario no autentica un script obtenido desde un espejo de terceros. [GitHub](https://github.com/GHSaiMo/antigravity-mobile/releases/latest)

### Q1: ¿Error `mgy: command not found` justo después de instalar?
Abre una nueva pestaña de terminal o recarga el perfil de tu shell (`source ~/.zshrc` o `source ~/.bashrc`).

### Q2: ¿Error `bind: address already in use` en el puerto `58900`?
Otra instancia de `mgy` (a menudo `mgy service`) ya está en ejecución. Compruébalo con `mgy service status` o `lsof -i :58900`, y ejecuta `mgy service stop` antes de iniciarlo en primer plano.

### Q3: ¿Aviso de Gatekeeper en macOS o permiso denegado en Linux tras copiar manualmente?
```bash
# macOS
xattr -d com.apple.quarantine ~/.local/bin/mgy
codesign -s - -f ~/.local/bin/mgy

# Linux
chmod +x ~/.local/bin/mgy
```

### Q4: ¿Caduca el emparejamiento por QR en el móvil o no conecta por red móvil 5G?
1. **Mismo Wi-Fi**: Comprueba que el aislamiento de clientes (AP isolation) del router esté desactivado y que macOS tenga concedido el permiso de Red local;
2. **Red móvil 5G**: Verifica que `mgy` esté en ejecución y muestre tu subdominio permanente (`https://<8hex>.multigravity.app`) sin `CF_TUNNEL_ENABLED=0`;
3. **Rutas remotas autohospedadas**: Consulta la [Guía de relay propio (BYO-Relay)](self_hosted_relay_guide_en.md) o la [Guía de IPv6 directo](ipv6_direct_guide_en.md).
