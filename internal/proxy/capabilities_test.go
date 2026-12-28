package proxy

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/localtls"
)

// ---- scanning the binary ------------------------------------------------------

func fakeBinary(methods ...string) []byte {
	var b bytes.Buffer
	b.WriteString("\x7fELF-ish header \x00\x00 random go symbols main.main runtime.gopanic ")
	for _, m := range methods {
		b.WriteString("\x00junk\x00connect.LanguageServerServiceHandler.")
		b.WriteString(m)
		b.WriteString("\x00more junk \x01\x02 exa.language_server_pb.LanguageServerService/Other\x00")
	}
	return b.Bytes()
}

func TestScanMethodNames(t *testing.T) {
	got, err := scanMethodNames(bytes.NewReader(fakeBinary("SendUserCascadeMessage", "GetStatus", "Search_Conversations2")), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"SendUserCascadeMessage", "GetStatus", "Search_Conversations2"} {
		if !got[want] {
			t.Errorf("missing %s in %v", want, got)
		}
	}
	// 「服务/方法」路径形式不算（Go 字符串拼接会粘连噪声，只认 Handler 符号）
	if got["Other"] {
		t.Error("only LanguageServerServiceHandler.<Method> symbols count")
	}
}

func TestScanMethodNamesAcrossChunkBoundaries(t *testing.T) {
	// 在不同偏移量放一个方法名，并用很小的分块反复扫描：无论名字被分块边界切在哪里都必须完整找到，且不重复/不残缺
	names := []string{"SendUserCascadeMessage", "GetAllCascadeTrajectories", "StreamAgentStateUpdates"}
	base := fakeBinary(names...)
	for pad := 0; pad < 700; pad += 37 {
		data := append(bytes.Repeat([]byte{'x'}, pad), base...)
		for _, chunk := range []int{1, 7, 100, 300, 513, 4096} {
			got, err := scanMethodNames(bytes.NewReader(data), chunk)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != len(names) {
				t.Fatalf("pad=%d chunk=%d: got %v", pad, chunk, got)
			}
			for _, n := range names {
				if !got[n] {
					t.Fatalf("pad=%d chunk=%d: lost %s (got %v)", pad, chunk, n, got)
				}
			}
		}
	}
}

func TestScanMethodNamesEmptyAndGarbage(t *testing.T) {
	for _, in := range [][]byte{nil, []byte("hello world"), bytes.Repeat([]byte("LanguageServerServiceHandler"), 10)} {
		got, err := scanMethodNames(bytes.NewReader(in), 64)
		if err != nil || len(got) != 0 {
			t.Errorf("input %q => %v, %v", in, got, err)
		}
	}
	// 标记在文件末尾、后面没有名字
	got, _ := scanMethodNames(bytes.NewReader([]byte("xx LanguageServerServiceHandler.")), 8)
	if len(got) != 0 {
		t.Errorf("dangling marker must not yield a method: %v", got)
	}
}

