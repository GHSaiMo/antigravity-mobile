package e2ee

import (
	"bytes"
	"compress/flate"
	"context"
	"crypto/cipher"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/i18n"
	"github.com/gorilla/websocket"
)

func resolveE2EERequestLang(r *http.Request) string {
	if r == nil {
		return i18n.LangEn
	}
	if explicit := strings.TrimSpace(r.Header.Get("X-Mgy-Lang")); explicit != "" {
		if norm := i18n.NormalizeLang(explicit); norm != "" {
			return norm
		}
	}
	if c, err := r.Cookie("mgy_lang"); err == nil && c != nil {
		if norm := i18n.NormalizeLang(c.Value); norm != "" {
			return norm
		}
	}
	if al := strings.TrimSpace(r.Header.Get("Accept-Language")); al != "" {
		for _, part := range strings.Split(al, ",") {
			tag := strings.TrimSpace(strings.SplitN(part, ";", 2)[0])
			if norm := i18n.NormalizeLang(tag); norm != "" {
				return norm
			}
		}
	}
	return i18n.LangEn
}

func relayPayloadTooLargeMessage(r *http.Request) string {
	lang := resolveE2EERequestLang(r)
	return i18n.T20For(
		lang,
		"当前通过中继连接，单文件上限 64MB（局域网直连最高支持 200MB）",
		"目前透過中繼連線，單檔案上限 64MB（區域網路直連最高支援 200MB）",
		"Connected via relay: 64 MB per-file limit (up to 200 MB over direct LAN).",
		"リレー経由で接続中です。1 ファイルの上限は 64MB です（LAN 直接接続時は最大 200MB）。",
		"Aktarım üzerinden bağlı: dosya başına 64 MB sınırı (doğrudan LAN bağlantısında en fazla 200 MB).",
		"Đang kết nối qua Relay: giới hạn 64 MB mỗi tệp (tối đa 200 MB qua mạng LAN trực tiếp).",
		"릴레이 연결 중에는 파일당 64 MB 제한이 적용됩니다 (LAN 직접 연결 시 최대 200 MB).",
		"Conectado via relay: limite de 64 MB por arquivo (até 200 MB via LAN direta).",
		"Подключение через Relay: лимит 64 МБ на файл (до 200 МБ при прямом подключении по LAN).",
		"Conectado por relay: límite de 64 MB por archivo (hasta 200 MB por LAN directa).",
		"Über Relay verbunden: Limit von 64 MB pro Datei (bis zu 200 MB über direktes LAN).",
		"Connecté via Relay : limite de 64 Mo par fichier (jusqu'à 200 Mo en LAN direct).",
		"Terhubung melalui Relay: batas 64 MB per file (hingga 200 MB melalui LAN langsung).",
		"เชื่อมต่อผ่าน Relay: จำกัดขนาดไฟล์ละ 64 MB (สูงสุด 200 MB เมื่อเชื่อมต่อ LAN โดยตรง)",
		"Connesso tramite Relay: limite di 64 MB per file (fino a 200 MB su LAN diretta).",
		"Połączono przez Relay: limit 64 MB na plik (do 200 MB w bezpośredniej sieci LAN).",
		"متصل عبر Relay: الحد الأقصى 64 MB لكل ملف (حتى 200 MB عبر اتصال LAN المباشر).",
		"Підключено через Relay: обмеження 64 МБ на файл (до 200 МБ через пряму LAN).",
		"מחובר דרך Relay: מגבלת 64 MB לקובץ (עד 200 MB בחיבור LAN ישיר).",
		"Disambungkan melalui Relay: had 64 MB setiap fail (sehingga 200 MB melalui LAN terus).",
	)
}

func buildRelayResponseTooLargeBody(r *http.Request) []byte {
	lang := resolveE2EERequestLang(r)
	msg := i18n.T20For(
		lang,
		"文件超过中继 64MB 限制：免费中继带宽由大家共享，为避免大文件占满通道影响消息响应，请切换局域网或 VPN 直连后预览或下载，感谢理解。",
		"檔案超過中繼 64MB 限制：免費中繼頻寬由大家共享，為避免大檔案佔滿通道影響訊息回應，請切換區域網路或 VPN 直連後預覽或下載，感謝理解。",
		"File exceeds the 64 MB relay limit. Free relay bandwidth is shared by all users—please switch to LAN or VPN direct connection to preview or download large files.",
		"ファイルが中継の 64MB 上限を超えています。無料中継帯域は全ユーザーで共有されるため、大容量ファイルは LAN または VPN 直接接続でプレビュー・ダウンロードしてください。",
		"Dosya 64 MB aktarım sınırını aşıyor. Ücretsiz aktarım bant genişliği tüm kullanıcılarla paylaşılır; büyük dosyalar için lütfen LAN veya VPN doğrudan bağlantısına geçin.",
		"Tệp vượt quá giới hạn 64 MB của Relay. Băng thông Relay miễn phí được dùng chung — hãy chuyển sang kết nối LAN hoặc VPN trực tiếp để xem trước hoặc tải tệp lớn.",
		"파일이 릴레이 64 MB 제한을 초과했어요. 무료 릴레이 대역폭은 모든 사용자가 함께 쓰므로 대용량 파일은 LAN 또는 VPN 직접 연결로 미리보거나 다운로드해 주세요.",
		"O arquivo excede o limite de 64 MB do relay. A banda do relay gratuito é compartilhada — use conexão direta via LAN ou VPN para visualizar ou baixar arquivos grandes.",
		"Файл превышает лимит Relay 64 МБ. Бесплатный канал Relay общий — для просмотра или загрузки крупных файлов переключитесь на прямое подключение по LAN или VPN.",
		"El archivo supera el límite de 64 MB del relay. El ancho de banda gratuito es compartido: usa una conexión directa por LAN o VPN para previsualizar o descargar archivos grandes.",
		"Die Datei überschreitet das 64-MB-Relay-Limit. Kostenlose Relay-Bandbreite wird geteilt — bitte für große Dateien auf eine direkte LAN- oder VPN-Verbindung wechseln.",
		"Le fichier dépasse la limite de 64 Mo du Relay. La bande passante gratuite du Relay est partagée — passez en connexion directe LAN ou VPN pour prévisualiser ou télécharger des fichiers volumineux.",
		"File melebihi batas Relay 64 MB. Bandwidth Relay gratis dipakai bersama — silakan beralih ke koneksi langsung LAN atau VPN untuk pratinjau atau mengunduh file besar.",
		"ไฟล์มีขนาดเกินขีดจำกัด Relay 64 MB แบนด์วิดท์ Relay ฟรีใช้งานร่วมกัน โปรดสลับไปเชื่อมต่อ LAN หรือ VPN โดยตรงเพื่อดูตัวอย่างหรือดาวน์โหลดไฟล์ขนาดใหญ่",
		"Il file supera il limite Relay di 64 MB. La banda gratuita del Relay è condivisa tra tutti gli utenti: passa a una connessione diretta LAN o VPN per visualizzare in anteprima o scaricare file di grandi dimensioni.",
		"Plik przekracza limit 64 MB dla Relay. Darmowe pasmo Relay jest współdzielone — przełącz się na bezpośrednie połączenie LAN lub VPN, aby wyświetlić podgląd lub pobrać duże pliki.",
		"يتجاوز الملف حد Relay البالغ 64 MB. نطاق Relay المجاني مشترك بين جميع المستخدمين — يرجى التبديل إلى LAN أو اتصال VPN مباشر لمعاينة الملفات الكبيرة أو تنزيلها.",
		"Файл перевищує обмеження Relay у 64 МБ. Безкоштовна смуга Relay є спільною для всіх користувачів — перейдіть на пряме підключення LAN або VPN, щоб переглянути чи завантажити великі файли.",
		"הקובץ חורג ממגבלת 64 MB של ה-Relay. רוחב הפס החינמי של ה-Relay משותף לכל המשתמשים — עברו לחיבור LAN או VPN ישיר כדי לצפות בתצוגה מקדימה או להוריד קבצים גדולים.",
		"Fail melebihi had Relay 64 MB. Jalur lebar Relay percuma dikongsi oleh semua pengguna — sila tukar kepada sambungan terus LAN atau VPN untuk pratonton atau muat turun fail besar.",
	)
	b, err := json.Marshal(map[string]string{
		"error":   "relay_response_too_large",
		"message": msg,
	})
	if err != nil {
		return []byte(`{"error":"relay_response_too_large","message":"File exceeds the 64 MB relay limit."}`)
	}
	return b
}