func TestScanBinaryMethodsRejectsBinaryWithoutMethods(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "not_a_language_server")
	if err := os.WriteFile(p, []byte("nothing useful"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := scanBinaryMethods(p); err == nil {
		t.Error("a file without handler symbols must be an error (→ unknown), not an empty method set")
	}
	if _, err := scanBinaryMethods(filepath.Join(dir, "missing")); err == nil {
		t.Error("missing file must be an error")
	}
}

// ---- evaluating ------------------------------------------------------------

func allMethods() map[string]bool {
	m := map[string]bool{}
	for _, f := range Features {
		for _, r := range f.RPCs {
			m[r] = true
		}
	}
	return m
}

func TestEvaluateCompatibilityAllPresent(t *testing.T) {
	c := evaluateCompatibility(allMethods(), "2.22.0")
	if !c.Checked || !c.CoreOK || len(c.Unavailable) != 0 || len(c.MissingRPCs) != 0 || c.Version != "2.22.0" {
		t.Errorf("%+v", c)
	}
}

func TestEvaluateCompatibilityOptionalFeatureMissing(t *testing.T) {
	m := allMethods()
	delete(m, "SearchConversations")
	c := evaluateCompatibility(m, "2.30.0")
	if !c.CoreOK {
		t.Error("losing search must not make the gateway incompatible")
	}
	if strings.Join(c.Unavailable, ",") != "search" || strings.Join(c.MissingRPCs, ",") != "SearchConversations" {
		t.Errorf("%+v", c)
	}
}

func TestEvaluateCompatibilitySharedRPCHidesEveryDependentFeature(t *testing.T) {
	m := allMethods()
	delete(m, "GetRevertPreview") // changes 与 revert 都依赖它
	c := evaluateCompatibility(m, "")
	got := append([]string(nil), c.Unavailable...)
	sort.Strings(got)
	if strings.Join(got, ",") != "changes,revert" || !c.CoreOK {
		t.Errorf("%+v", c)
	}
}

func TestEvaluateCompatibilityCoreMissing(t *testing.T) {
	for _, rpc := range []string{"SendUserCascadeMessage", "GetAllCascadeTrajectories", "StreamAgentStateUpdates", "HandleCascadeUserInteraction"} {
		m := allMethods()
		delete(m, rpc)
		c := evaluateCompatibility(m, "9.9.9")
		if c.CoreOK {
			t.Errorf("missing %s must clear CoreOK", rpc)
		}
		if len(c.Unavailable) == 0 || len(c.MissingRPCs) != 1 || c.MissingRPCs[0] != rpc {
			t.Errorf("%s => %+v", rpc, c)
		}
	}
}

func TestUnknownCompatibilityHidesNothing(t *testing.T) {
	c := unknownCompatibility("2.22.0")
	if c.Checked || !c.CoreOK || len(c.Unavailable) != 0 {
		t.Errorf("unknown must be permissive: %+v", c)
	}
}

// ---- proxy integration ---------------------------------------------------------

func withSeams(t *testing.T, details inspector.ProcessDetails, methods map[string]bool, scanErr error, scans *int) {
	t.Helper()
	origLookup, origScan, origProbe := lookupProcessDetails, scanMethods, probeVoiceRelay
	lookupProcessDetails = func(pid int) inspector.ProcessDetails { return details }
	scanMethods = func(path string) (map[string]bool, error) {
		if scans != nil {
			*scans++
		}
		return methods, scanErr
	}
	probeVoiceRelay = func(_ *http.Client, _ int, _ string) voiceRelayProbeResult {
		return voiceRelayUnknown
	}
	t.Cleanup(func() { lookupProcessDetails, scanMethods, probeVoiceRelay = origLookup, origScan, origProbe })
}

func tempBinary(t *testing.T) string {
	p := filepath.Join(t.TempDir(), "language_server")
	if err := os.WriteFile(p, []byte("binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestRefreshCompatibilityReportsMissingFeatures(t *testing.T) {
	bin := tempBinary(t)
	m := allMethods()
	delete(m, "ConvertTrajectoryToMarkdown")
	delete(m, "GetSlashCommands")
	withSeams(t, inspector.ProcessDetails{ExecutablePath: bin, Version: "2.40.1"}, m, nil, nil)

	p := &Proxy{}
	p.refreshCompatibility(inspector.InstanceInfo{PID: 4242})
	c, ready := p.compat.get()
	if !ready || !c.Checked || !c.CoreOK || c.Version != "2.40.1" {
		t.Fatalf("%+v ready=%v", c, ready)
	}
	got := append([]string(nil), c.Unavailable...)
	sort.Strings(got)
	if strings.Join(got, ",") != "export,slash" {
		t.Errorf("unavailable = %v", got)
	}
}

func TestRefreshCompatibilityScansOncePerInstance(t *testing.T) {
	bin := tempBinary(t)
	scans := 0
	withSeams(t, inspector.ProcessDetails{ExecutablePath: bin, Version: "2.22.0"}, allMethods(), nil, &scans)
	p := &Proxy{}
	info := inspector.InstanceInfo{PID: 1}
	p.refreshCompatibility(info)
	p.refreshCompatibility(info)
	p.refreshCompatibility(inspector.InstanceInfo{PID: 1, Port: 9999}) // 只是端口变了，同一个进程
	if scans != 1 {
		t.Errorf("same process/binary must be scanned once, got %d", scans)
	}
	p.refreshCompatibility(inspector.InstanceInfo{PID: 2}) // 新进程（升级后重启）
	if scans != 2 {
		t.Errorf("a new process must be re-checked, got %d", scans)
	}
	// 二进制被替换（升级覆盖安装，PID 不变也不可能，但路径下的文件变了）
	if err := os.WriteFile(bin, []byte("a different, longer binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	p.refreshCompatibility(inspector.InstanceInfo{PID: 2})
	if scans != 3 {
		t.Errorf("a replaced binary must be re-checked, got %d", scans)
	}
}

func TestRefreshCompatibilityUnknownWhenBinaryNotFound(t *testing.T) {
	withSeams(t, inspector.ProcessDetails{Version: "2.22.0"}, nil, nil, nil)
	p := &Proxy{}
	p.refreshCompatibility(inspector.InstanceInfo{PID: 7})
	c, _ := p.compat.get()
	if c.Checked || !c.CoreOK || len(c.Unavailable) != 0 || c.Version != "2.22.0" {
		t.Errorf("no binary path must mean 'unknown', not 'broken': %+v", c)
	}
}

func TestRefreshCompatibilityUnknownWhenScanFails(t *testing.T) {
	bin := tempBinary(t)
	withSeams(t, inspector.ProcessDetails{ExecutablePath: bin}, nil, os.ErrPermission, nil)
	p := &Proxy{}
	p.refreshCompatibility(inspector.InstanceInfo{PID: 7})
	c, _ := p.compat.get()
	if c.Checked || !c.CoreOK || len(c.Unavailable) != 0 {
		t.Errorf("unreadable binary must mean 'unknown': %+v", c)
	}
}

func TestRefreshCompatibilityPrefersDaemonVersion(t *testing.T) {
	bin := tempBinary(t)
	withSeams(t, inspector.ProcessDetails{ExecutablePath: bin, Version: "from-ps"}, allMethods(), nil, nil)
	p := &Proxy{}
	p.refreshCompatibility(inspector.InstanceInfo{PID: 7, Version: "from-daemon"})
	if c, _ := p.compat.get(); c.Version != "from-daemon" {
		t.Errorf("version = %q", c.Version)
	}
}

func TestStatusEndpointCarriesCompatButNoPaths(t *testing.T) {
	bin := tempBinary(t)
	m := allMethods()
	delete(m, "SearchConversations")
	withSeams(t, inspector.ProcessDetails{ExecutablePath: bin, Version: "2.30.0"}, m, nil, nil)

	insp := inspector.NewInspector(5 * time.Second)
	p := NewProxy(insp)
	p.refreshCompatibility(inspector.InstanceInfo{PID: 99})

	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/gateway/status", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	var body struct {
		Compat *Compatibility `json:"compat"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Compat == nil {
		t.Fatalf("compat missing: %s", rec.Body.String())
	}
	if !body.Compat.Checked || !body.Compat.CoreOK || strings.Join(body.Compat.Unavailable, ",") != "search" || body.Compat.Version != "2.30.0" {
		t.Errorf("%+v", body.Compat)
	}
	if strings.Contains(rec.Body.String(), bin) || strings.Contains(rec.Body.String(), "language_server\"") {
		t.Errorf("status must not leak the binary path: %s", rec.Body.String())
	}
}

func TestStatusEndpointBeforeAnyInspectionIsPermissive(t *testing.T) {
	p := NewProxy(inspector.NewInspector(5 * time.Second))
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/gateway/status", nil))
	var body struct {
		Compat *Compatibility `json:"compat"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if body.Compat == nil || body.Compat.Checked || !body.Compat.CoreOK || len(body.Compat.Unavailable) != 0 {
		t.Errorf("before inspection clients must assume everything works: %s", rec.Body.String())
	}
}

func TestDefaultProbeVoiceRelay(t *testing.T) {
	var statusCode int
	var gotCSRF string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/voice/health" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		gotCSRF = r.Header.Get("x-codeium-csrf-token")
		w.WriteHeader(statusCode)
	}))
	defer srv.Close()

	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Transport: localtls.NewLoopbackTransport(), Timeout: 2 * time.Second}

	statusCode = http.StatusNotFound
	if res := defaultProbeVoiceRelay(client, port, "csrf-404"); res != voiceRelayDisabled {
		t.Fatalf("expected voiceRelayDisabled on 404, got %v", res)
	}
	if gotCSRF != "csrf-404" {
		t.Errorf("expected csrf header csrf-404, got %q", gotCSRF)
	}

	statusCode = http.StatusOK
	if res := defaultProbeVoiceRelay(client, port, "csrf-200"); res != voiceRelayEnabled {
		t.Fatalf("expected voiceRelayEnabled on 200, got %v", res)
	}

	statusCode = http.StatusServiceUnavailable
	if res := defaultProbeVoiceRelay(client, port, "csrf-503"); res != voiceRelayUnknown {
		t.Fatalf("expected voiceRelayUnknown on 503 (permissive), got %v", res)
	}

	if res := defaultProbeVoiceRelay(nil, port, "tok"); res != voiceRelayUnknown {
		t.Fatalf("expected voiceRelayUnknown with nil client, got %v", res)
	}
	if res := defaultProbeVoiceRelay(client, 0, "tok"); res != voiceRelayUnknown {
		t.Fatalf("expected voiceRelayUnknown with port 0, got %v", res)
	}
}

func TestRefreshCompatibilityMarksVoiceCallUnavailableOn404(t *testing.T) {
	bin := tempBinary(t)
	withSeams(t, inspector.ProcessDetails{ExecutablePath: bin, Version: "1.5.18"}, allMethods(), nil, nil)
	probeVoiceRelay = func(_ *http.Client, port int, csrf string) voiceRelayProbeResult {
		if port != 33175 || csrf != "tok-agy" {
			t.Errorf("unexpected probe args: port=%d csrf=%q", port, csrf)
		}
		return voiceRelayDisabled
	}

	p := &Proxy{}
	p.refreshCompatibility(inspector.InstanceInfo{PID: 5150, Port: 33175, CSRFToken: "tok-agy"})
	c, ready := p.compat.get()
	if !ready || !c.Checked || !c.CoreOK || c.Version != "1.5.18" {
		t.Fatalf("unexpected compat: %+v ready=%v", c, ready)
	}
	if len(c.MissingRPCs) != 0 {
		t.Errorf("expected no missing RPCs, got %v", c.MissingRPCs)
	}
	if strings.Join(c.Unavailable, ",") != FeatureVoiceCall {
		t.Errorf("expected unavailable=[%s], got %v", FeatureVoiceCall, c.Unavailable)
	}
}

func TestRefreshCompatibilityMarksVoiceCallUnavailableEvenWithoutBinary(t *testing.T) {
	withSeams(t, inspector.ProcessDetails{Version: "1.5.18"}, nil, nil, nil)
	probeVoiceRelay = func(_ *http.Client, _ int, _ string) voiceRelayProbeResult {
		return voiceRelayDisabled
	}

	p := &Proxy{}
	p.refreshCompatibility(inspector.InstanceInfo{PID: 6060, Port: 33175})
	c, ready := p.compat.get()
	if !ready || !c.Checked || !c.CoreOK {
		t.Fatalf("expected checked permissive compat with voice_call disabled, got %+v ready=%v", c, ready)
	}
	if strings.Join(c.Unavailable, ",") != FeatureVoiceCall {
		t.Errorf("expected unavailable=[%s], got %v", FeatureVoiceCall, c.Unavailable)
	}
}

func TestMarkVoiceRelayDisabledAndEnabled(t *testing.T) {
	p := &Proxy{}
	p.markVoiceRelayDisabled()
	p.markVoiceRelayDisabled() // idempotent

	c, ready := p.compat.get()
	if !ready || !c.Checked || !c.CoreOK || strings.Join(c.Unavailable, ",") != FeatureVoiceCall {
		t.Fatalf("after disable: %+v ready=%v", c, ready)
	}

	// Preserve unrelated unavailable features when toggling voice_call.
	p.compat.set("k", Compatibility{Checked: true, CoreOK: true, Unavailable: []string{"search"}})
	p.markVoiceRelayDisabled()
	c, _ = p.compat.get()
	sort.Strings(c.Unavailable)
	if strings.Join(c.Unavailable, ",") != "search,"+FeatureVoiceCall {
		t.Fatalf("expected search + voice_call, got %v", c.Unavailable)
	}

	p.markVoiceRelayEnabled()
	c, _ = p.compat.get()
	if strings.Join(c.Unavailable, ",") != "search" {
		t.Fatalf("expected only search after re-enabling voice_call, got %v", c.Unavailable)
	}
}

func TestScanMethodNamesWithRemotingAcrossChunkBoundaries(t *testing.T) {
	baseWithout := fakeBinary("SendUserCascadeMessage", "GetStatus")
	for _, chunk := range []int{1, 7, 64, 512} {
		got, hasRemoting, err := scanMethodNamesWithRemoting(bytes.NewReader(baseWithout), chunk)
		if err != nil {
			t.Fatal(err)
		}
		if hasRemoting {
			t.Fatalf("chunk=%d: expected hasRemoting=false for binary without RemotingService", chunk)
		}
		if !got["SendUserCascadeMessage"] || !got["GetStatus"] {
			t.Fatalf("chunk=%d: missing expected LS methods: %v", chunk, got)
		}
	}

	for _, marker := range []string{"exa.remoting.RemotingService/ListRemotes", "connect.RemotingServiceHandler.ListRemotes"} {
		for pad := 0; pad < 200; pad += 37 {
			data := append(append(bytes.Repeat([]byte{'a'}, pad), baseWithout...), []byte("\x00"+marker+"\x00")...)
			for _, chunk := range []int{1, 7, 64, 512} {
				got, hasRemoting, err := scanMethodNamesWithRemoting(bytes.NewReader(data), chunk)
				if err != nil {
					t.Fatal(err)
				}
				if !hasRemoting {
					t.Fatalf("marker=%s pad=%d chunk=%d: expected hasRemoting=true", marker, pad, chunk)
				}
				if len(got) != 2 {
					t.Fatalf("marker=%s pad=%d chunk=%d: unexpected methods %v", marker, pad, chunk, got)
				}
			}
		}
	}
}

func TestRefreshCompatibilityMarksRemotesUnavailableWhenAbsentFromBinary(t *testing.T) {
	origLookup, origScanMethods, origScanBinary, origProbe := lookupProcessDetails, scanMethods, scanBinary, probeVoiceRelay
	t.Cleanup(func() {
		lookupProcessDetails, scanMethods, scanBinary, probeVoiceRelay = origLookup, origScanMethods, origScanBinary, origProbe
	})
	scanMethods = nil
	probeVoiceRelay = func(_ *http.Client, _ int, _ string) voiceRelayProbeResult { return voiceRelayUnknown }

	bin := tempBinary(t)
	lookupProcessDetails = func(pid int) inspector.ProcessDetails {
		return inspector.ProcessDetails{ExecutablePath: bin, Version: "2.43.1"}
	}

	// 1. Binary without RemotingService -> compat marks FeatureRemotes unavailable with CoreOK=true.
	scanBinary = func(path string) (map[string]bool, remotesServiceProbeResult, error) {
		return allMethods(), remotesServiceUnavailable, nil
	}
	p := &Proxy{}
	p.refreshCompatibility(inspector.InstanceInfo{PID: 7070})
	c, ready := p.compat.get()
	if !ready || !c.Checked || !c.CoreOK || len(c.MissingRPCs) != 0 {
		t.Fatalf("unexpected compat: %+v ready=%v", c, ready)
	}
	if strings.Join(c.Unavailable, ",") != FeatureRemotes {
		t.Fatalf("expected unavailable=[%s], got %v", FeatureRemotes, c.Unavailable)
	}
	if !p.isRemotesUnavailable() {
		t.Fatalf("expected isRemotesUnavailable()=true")
	}

	// 2. Binary with RemotingService -> FeatureRemotes stays available.
	scanBinary = func(path string) (map[string]bool, remotesServiceProbeResult, error) {
		return allMethods(), remotesServiceAvailable, nil
	}
	p.refreshCompatibility(inspector.InstanceInfo{PID: 7071})
	c, _ = p.compat.get()
	if len(c.Unavailable) != 0 {
		t.Fatalf("expected no unavailable features when RemotingService is present, got %v", c.Unavailable)
	}
	if p.isRemotesUnavailable() {
		t.Fatalf("expected isRemotesUnavailable()=false")
	}
}

func TestMarkRemotesUnavailableAndAvailable(t *testing.T) {
	p := &Proxy{}
	p.markRemotesUnavailable()
	p.markRemotesUnavailable() // idempotent

	c, ready := p.compat.get()
	if !ready || !c.Checked || !c.CoreOK || strings.Join(c.Unavailable, ",") != FeatureRemotes {
		t.Fatalf("after markRemotesUnavailable: %+v ready=%v", c, ready)
	}
	p.compat.set("k", Compatibility{Checked: true, CoreOK: true, Unavailable: []string{"search"}})
	p.markRemotesUnavailable()
	c, _ = p.compat.get()
	sort.Strings(c.Unavailable)
	if strings.Join(c.Unavailable, ",") != FeatureRemotes+",search" {
		t.Fatalf("expected remotes + search, got %v", c.Unavailable)
	}
	p.markRemotesAvailable()
	c, _ = p.compat.get()
	if strings.Join(c.Unavailable, ",") != "search" {
		t.Fatalf("expected only search after markRemotesAvailable, got %v", c.Unavailable)
	}
}

func TestRefreshCompatibilityPreservesRuntimeOverridesAndDropsStaleGen(t *testing.T) {
	withSeams(t, inspector.ProcessDetails{Version: "2.43.1"}, nil, nil, nil)
	probeStarted := make(chan struct{})
	releaseProbe := make(chan struct{})
	probeVoiceRelay = func(_ *http.Client, _ int, _ string) voiceRelayProbeResult {
		close(probeStarted)
		<-releaseProbe
		return voiceRelayDisabled
	}

	p := &Proxy{}
	gen1 := p.compat.beginRefresh(false)
	done := make(chan struct{})
	go func() {
		defer close(done)
		p.refreshCompatibilityForGen(inspector.InstanceInfo{PID: 8080, Port: 33175}, gen1)
	}()

	<-probeStarted
	// Runtime request discovers remotes & environments are unavailable while async compat probe is in flight.
	p.markRemotesUnavailable()
	p.markEnvironmentsUnavailable()
	close(releaseProbe)
	<-done

	if !p.isRemotesUnavailable() || !p.isEnvironmentsUnavailable() {
		c, _ := p.compat.get()
		t.Fatalf("expected async refreshCompatibility to preserve runtime overrides, got %+v", c)
	}
	c, _ := p.compat.get()
	sort.Strings(c.Unavailable)
	want := strings.Join([]string{FeatureEnvironments, FeatureRemotes, FeatureVoiceCall}, ",")
	if strings.Join(c.Unavailable, ",") != want {
		t.Fatalf("expected unavailable=%q, got %v", want, c.Unavailable)
	}

	// Switching to a new upstream resets previous overrides and discards stale generation writes.
	gen2 := p.compat.beginRefresh(true)
	if p.isRemotesUnavailable() || p.isEnvironmentsUnavailable() {
		t.Fatalf("expected beginRefresh(true) to clear previous upstream unavailability")
	}
	if p.compat.setWithMethodsForGen(gen1, "stale-key", Compatibility{Checked: true, CoreOK: true, Unavailable: []string{FeatureRemotes}}, nil) {
		t.Fatalf("expected stale generation write to be rejected")
	}
	if !p.compat.setWithMethodsForGen(gen2, "new-key", Compatibility{Checked: true, CoreOK: true}, nil) {
		t.Fatalf("expected current generation write to succeed")
	}
	if p.isRemotesUnavailable() {
		t.Fatalf("expected new upstream to start with remotes available")
	}
}

// 真实二进制：本机装了 Antigravity 才跑，用来确认扫描器对真实的 150MB 文件有效，且当前 2.22.0 满足全部依赖。
func TestScanRealLanguageServerWhenInstalled(t *testing.T) {
	var candidates = []string{
		"/Applications/Antigravity.app/Contents/Resources/bin/language_server",
	}
	var path string
	for _, c := range candidates {
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			path = c
			break
		}
	}
	if path == "" {
		t.Skip("Antigravity not installed")
	}
	methods, err := scanBinaryMethods(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(methods) < 200 {
		t.Fatalf("only %d methods found in the real binary", len(methods))
	}
	c := evaluateCompatibility(methods, "")
	if !c.CoreOK {
		t.Errorf("the installed Antigravity must satisfy the core features: %+v", c)
	}
	t.Logf("real binary: %d methods, unavailable=%v missing=%v", len(methods), c.Unavailable, c.MissingRPCs)
}