const (
	// HeaderDeviceID identifies which paired device's E2EE session key decrypts the request.
	HeaderDeviceID = "X-Mgy-E2EE-Device"
	// HeaderAcceptEnc advertises client-supported E2EE inner response framing/compression (e.g. "bin2,flate").
	HeaderAcceptEnc = "X-Mgy-E2EE-Enc"
	// HeaderE2EECaps advertises optional gateway E2EE capabilities (e.g. "req-bin2,replay-v1,ws-seq1").
	HeaderE2EECaps = "X-Mgy-E2EE-Caps"
	// CapReqBin2 advertises support for binary v2 request envelopes (zero base64 inflation).
	CapReqBin2 = "req-bin2"
	// CapReplayV1 advertises HTTP RPC + WS Frame 0 timestamp & req_id replay protection.
	CapReplayV1 = "replay-v1"
	// CapWSSeq1 advertises monotonic per-frame sequence AAD protection on /api/v1/e2ee/ws.
	CapWSSeq1 = "ws-seq1"
	// SupportedCaps is the comma-separated capability list advertised by this gateway.
	SupportedCaps = "req-bin2,replay-v1,ws-seq1"

	// Inner binary v2 response framing markers (never collide with legacy JSON '{' = 0x7b).
	FrameTypeBinRaw   byte = 0x01 // [0x01][u32 BE metaLen][metaJSON][rawBody]
	FrameTypeBinFlate byte = 0x02 // [0x02][raw-deflate([u32 BE metaLen][metaJSON][rawBody])]

	compressMinBytes = 512
	flateLevel       = 4 // fast speed + strong JSON compression (~4.5x-8x smaller than base64 JSON)
	wsCompressedFlag = byte(0x80)

	// MaxRelayPayloadBytes is the maximum plaintext upload/download payload size permitted over the relay pool (64 MiB).
	MaxRelayPayloadBytes = 64 << 20
	// RelayEnvelopeHeadroom reserves 64 KiB for binary v2 request metadata + AES-256-GCM nonce/tag
	// so an exact 64 MiB file never trips the outer encrypted RPC ceiling.
	RelayEnvelopeHeadroom = 64 << 10
	// MaxEncryptedRPCBytes is the outer encrypted HTTP body ceiling for POST /api/v1/e2ee/rpc.
	MaxEncryptedRPCBytes = MaxRelayPayloadBytes + RelayEnvelopeHeadroom
	// MaxRelayResponseBytes is the default in-memory OOM ceiling for buffered E2EE RPC responses.
	MaxRelayResponseBytes = 64 << 20
)

var flateWriterPool = sync.Pool{
	New: func() any {
		w, _ := flate.NewWriter(io.Discard, flateLevel)
		return w
	},
}

// deflateRawInto appends RFC 1951 raw-deflate compressed bytes of src onto prefix
// (e.g. a pre-headed [12B nonce | 1B type] pooled slice) so the caller can seal in-place
// without an intermediate copy. Returns (combined, true) iff compressed bytes < len(src).
func deflateRawInto(prefix, src []byte) ([]byte, bool) {
	if len(src) < compressMinBytes {
		return nil, false
	}
	prefixLen := len(prefix)
	buf := bytes.NewBuffer(prefix)
	fw := flateWriterPool.Get().(*flate.Writer)
	fw.Reset(buf)
	_, wErr := fw.Write(src)
	cErr := fw.Close()
	fw.Reset(io.Discard)
	flateWriterPool.Put(fw)
	if wErr != nil || cErr != nil {
		return nil, false
	}
	out := buf.Bytes()
	if len(out)-prefixLen >= len(src) {
		return nil, false
	}
	return out, true
}

// deflateRaw compresses src with RFC 1951 raw deflate (compatible with Go flate,
// iOS NSData.decompressed(using: .zlib), Android Inflater(true), and Web DecompressionStream("deflate-raw")).
func deflateRaw(src []byte) ([]byte, bool) {
	if len(src) < compressMinBytes {
		return nil, false
	}
	return deflateRawInto(make([]byte, 0, len(src)/3+32), src)
}

func headerContainsToken(raw, token string) bool {
	if raw == "" {
		return false
	}
	for _, part := range strings.Split(raw, ",") {
		if strings.EqualFold(strings.TrimSpace(part), token) {
			return true
		}
	}
	return false
}

// SupportedCapsList returns the individual capability tokens advertised in X-Mgy-E2EE-Caps.
func SupportedCapsList() []string {
	return []string{CapReqBin2, CapReplayV1, CapWSSeq1}
}

// InnerHTTPReqMeta is the JSON metadata header inside Binary v2 E2EE requests (without base64 body).
type InnerHTTPReqMeta struct {
	Method  string            `json:"m"`
	Path    string            `json:"p"`
	Headers map[string]string `json:"h,omitempty"`
	TSMs    int64             `json:"ts,omitempty"`
	ReqID   string            `json:"id,omitempty"`
}

func decodeInnerHTTPRequest(plainBytes []byte) (method, path string, headers map[string]string, body []byte, tsMs int64, reqID string, errStatus int, errCode string) {
	return decodeInnerHTTPRequestWithBudget(plainBytes, nil, nil)
}

// decodeInnerHTTPRequestWithBudget decodes a decrypted inner HTTP request envelope.
// When first == FrameTypeBinFlate and the decompressed payload exceeds largeRPCBodyThreshold,
// reserveExtra (if non-nil) is invoked before buffering past 1 MiB so tiny deflate bombs cannot
// bypass MaxConcurrentLargeRPCs / MaxInflightLargeRPCBytes.
func decodeInnerHTTPRequestWithBudget(plainBytes []byte, reserveExtra func(bytes int64) bool, releaseExtra func()) (method, path string, headers map[string]string, body []byte, tsMs int64, reqID string, errStatus int, errCode string) {
	if len(plainBytes) == 0 {
		return "", "", nil, nil, 0, "", http.StatusBadRequest, "invalid_inner_request"
	}
	first := plainBytes[0]
	if first == FrameTypeBinRaw || first == FrameTypeBinFlate {
		var unpacked []byte
		if first == FrameTypeBinFlate {
			fr := flate.NewReader(bytes.NewReader(plainBytes[1:]))
			if reserveExtra != nil {
				prefix, pErr := io.ReadAll(io.LimitReader(fr, largeRPCBodyThreshold+1))
				if pErr != nil {
					_ = fr.Close()
					return "", "", nil, nil, 0, "", http.StatusBadRequest, "invalid_inner_request"
				}
				if int64(len(prefix)) <= largeRPCBodyThreshold {
					unpacked = prefix
				} else {
					if !reserveExtra(MaxEncryptedRPCBytes) {
						_ = fr.Close()
						return "", "", nil, nil, 0, "", http.StatusTooManyRequests, "e2ee_rpc_busy"
					}
					buf := bytes.NewBuffer(prefix)
					remLimit := int64(MaxEncryptedRPCBytes+1) - int64(len(prefix))
					_, rErr := buf.ReadFrom(io.LimitReader(fr, remLimit))
					_ = fr.Close()
					if rErr != nil {
						if releaseExtra != nil {
							releaseExtra()
						}
						return "", "", nil, nil, 0, "", http.StatusBadRequest, "invalid_inner_request"
					}
					unpacked = buf.Bytes()
				}
			} else {
				var err error
				unpacked, err = io.ReadAll(io.LimitReader(fr, MaxEncryptedRPCBytes+1))
				_ = fr.Close()
				if err != nil {
					return "", "", nil, nil, 0, "", http.StatusBadRequest, "invalid_inner_request"
				}
			}
			_ = fr.Close()
			if len(unpacked) > MaxEncryptedRPCBytes {
				if releaseExtra != nil {
					releaseExtra()
				}
				return "", "", nil, nil, 0, "", http.StatusRequestEntityTooLarge, "payload_too_large"
			}
		} else {
			unpacked = plainBytes[1:]
		}
		if len(unpacked) < 4 {
			return "", "", nil, nil, 0, "", http.StatusBadRequest, "invalid_inner_request"
		}
		metaLen := binary.BigEndian.Uint32(unpacked[:4])
		if metaLen < 2 || uint64(4)+uint64(metaLen) > uint64(len(unpacked)) {
			return "", "", nil, nil, 0, "", http.StatusBadRequest, "invalid_inner_request"
		}
		var meta InnerHTTPReqMeta
		if err := json.Unmarshal(unpacked[4:4+metaLen], &meta); err != nil {
			return "", "", nil, nil, 0, "", http.StatusBadRequest, "invalid_inner_request"
		}
		return meta.Method, meta.Path, meta.Headers, unpacked[4+metaLen:], meta.TSMs, strings.TrimSpace(meta.ReqID), 0, ""
	}

	var inner InnerHTTPRequest
	if err := json.Unmarshal(plainBytes, &inner); err != nil {
		return "", "", nil, nil, 0, "", http.StatusBadRequest, "invalid_inner_request"
	}
	var innerBody []byte
	if inner.BodyB64 != "" {
		var err error
		innerBody, err = base64.StdEncoding.DecodeString(inner.BodyB64)
		if err != nil {
			return "", "", nil, nil, 0, "", http.StatusBadRequest, "invalid_inner_body_b64"
		}
	}
	return inner.Method, inner.Path, inner.Headers, innerBody, inner.TSMs, strings.TrimSpace(inner.ReqID), 0, ""
}

// InnerHTTPMeta is the JSON metadata header inside Binary v2 E2EE responses (without base64 body).
type InnerHTTPMeta struct {
	Status  int               `json:"s"`
	Headers map[string]string `json:"h,omitempty"`
}

const maxE2EECompressBytes = 32 << 20 // 32 MiB: keep large conversation lists deflate-compressed over relay

func isRestrictedInnerHeader(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	switch lower {
	case "x-mgy-queue-aware", "x-mgy-draft-scope", "x-mgy-lang", "x-mgy-ai-assist-capabilities", "x-mgy-interaction-source":
		return false
	case "accept-encoding", "cf-connecting-ip", "cf-ipcountry", "cf-ray",
		"x-forwarded-for", "x-forwarded-proto", "x-forwarded-host", "x-real-ip", "forwarded":
		return true
	}
	return strings.HasPrefix(lower, "x-mgy-")
}

func shouldSkipE2EECompression(headers map[string]string, bodyLen int) bool {
	if bodyLen < compressMinBytes || bodyLen > maxE2EECompressBytes {
		return true
	}
	for k, v := range headers {
		lk := strings.ToLower(strings.TrimSpace(k))
		lv := strings.ToLower(strings.TrimSpace(v))
		if lk == "content-encoding" && lv != "" && lv != "identity" {
			return true
		}
		if lk == "content-type" {
			if semi := strings.IndexByte(lv, ';'); semi >= 0 {
				lv = strings.TrimSpace(lv[:semi])
			}
			switch {
			case strings.HasPrefix(lv, "video/"),
				strings.HasPrefix(lv, "audio/"),
				lv == "application/zip",
				lv == "application/gzip",
				lv == "application/x-gzip",
				lv == "application/pdf",
				lv == "application/octet-stream",
				(strings.HasPrefix(lv, "image/") && lv != "image/svg+xml" && lv != "image/bmp" && lv != "image/x-icon"):
				return true
			}
		}
	}
	return false
}

func encodeBinaryHTTPResponse(status int, headers map[string]string, body []byte, allowFlate bool) ([]byte, error) {
	metaJSON, err := json.Marshal(InnerHTTPMeta{
		Status:  status,
		Headers: headers,
	})
	if err != nil {
		return nil, err
	}
	rawLen := 4 + len(metaJSON) + len(body)
	payload := make([]byte, 1+rawLen)
	payload[0] = FrameTypeBinRaw
	binary.BigEndian.PutUint32(payload[1:5], uint32(len(metaJSON)))
	copy(payload[5:5+len(metaJSON)], metaJSON)
	copy(payload[5+len(metaJSON):], body)

	if allowFlate && rawLen >= compressMinBytes && !shouldSkipE2EECompression(headers, len(body)) {
		if comp, ok := deflateRaw(payload[1:]); ok && len(comp) < rawLen {
			out := make([]byte, 1+len(comp))
			out[0] = FrameTypeBinFlate
			copy(out[1:], comp)
			return out, nil
		}
	}
	return payload, nil
}

// InnerHTTPRequest is the JSON-encoded plaintext inside `POST /api/v1/e2ee/rpc`.
type InnerHTTPRequest struct {
	Method  string            `json:"m"`
	Path    string            `json:"p"`
	Headers map[string]string `json:"h,omitempty"`
	BodyB64 string            `json:"b,omitempty"`
	TSMs    int64             `json:"ts,omitempty"`
	ReqID   string            `json:"id,omitempty"`
}

// InnerHTTPResponse is the JSON-encoded plaintext returned inside `POST /api/v1/e2ee/rpc`.
type InnerHTTPResponse struct {
	Status  int               `json:"s"`
	Headers map[string]string `json:"h,omitempty"`
	BodyB64 string            `json:"b,omitempty"`
}

func encodeAndEncryptBinaryHTTPResponsePooled(gcm cipher.AEAD, aad []byte, status int, headers map[string]string, body []byte, allowFlate bool) ([]byte, func(), error) {
	metaJSON, err := json.Marshal(InnerHTTPMeta{
		Status:  status,
		Headers: headers,
	})
	if err != nil {
		return nil, func() {}, err
	}
	rawLen := 4 + len(metaJSON) + len(body)
	rawNeed := NonceSize + 1 + rawLen + gcm.Overhead()
	buf, releaseRaw := getE2EEBuf(rawNeed)
	buf = buf[:NonceSize+1+rawLen]
	buf[NonceSize] = FrameTypeBinRaw
	binary.BigEndian.PutUint32(buf[NonceSize+1:NonceSize+5], uint32(len(metaJSON)))
	copy(buf[NonceSize+5:NonceSize+5+len(metaJSON)], metaJSON)
	copy(buf[NonceSize+5+len(metaJSON):], body)

	// Fast path: skip compression (e.g. >32 MiB or already-compressed media) and seal in-place
	// into the single pooled [12B nonce | 1B type | 4B metaLen | meta | body | 16B tag] buffer.
	if !allowFlate || rawLen < compressMinBytes || shouldSkipE2EECompression(headers, len(body)) {
		sealed, sErr := sealInPlaceWithNoncePrefix(gcm, buf, aad)
		if sErr != nil {
			releaseRaw()
			return nil, func() {}, sErr
		}
		return sealed, releaseRaw, nil
	}

	// Compressible response: deflate directly into a pre-headed pooled buffer so both the
	// compressed path and the incompressible fallback seal in-place with zero extra copy.
	compNeed := NonceSize + 1 + rawLen/2 + 64 + gcm.Overhead()
	compBuf, releaseComp := getE2EEBuf(compNeed)
	compBuf = compBuf[:NonceSize+1]
	compBuf[NonceSize] = FrameTypeBinFlate
	if compOut, ok := deflateRawInto(compBuf, buf[NonceSize+1:]); ok {
		releaseRaw()
		sealed, sErr := sealInPlaceWithNoncePrefix(gcm, compOut, aad)
		if sErr != nil {
			releaseComp()
			return nil, func() {}, sErr
		}
		return sealed, releaseComp, nil
	}
	releaseComp()
	sealed, sErr := sealInPlaceWithNoncePrefix(gcm, buf, aad)
	if sErr != nil {
		releaseRaw()
		return nil, func() {}, sErr
	}
	return sealed, releaseRaw, nil
}

func readBodyPreallocated(r io.Reader, contentLength, maxBytes int64) ([]byte, error) {
	if contentLength > 0 && contentLength <= maxBytes {
		buf := bytes.NewBuffer(make([]byte, 0, contentLength+1))
		_, err := buf.ReadFrom(io.LimitReader(r, maxBytes+1))
		return buf.Bytes(), err
	}
	return io.ReadAll(io.LimitReader(r, maxBytes+1))
}

// KeyLookup resolves a paired device's 32-byte AES-256-GCM key by deviceID.
type KeyLookup func(deviceID string) ([]byte, bool)

// AEADLookup resolves a cached, goroutine-safe AES-256-GCM cipher.AEAD by deviceID.
type AEADLookup func(deviceID string) (cipher.AEAD, bool)

// TokenValidator validates a raw device bearer token and returns the owning deviceID.
type TokenValidator func(rawToken string) (string, bool)

// Handler serves E2EE-encrypted HTTP RPC and WebSocket tunnels.
type Handler struct {
	Identity         *Identity
	LookupKey        KeyLookup
	LookupAEAD       AEADLookup
	ValidateToken    TokenValidator
	PeekTicketDevice func(ticket string) (deviceID string, ok bool) // non-consuming ticket ownership check for E2EE WS
	InnerHandler     http.Handler
	LocalWSAddr      func() string
	PairDispatcher   func(rawPairBody []byte, clientPubB64 string, outerReq *http.Request) (pairRespJSON []byte, deviceID string, status int, err error)
	ReplayGuard      *ReplayGuard
	StrictReplay     bool
	MaxResponseBytes int // optional override for testing; defaults to MaxRelayResponseBytes (64 MiB)

	// Optional pre-handshake and RPC resource budget overrides (0 = secure default; < 0 = disabled).
	PairRateLimitPerIP       int   // default 12/min per IP (IPv6 /64 normalized)
	PairRateLimitGlobal      int   // default 60/min global
	DecryptFailLimitPerMin   int   // default 20/min per (IP, deviceID)
	MaxPendingWSHandshakes   int   // default 32 concurrent pre-Frame-0 WS handshakes
	MaxConcurrentLargeRPCs   int   // default 4 concurrent >1 MiB ciphertext RPC reads
	MaxInflightLargeRPCBytes int64 // default 192 MiB total inflight >1 MiB ciphertext budget

	replayInitOnce sync.Once
	defaultReplay  *ReplayGuard

	budgetInitOnce     sync.Once
	pairIPLimiter      *boundedWindowLimiter
	pairGlobalLimiter  *boundedWindowLimiter
	decryptFailLimiter *boundedWindowLimiter
	wsPendingSem       chan struct{}
	rpcLargeBudget     *largeBodyBudget

	wsMu     sync.Mutex
	activeWS map[string]map[*websocket.Conn]struct{}
}

func (h *Handler) lookupAEAD(deviceID string) (cipher.AEAD, bool) {
	if h.LookupAEAD != nil {
		return h.LookupAEAD(deviceID)
	}
	if h.LookupKey == nil {
		return nil, false
	}
	key, ok := h.LookupKey(deviceID)
	if !ok || len(key) != KeySize {
		return nil, false
	}
	gcm, err := NewAEAD(key)
	if err != nil {
		return nil, false
	}
	return gcm, true
}

func (h *Handler) replayGuard() *ReplayGuard {
	if h.ReplayGuard != nil {
		return h.ReplayGuard
	}
	h.replayInitOnce.Do(func() {
		h.defaultReplay = NewReplayGuard()
	})
	return h.defaultReplay
}

// RelayGuardOptions configures RelayGuardMiddlewareWithOptions.
type RelayGuardOptions struct {
	// DisableWeb blocks read-only static Web/PWA shell assets on relay/E2EE-enforced transports
	// (MGY_RELAY_DISABLE_WEB=1) so untrusted relays cannot tamper with browser JS for native-app-only users.
	DisableWeb bool
}

// RelayGuardMiddleware strictly enforces zero-knowledge E2EE on any connection arriving via relay_v1.
// Plaintext API/WebSocket calls on LAN, Tailscale, or legacy Cloudflare Tunnel are completely unaffected.
func RelayGuardMiddleware(next http.Handler) http.Handler {
	return RelayGuardMiddlewareWithOptions(next, RelayGuardOptions{})
}

// RelayGuardMiddlewareWithOptions enforces zero-knowledge E2EE with optional static Web shell blocking.
func RelayGuardMiddlewareWithOptions(next http.Handler, opts RelayGuardOptions) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !IsRelayTransport(r.Context()) {
			next.ServeHTTP(w, r)
			return
		}
		if isRelayCorePath(r.Method, r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		if isRelayStaticWebPath(r.Method, r.URL.Path) {
			if !opts.DisableWeb {
				next.ServeHTTP(w, r)
				return
			}
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			w.WriteHeader(http.StatusForbidden)
			_ = json.NewEncoder(w).Encode(map[string]string{
				"error":   "web_disabled_on_relay",
				"message": "Web UI static assets are disabled on relay transport (MGY_RELAY_DISABLE_WEB=1); use native Multigravity app.",
			})
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusUpgradeRequired)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"error":   "e2ee_required",
			"message": "Plaintext API traffic is blocked on relay transport; use E2EE channel.",
		})
	})
}

func isRelayCorePath(method, path string) bool {
	switch path {
	case "/healthz":
		return method == http.MethodGet || method == http.MethodHead
	case "/api/v1/e2ee/rpc", "/api/v1/e2ee/pair":
		return method == http.MethodPost || method == http.MethodOptions
	case "/api/v1/e2ee/ws":
		return method == http.MethodGet
	}
	return false
}

func isSafeSPARouteSegment(seg string) bool {
	if len(seg) == 0 || len(seg) > 128 {
		return false
	}
	for i := 0; i < len(seg); i++ {
		c := seg[i]
		isAlphaNum := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
		if i == 0 {
			if !isAlphaNum {
				return false
			}
			continue
		}
		if !isAlphaNum && c != '-' && c != '_' {
			return false
		}
	}
	return true
}

// IsSafeDesktopSPARoutePath reports whether path is an allowlisted Desktop Workbench / PWA
// client-side SPA route that serves only the unprivileged static shell on read-only GET/HEAD
// reloads (e.g. /c/<id>, /settings, /customizations/..., /sidecars/...).
func IsSafeDesktopSPARoutePath(path string) bool {
	switch path {
	case "/history", "/onboarding", "/settings", "/settings-standalone",
		"/terminal-standalone", "/feeds", "/artifact", "/s",
		"/customizations", "/customizations/bundles", "/sidecars", "/chatski-connect":
		return true
	}
	if !strings.HasPrefix(path, "/") || len(path) > 512 {
		return false
	}
	parts := strings.Split(path[1:], "/")
	switch parts[0] {
	case "c", "battle":
		return len(parts) == 2 && isSafeSPARouteSegment(parts[1])
	case "forked":
		return len(parts) == 3 && isSafeSPARouteSegment(parts[1]) && isSafeSPARouteSegment(parts[2])
	case "view":
		if len(parts) < 2 || len(parts) > 5 {
			return false
		}
		for _, seg := range parts[1:] {
			if !isSafeSPARouteSegment(seg) {
				return false
			}
		}
		return true
	case "sidecars":
		if len(parts) == 2 {
			return isSafeSPARouteSegment(parts[1])
		}
		return len(parts) == 3 && parts[1] == "triggers" && isSafeSPARouteSegment(parts[2])
	case "customizations":
		if len(parts) == 3 && (parts[1] == "plugins" || parts[1] == "sidecars") {
			return isSafeSPARouteSegment(parts[2])
		}
		if len(parts) == 5 && parts[1] == "marketplaces" &&
			isSafeSPARouteSegment(parts[2]) &&
			(parts[3] == "bundles" || parts[3] == "plugins" || parts[3] == "skills") &&
			isSafeSPARouteSegment(parts[4]) {
			return true
		}
	}
	return false
}

// IsCanonicalCleanPath reports whether p is a canonical absolute URL path with no
// backslashes, control characters, empty interior segments ("//"), or dot-segments ("." / "..").
func IsCanonicalCleanPath(p string) bool {
	if !strings.HasPrefix(p, "/") || strings.ContainsAny(p, "\\\r\n\x00") || strings.Contains(p, "//") {
		return false
	}
	for _, seg := range strings.Split(p[1:], "/") {
		if seg == "." || seg == ".." {
			return false
		}
	}
	return true
}

// validateInnerE2EEPath parses and validates an inner HTTP/WS request target decrypted from an
// E2EE envelope. It rejects non-relative URLs, control characters, path backslashes, dot-segment
// traversals, and any canonical or percent-decoded path targeting /api/v1/e2ee/* to prevent
// recursive re-entry or loopback self-dial amplification.
func validateInnerE2EEPath(rawPath string) (*url.URL, bool) {
	if !strings.HasPrefix(rawPath, "/") || strings.HasPrefix(rawPath, "//") || strings.ContainsAny(rawPath, "\r\n\x00") {
		return nil, false
	}
	rawPathOnly := rawPath
	if idx := strings.IndexAny(rawPathOnly, "?#"); idx >= 0 {
		rawPathOnly = rawPathOnly[:idx]
	}
	if strings.ContainsRune(rawPathOnly, '\\') {
		return nil, false
	}
	parsed, err := url.Parse(rawPath)
	if err != nil || parsed.Scheme != "" || parsed.Host != "" || parsed.User != nil || parsed.Opaque != "" {
		return nil, false
	}
	if !IsCanonicalCleanPath(parsed.Path) {
		return nil, false
	}
	cleaned := strings.ToLower(path.Clean(parsed.Path))
	if cleaned == "/api/v1/e2ee" || strings.HasPrefix(cleaned, "/api/v1/e2ee/") {
		return nil, false
	}
	return parsed, true
}

func isRelayStaticWebPath(method, p string) bool {
	if !IsCanonicalCleanPath(p) {
		return false
	}
	// Read-only static PWA & Desktop Workbench shell assets so browsers can bootstrap Web Crypto E2EE.
	// Note: `/desktop` and SPA routes (`/c/<id>`, `/settings`, etc.) on relay transport only serve
	// the unprivileged static E2EE bootstrap shell (or static PWA `index.html`); authenticated
	// Desktop Workbench HTML (with CSRF config) is fetched strictly inside `/api/v1/e2ee/rpc`.
	if method == http.MethodGet || method == http.MethodHead {
		switch p {
		case "/", "/index.html", "/share", "/share.html", "/desktop", "/pwa", "/style.css", "/sw.js", "/favicon.ico",
			"/manifest.json", "/manifest-en.json", "/manifest-ja.json", "/manifest-zh-hant.json", "/manifest-tr.json", "/manifest-vi.json", "/manifest-ko.json", "/manifest-pt-br.json", "/manifest-ru.json", "/manifest-es.json", "/manifest-de.json", "/manifest-fr.json", "/manifest-id.json", "/manifest-th.json", "/manifest-it.json", "/manifest-pl.json", "/manifest-ar.json", "/manifest-uk.json", "/manifest-he.json", "/manifest-ms.json", "/mermaid.min.js",
			"/main.js", "/jetbox.css", "/compiled_tailwind.css", "/prism_bundle.js",
			"/diff_worker.js", "/audio_processor.js", "/icon.png",
			"/antigravityCascadeDone.mp3", "/antigravityActionRequired.mp3",
			"/gateway/desktop-bundle.js":
			return true
		}
		if IsSafeDesktopSPARoutePath(p) {
			return true
		}
		if strings.HasPrefix(p, "/js/") || strings.HasPrefix(p, "/mgy-i18n/") || strings.HasPrefix(p, "/i18n/") || strings.HasPrefix(p, "/icons/") || strings.HasPrefix(p, "/symbols-icons/") || strings.HasPrefix(p, "/workers/") {
			return true
		}
	}
	return false
}

func isRelayAllowedPath(method, path string) bool {
	return isRelayCorePath(method, path) || isRelayStaticWebPath(method, path)
}

// HandleRPC decrypts an encrypted HTTP request envelope, runs it through InnerHandler, and encrypts the response.
func (h *Handler) HandleRPC(w http.ResponseWriter, r *http.Request) {
	if IsE2EEDecrypted(r.Context()) {
		writeE2EEError(w, http.StatusBadRequest, "nested_e2ee_forbidden")
		return
	}
	if r.Method != http.MethodPost {
		writeE2EEError(w, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	deviceID := strings.TrimSpace(r.Header.Get(HeaderDeviceID))
	if deviceID == "" {
		writeE2EEError(w, http.StatusUnauthorized, "missing_e2ee_device")
		return
	}
	aead, ok := h.lookupAEAD(deviceID)
	if !ok || aead == nil {
		writeE2EEError(w, http.StatusUnauthorized, "unknown_e2ee_device")
		return
	}
	if allowed, retryAfterSec := h.allowDecryptAttemptWithRetryAfter(r, deviceID); !allowed {
		w.Header().Set("Retry-After", strconv.Itoa(retryAfterSec))
		writeE2EEError(w, http.StatusTooManyRequests, "e2ee_decrypt_rate_limited")
		return
	}
	if r.ContentLength > MaxEncryptedRPCBytes {
		writeE2EEErrorWithMessage(w, http.StatusRequestEntityTooLarge, "payload_too_large",
			relayPayloadTooLargeMessage(r))
		return
	}

	h.initBudgets()
	var reservedLargeBytes int64
	var releaseLargeOnce sync.Once
	releaseLargeBudget := func() {
		releaseLargeOnce.Do(func() {
			if reservedLargeBytes > 0 && h.rpcLargeBudget != nil {
				h.rpcLargeBudget.release(reservedLargeBytes)
				reservedLargeBytes = 0
			}
		})
	}
	defer releaseLargeBudget()

	if h.rpcLargeBudget != nil && r.ContentLength > largeRPCBodyThreshold {
		if !h.rpcLargeBudget.acquire(r.ContentLength) {
			w.Header().Set("Retry-After", "1")
			writeE2EEError(w, http.StatusTooManyRequests, "e2ee_rpc_busy")
			return
		}
		reservedLargeBytes = r.ContentLength
	}

	rc := http.NewResponseController(w)
	rpcReadTimeout := e2eeRPCReadTimeout
	if r.ContentLength > largeRPCBodyThreshold {
		rpcReadTimeout = e2eeRPCLargeReadTimeout
	}
	_ = rc.SetReadDeadline(time.Now().Add(rpcReadTimeout))
	clearReadDeadline := func() {
		_ = rc.SetReadDeadline(time.Time{})
	}
	defer clearReadDeadline()

	var encBody []byte
	var err error
	if h.rpcLargeBudget != nil && r.ContentLength < 0 {
		// Unknown/chunked body length: read up to 1 MiB + 1 byte first so small RPCs pay zero budget overhead,
		// and enforce the global large-body concurrency/byte budget before buffering the remaining up to 64 MiB.
		prefix, pErr := io.ReadAll(io.LimitReader(r.Body, largeRPCBodyThreshold+1))
		if pErr != nil {
			err = pErr
		} else if int64(len(prefix)) <= largeRPCBodyThreshold {
			encBody = prefix
		} else {
			if !h.rpcLargeBudget.acquire(MaxEncryptedRPCBytes) {
				w.Header().Set("Retry-After", "1")
				writeE2EEError(w, http.StatusTooManyRequests, "e2ee_rpc_busy")
				return
			}
			reservedLargeBytes = MaxEncryptedRPCBytes
			_ = rc.SetReadDeadline(time.Now().Add(e2eeRPCLargeReadTimeout))
			buf := bytes.NewBuffer(prefix)
			remLimit := int64(MaxEncryptedRPCBytes+1) - int64(len(prefix))
			if _, rErr := buf.ReadFrom(io.LimitReader(r.Body, remLimit)); rErr != nil {
				err = rErr
			} else {
				encBody = buf.Bytes()
			}
		}
	} else {
		encBody, err = readBodyPreallocated(r.Body, r.ContentLength, MaxEncryptedRPCBytes)
	}
	clearReadDeadline()
	if err != nil {
		if isMaxBytesErr(err) {
			writeE2EEErrorWithMessage(w, http.StatusRequestEntityTooLarge, "payload_too_large",
				relayPayloadTooLargeMessage(r))
			return
		}
		writeE2EEError(w, http.StatusBadRequest, "read_body_failed")
		return
	}
	if len(encBody) > MaxEncryptedRPCBytes {
		writeE2EEErrorWithMessage(w, http.StatusRequestEntityTooLarge, "payload_too_large",
			relayPayloadTooLargeMessage(r))
		return
	}

	// Decrypt in-place into encBody[NonceSize:] to eliminate a second full-payload allocation.
	// Hold any large-body reservation until innerBody is consumed by InnerHandler.ServeHTTP,
	// because plainBytes and FrameTypeBinRaw's innerBody alias encBody's backing array.
	plainBytes, err := DecryptWithAEADInPlace(aead, encBody, FrameAAD(deviceID, "c2s"))
	encBody = nil
	if err != nil {
		releaseLargeBudget()
		h.recordDecryptFailure(r, deviceID)
		writeE2EEError(w, http.StatusUnauthorized, "e2ee_decrypt_failed")
		return
	}

	var reserveFlate func(int64) bool
	if h.rpcLargeBudget != nil {
		reserveFlate = func(need int64) bool {
			if reservedLargeBytes > 0 {
				if need <= reservedLargeBytes {
					return true
				}
				delta := need - reservedLargeBytes
				if !h.rpcLargeBudget.grow(delta) {
					return false
				}
				reservedLargeBytes += delta
				return true
			}
			if !h.rpcLargeBudget.acquire(need) {
				return false
			}
			reservedLargeBytes = need
			return true
		}
	}
	innerMethod, innerPath, innerHeaders, innerBody, tsMs, reqID, errStatus, errCode := decodeInnerHTTPRequestWithBudget(plainBytes, reserveFlate, nil)
	plainBytes = nil
	if errCode != "" {
		releaseLargeBudget()
		if errStatus == http.StatusTooManyRequests {
			w.Header().Set("Retry-After", "1")
		}
		writeE2EEError(w, errStatus, errCode)
		return
	}
	if _, pathOK := validateInnerE2EEPath(innerPath); !pathOK {
		writeE2EEError(w, http.StatusBadRequest, "invalid_inner_path")
		return
	}
	if h.ValidateToken != nil {
		for _, rawToken := range extractInnerAuthTokens(innerHeaders, innerPath) {
			if tokDevID, valid := h.ValidateToken(rawToken); valid && tokDevID != "" && tokDevID != deviceID {
				writeE2EEError(w, http.StatusUnauthorized, "invalid_auth")
				return
			}
		}
	}
	if tsMs != 0 || reqID != "" || h.StrictReplay {
		if tsMs == 0 || reqID == "" {
			writeE2EEError(w, http.StatusBadRequest, ErrReplayRequired)
			return
		}
		if rCode, serverTS := h.replayGuard().Check(deviceID, reqID, tsMs); rCode != "" {
			switch rCode {
			case ErrReplayClockSkew:
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				w.Header().Set("Cache-Control", "no-store")
				w.Header().Set("X-Mgy-Error", ErrReplayClockSkew)
				w.Header().Set(HeaderE2EECaps, SupportedCaps)
				w.WriteHeader(http.StatusUnauthorized)
				_ = json.NewEncoder(w).Encode(map[string]any{
					"error":        ErrReplayClockSkew,
					"server_ts_ms": serverTS,
				})
			case ErrReplayDetected:
				writeE2EEError(w, http.StatusConflict, ErrReplayDetected)
			default:
				writeE2EEError(w, http.StatusBadRequest, rCode)
			}
			return
		}
	}
	if innerMethod == "" {
		innerMethod = http.MethodGet
	}

	// Preserve IsRelayTransport on innerCtx (so LAN-only guards like hub node pairing remain enforced),
	// and explicitly mark the inner request as E2EE-decrypted so handlers like /desktop know it came
	// through the authenticated AES-256-GCM envelope rather than plaintext relay HTTP.
	// Read-only methods propagate outer client cancellation to avoid buffering 64 MiB responses after disconnect;
	// mutating methods stay detached from transient socket cancellation once accepted.
	upperMethod := strings.ToUpper(innerMethod)
	baseCtx := r.Context()
	if upperMethod != http.MethodGet && upperMethod != http.MethodHead && upperMethod != http.MethodOptions {
		baseCtx = context.WithoutCancel(baseCtx)
	}
	innerCtx := WithE2EEDecrypted(baseCtx, deviceID)
	innerReq, err := http.NewRequestWithContext(innerCtx, upperMethod, "http://localhost"+innerPath, bytes.NewReader(innerBody))
	if err != nil {
		writeE2EEError(w, http.StatusBadRequest, "build_inner_request_failed")
		return
	}
	innerReq.Host = r.Host
	innerReq.RemoteAddr = r.RemoteAddr
	for k, v := range innerHeaders {
		// Prevent inner GzipHandler from emitting pre-compressed bytes and strip client-spoofed proxy/internal headers.
		if isRestrictedInnerHeader(k) {
			continue
		}
		innerReq.Header.Set(k, v)
	}
	innerReq.Header.Del("Accept-Encoding")
	if strings.TrimSpace(innerReq.Header.Get("Accept-Language")) == "" {
		if al := strings.TrimSpace(r.Header.Get("Accept-Language")); al != "" {
			innerReq.Header.Set("Accept-Language", al)
		}
	}
	if strings.TrimSpace(innerReq.Header.Get("User-Agent")) == "" {
		if ua := strings.TrimSpace(r.Header.Get("User-Agent")); ua != "" {
			innerReq.Header.Set("User-Agent", ua)
		}
	}
	if isTrustedOuterProxyHop(r) {
		if cfIP := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); cfIP != "" {
			innerReq.Header.Set("CF-Connecting-IP", cfIP)
		}
		if cfRay := strings.TrimSpace(r.Header.Get("CF-Ray")); cfRay != "" {
			innerReq.Header.Set("CF-Ray", cfRay)
		}
		if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
			innerReq.Header.Set("X-Forwarded-For", xff)
		}
	}
	innerReq.Header.Set("X-Forwarded-Proto", "https")

	maxRespBytes := h.MaxResponseBytes
	if maxRespBytes <= 0 {
		maxRespBytes = MaxRelayResponseBytes
	}
	rec := newBufferedResponseWriterWithBudget(maxRespBytes, h.rpcLargeBudget, largeRPCBodyThreshold)
	rec.parentHeldSlot = reservedLargeBytes > 0
	defer rec.releaseBudget()
	h.InnerHandler.ServeHTTP(rec, innerReq)
	innerBody = nil
	if reservedLargeBytes > 0 && rec.reservedBytes > 0 && h.rpcLargeBudget != nil {
		// Transfer the single concurrency slot to rec so inflightCount stays incremented
		// while the large response buffer is compressed, encrypted, and flushed to the client.
		rec.parentHeldSlot = false
		h.rpcLargeBudget.releaseBytesOnly(reservedLargeBytes)
		reservedLargeBytes = 0
	} else {
		releaseLargeBudget()
	}
	if rec.budgetBusy {
		rec.releaseBudget()
		w.Header().Set("Retry-After", "1")
		writeE2EEError(w, http.StatusTooManyRequests, "e2ee_rpc_busy")
		return
	}

	var respStatus int
	var respHeaders map[string]string
	var respBody []byte
	if rec.overflowed {
		respStatus = http.StatusRequestEntityTooLarge
		respHeaders = map[string]string{
			"Content-Type":  "application/json; charset=utf-8",
			"Cache-Control": "no-store",
			"X-Mgy-Error":   "relay_response_too_large",
		}
		respBody = buildRelayResponseTooLargeBody(innerReq)
	} else {
		respStatus = rec.statusCode
		respHeaders = make(map[string]string, len(rec.header))
		for k, vals := range rec.header {
			if len(vals) == 0 {
				continue
			}
			respHeaders[k] = strings.Join(vals, ", ")
		}
		respBody = rec.body.Bytes()
	}
	acceptEnc := r.Header.Get(HeaderAcceptEnc)
	var respEnc []byte
	releaseRespBuf := func() {}
	defer func() { releaseRespBuf() }()
	if headerContainsToken(acceptEnc, "bin2") {
		respEnc, releaseRespBuf, err = encodeAndEncryptBinaryHTTPResponsePooled(
			aead,
			FrameAAD(deviceID, "s2c"),
			respStatus,
			respHeaders,
			respBody,
			headerContainsToken(acceptEnc, "flate"),
		)
		respBody = nil
		rec.body = bytes.Buffer{}
		if err != nil {
			writeE2EEError(w, http.StatusInternalServerError, "encode_inner_response_failed")
			return
		}
	} else {
		innerResp := InnerHTTPResponse{
			Status:  respStatus,
			Headers: respHeaders,
		}
		if len(respBody) > 0 {
			innerResp.BodyB64 = base64.StdEncoding.EncodeToString(respBody)
		}
		respBody = nil
		rec.body = bytes.Buffer{}
		var respPlain []byte
		respPlain, err = json.Marshal(innerResp)
		if err != nil {
			writeE2EEError(w, http.StatusInternalServerError, "encode_inner_response_failed")
			return
		}
		respEnc, releaseRespBuf, err = EncryptWithAEADPooled(aead, respPlain, FrameAAD(deviceID, "s2c"))
		respPlain = nil
		if err != nil {
			writeE2EEError(w, http.StatusInternalServerError, "encrypt_response_failed")
			return
		}
	}

	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set(HeaderE2EECaps, SupportedCaps)
	w.Header().Set("Content-Length", strconv.Itoa(len(respEnc)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(respEnc)
}

// EncryptedPairEnvelope is the outer JSON envelope for `POST /api/v1/e2ee/pair`.
type EncryptedPairEnvelope struct {
	ClientPub  string `json:"client_pub"`
	Ciphertext string `json:"ciphertext"` // Base64 standard or URL encoding of AES-256-GCM frame
}

// HandleEncryptedPair processes an end-to-end encrypted initial pairing request over relay_v1
// using the gateway's P-256 public key embedded in the QR code (`&pk=...`).
func (h *Handler) HandleEncryptedPair(w http.ResponseWriter, r *http.Request) {
	if IsE2EEDecrypted(r.Context()) {
		writeE2EEError(w, http.StatusBadRequest, "nested_e2ee_forbidden")
		return
	}
	if r.Method != http.MethodPost {
		writeE2EEError(w, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	if h.Identity == nil || h.PairDispatcher == nil {
		writeE2EEError(w, http.StatusServiceUnavailable, "e2ee_not_configured")
		return
	}
	// Pre-ECDH IP + global rate limiter prevents unauthenticated P-256 ECDH CPU exhaustion.
	if !h.allowPairRequest(r) {
		w.Header().Set("Retry-After", "60")
		writeE2EEError(w, http.StatusTooManyRequests, "pair_rate_limited")
		return
	}
	rc := http.NewResponseController(w)
	_ = rc.SetReadDeadline(time.Now().Add(e2eePairReadTimeout))
	defer func() {
		_ = rc.SetReadDeadline(time.Time{})
	}()

	var env EncryptedPairEnvelope
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&env); err != nil {
		writeE2EEError(w, http.StatusBadRequest, "invalid_pair_envelope")
		return
	}
	_ = rc.SetReadDeadline(time.Time{})
	clientPub := strings.TrimSpace(env.ClientPub)
	if clientPub == "" || strings.TrimSpace(env.Ciphertext) == "" {
		writeE2EEError(w, http.StatusBadRequest, "missing_pair_fields")
		return
	}
	shared, err := h.Identity.ECDH(clientPub)
	if err != nil {
		writeE2EEError(w, http.StatusBadRequest, "invalid_client_pubkey")
		return
	}
	pairKey := DerivePairKey(shared, clientPub, h.Identity.PublicKeyB64())
	encFrame, err := DecodeBase64Flexible(env.Ciphertext)
	if err != nil {
		writeE2EEError(w, http.StatusBadRequest, "invalid_ciphertext_encoding")
		return
	}
	plainReq, err := Decrypt(pairKey, encFrame, PairFrameAAD(clientPub, "c2s"))
	if err != nil {
		writeE2EEError(w, http.StatusUnauthorized, "pair_decrypt_failed")
		return
	}

	respPlain, _, status, err := h.PairDispatcher(plainReq, clientPub, r)
	if err != nil {
		writeE2EEError(w, http.StatusInternalServerError, "pair_dispatch_failed")
		return
	}
	if status == 0 {
		status = http.StatusOK
	}

	wrappedResp, err := json.Marshal(map[string]any{
		"status": status,
		"body":   json.RawMessage(respPlain),
	})
	if err != nil {
		writeE2EEError(w, http.StatusInternalServerError, "pair_encode_failed")
		return
	}
	respEnc, err := Encrypt(pairKey, wrappedResp, PairFrameAAD(clientPub, "s2c"))
	if err != nil {
		writeE2EEError(w, http.StatusInternalServerError, "pair_encrypt_failed")
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]string{
		"ciphertext": base64.StdEncoding.EncodeToString(respEnc),
	})
}

func writeE2EEError(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if strings.TrimSpace(code) != "" {
		w.Header().Set("X-Mgy-Error", code)
	}
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": code})
}

func writeE2EEErrorWithMessage(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if strings.TrimSpace(code) != "" {
		w.Header().Set("X-Mgy-Error", code)
	}
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": code, "message": message})
}

func isMaxBytesErr(err error) bool {
	if err == nil {
		return false
	}
	_, ok := err.(*http.MaxBytesError)
	if ok {
		return true
	}
	return strings.Contains(err.Error(), "http: request body too large")
}

type bufferedResponseWriter struct {
	header          http.Header
	body            bytes.Buffer
	statusCode      int
	wroteHeader     bool
	maxBytes        int
	overflowed      bool
	budget          *largeBodyBudget
	budgetThreshold int64
	reservedBytes   int64
	parentHeldSlot  bool
	budgetBusy      bool
}

func newBufferedResponseWriter(maxBytes int) *bufferedResponseWriter {
	return newBufferedResponseWriterWithBudget(maxBytes, nil, 0)
}

func newBufferedResponseWriterWithBudget(maxBytes int, budget *largeBodyBudget, threshold int64) *bufferedResponseWriter {
	return &bufferedResponseWriter{
		header:          make(http.Header),
		statusCode:      http.StatusOK,
		maxBytes:        maxBytes,
		budget:          budget,
		budgetThreshold: threshold,
	}
}

func (b *bufferedResponseWriter) releaseBudget() {
	if b.reservedBytes > 0 && b.budget != nil {
		if b.parentHeldSlot {
			b.budget.releaseBytesOnly(b.reservedBytes)
		} else {
			b.budget.release(b.reservedBytes)
		}
		b.reservedBytes = 0
	}
}

func (b *bufferedResponseWriter) Header() http.Header { return b.header }

func (b *bufferedResponseWriter) WriteHeader(code int) {
	if !b.wroteHeader {
		b.statusCode = code
		b.wroteHeader = true
	}
}

func (b *bufferedResponseWriter) Write(p []byte) (int, error) {
	if !b.wroteHeader {
		b.WriteHeader(http.StatusOK)
	}
	if b.overflowed || b.budgetBusy {
		return 0, io.ErrShortWrite
	}
	nextLen := int64(b.body.Len() + len(p))
	if b.maxBytes > 0 && nextLen > int64(b.maxBytes) {
		b.overflowed = true
		b.body = bytes.Buffer{}
		return 0, io.ErrShortWrite
	}
	if b.budget != nil && b.budgetThreshold > 0 && nextLen > b.budgetThreshold {
		if b.reservedBytes == 0 {
			reserve := nextLen
			if clStr := strings.TrimSpace(b.header.Get("Content-Length")); clStr != "" {
				if cl, err := strconv.ParseInt(clStr, 10, 64); err == nil && cl >= nextLen && (b.maxBytes <= 0 || cl <= int64(b.maxBytes)) {
					reserve = cl
				}
			}
			ok := false
			if b.parentHeldSlot {
				ok = b.budget.grow(reserve)
			} else {
				ok = b.budget.acquire(reserve)
			}
			if !ok {
				b.budgetBusy = true
				b.body = bytes.Buffer{}
				return 0, io.ErrShortWrite
			}
			b.reservedBytes = reserve
		} else if nextLen > b.reservedBytes {
			delta := nextLen - b.reservedBytes
			if !b.budget.grow(delta) {
				b.budgetBusy = true
				b.body = bytes.Buffer{}
				return 0, io.ErrShortWrite
			}
			b.reservedBytes += delta
		}
	}
	return b.body.Write(p)
}

func (b *bufferedResponseWriter) Flush() {}

const deviceCookieName = "agy_dt"

// extractInnerAuthTokens collects all credential candidates that auth.ExtractToken may accept on
// an inner E2EE HTTP request (Authorization: Bearer, Cookie: agy_dt, and query auth_token/token)
// so HandleRPC can reject any cross-device credential mismatched against X-Mgy-E2EE-Device.
func extractInnerAuthTokens(headers map[string]string, innerPath string) []string {
	var tokens []string
	for k, v := range headers {
		trimmedKey := strings.TrimSpace(k)
		if strings.EqualFold(trimmedKey, "Authorization") {
			val := strings.TrimSpace(v)
			if len(val) > 7 && strings.EqualFold(val[:7], "Bearer ") {
				if tok := strings.TrimSpace(val[7:]); tok != "" {
					tokens = append(tokens, tok)
				}
			}
			continue
		}
		if strings.EqualFold(trimmedKey, "Cookie") && strings.TrimSpace(v) != "" {
			probeReq := http.Request{Header: http.Header{"Cookie": []string{v}}}
			for _, c := range probeReq.Cookies() {
				if c.Name == deviceCookieName {
					if tok := strings.TrimSpace(c.Value); tok != "" {
						tokens = append(tokens, tok)
					}
				}
			}
		}
	}
	if idx := strings.IndexByte(innerPath, '?'); idx >= 0 {
		rawQuery := innerPath[idx+1:]
		if frag := strings.IndexByte(rawQuery, '#'); frag >= 0 {
			rawQuery = rawQuery[:frag]
		}
		// Match net/http Request.URL.Query(): inspect all valid params even if a sibling param is malformed.
		q, _ := url.ParseQuery(rawQuery)
		for _, key := range []string{"auth_token", "token"} {
			for _, raw := range q[key] {
				if tok := strings.TrimSpace(raw); tok != "" {
					tokens = append(tokens, tok)
				}
			}
		}
	}
	return tokens
}
