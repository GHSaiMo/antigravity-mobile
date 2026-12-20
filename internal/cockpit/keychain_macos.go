package cockpit

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"antigravity-mobile/internal/procutil"
)

const (
	// macKeychainSecurityInteractiveLimitBytes stays comfortably under /usr/bin/security -i's
	// 4096-byte interactive line buffer limit (matching agy-powertools Issue #75).
	macKeychainSecurityInteractiveLimitBytes = 3800

	macKeychainCmdTimeout = 8 * time.Second

	macKeychainSecurityBin  = "/usr/bin/security"
	macKeychainOsascriptBin = "/usr/bin/osascript"
)

var (
	errMacKeychainUnavailable = errors.New("macOS keychain unavailable or locked")
	macKeychainUnavailRE      = regexp.MustCompile(`(?i)-25308|-25293|interaction not allowed|keychain.*locked`)
)

type macKeychainCmdResult struct {
	Stdout   []byte
	Stderr   []byte
	ExitCode int
	Err      error
}

// macKeychainExecFn is a test seam so macOS Keychain command construction, JXA fallback,
// error classification, and secret redaction are fully unit-tested on both macOS and Linux CI.
var macKeychainExecFn = runMacKeychainCmd

func runMacKeychainCmd(timeout time.Duration, stdin string, name string, args ...string) macKeychainCmdResult {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	cmd := procutil.HideWindow(exec.CommandContext(ctx, name, args...))
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	exitCode := 0
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			exitCode = exitErr.ExitCode()
		} else {
			exitCode = -1
		}
	}
	return macKeychainCmdResult{
		Stdout:   stdout.Bytes(),
		Stderr:   stderr.Bytes(),
		ExitCode: exitCode,
		Err:      err,
	}
}

func isMacKeychainSafeAttr(s string) bool {
	if s == "" || len(s) > 256 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] == 0x7f {
			return false
		}
	}
	return true
}

func isMacKeychainSingleQuoteSafe(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		b := s[i]
		// macOS `/usr/bin/security -i` still interprets backslash escapes inside single quotes,
		// so reject `\` as well and fall back to binary-safe JXA SecItemAdd/SecItemUpdate.
		if b < 0x20 || b > 0x7e || b == '\'' || b == '\\' {
			return false
		}
	}
	return true
}

func macKeychainJSONQuote(s string) string {
	b, err := json.Marshal(s)
	if err != nil {
		return `""`
	}
	return string(b)
}

func isMacKeychainLockedOutput(stdout, stderr []byte) bool {
	if macKeychainUnavailRE.Match(stderr) || macKeychainUnavailRE.Match(stdout) {
		return true
	}
	return false
}

func redactMacKeychainSecret(msg, secret string) string {
	if msg == "" || secret == "" {
		return msg
	}
	out := strings.ReplaceAll(msg, secret, "[REDACTED]")
	hexSecret := hex.EncodeToString([]byte(secret))
	if hexSecret != "" {
		out = strings.ReplaceAll(out, hexSecret, "[REDACTED]")
	}
	b64Secret := base64.StdEncoding.EncodeToString([]byte(secret))
	if b64Secret != "" {
		out = strings.ReplaceAll(out, b64Secret, "[REDACTED]")
	}
	return out
}

// buildMacKeychainSecurityWriteCommand builds an interactive `/usr/bin/security -i` command line
// when the encoded payload fits safely below the 4096-byte interactive buffer limit.
// Returns (stdinCmd, mode, ok). When ok is false, callers must use buildMacKeychainWriteScript (JXA).
func buildMacKeychainSecurityWriteCommand(service, account, secret string) (string, string, bool) {
	if !isMacKeychainSafeAttr(service) || !isMacKeychainSafeAttr(account) || secret == "" {
		return "", "", false
	}
	svcQ := macKeychainJSONQuote(service)
	acctQ := macKeychainJSONQuote(account)
	prefix := fmt.Sprintf("add-generic-password -U -s %s -a %s -X ", svcQ, acctQ)
	hexPayload := hex.EncodeToString([]byte(secret))
	if len(prefix)+len(hexPayload)+1 < macKeychainSecurityInteractiveLimitBytes {
		return prefix + hexPayload + "\n", "security-hex", true
	}
	if isMacKeychainSingleQuoteSafe(secret) {
		rawCmd := fmt.Sprintf("add-generic-password -U -s %s -a %s -w '%s'\n", svcQ, acctQ, secret)
		if len(rawCmd) < macKeychainSecurityInteractiveLimitBytes {
			return rawCmd, "security-raw", true
		}
	}
	return "", "jxa", false
}

// buildMacKeychainReadScript returns a non-interactive JXA Security.framework script that reads
// a generic password item and prints base64(data) to stdout without exposing secrets in argv.
func buildMacKeychainReadScript(service, account string) string {
	svcQ := macKeychainJSONQuote(service)
	acctQ := macKeychainJSONQuote(account)
	return strings.Join([]string{
		"ObjC.import('Foundation');",
		"ObjC.import('Security');",
		"ObjC.import('stdlib');",
		"let step = 'init';",
		"try {",
		"  if (typeof ObjC.bindFunction === 'function') {",
		"    ObjC.bindFunction('SecKeychainSetUserInteractionAllowed', ['int', ['bool']]);",
		"    ObjC.bindFunction('SecItemCopyMatching', ['int', ['id', 'id*']]);",
		"  }",
		"  if (typeof $.SecKeychainSetUserInteractionAllowed === 'function') $.SecKeychainSetUserInteractionAllowed(false);",
		"  const isRef = v => Boolean(v) && (Object.prototype.toString.call(v) === '[object Ref]' || String(v) === '[object Ref]');",
		"  const toObj = v => (isRef(v) && typeof ObjC.castRefToObject === 'function' ? ObjC.castRefToObject(v) : v);",
		"  const service = $(" + svcQ + ");",
		"  const account = $(" + acctQ + ");",
		"  const kClass = toObj($.kSecClass) || $('class');",
		"  const kGenp = toObj($.kSecClassGenericPassword) || $('genp');",
		"  const kSvc = toObj($.kSecAttrService) || $('svce');",
		"  const kAcct = toObj($.kSecAttrAccount) || $('acct');",
		"  const kRetData = toObj($.kSecReturnData) || $('r_Data');",
		"  const kMatchLimit = toObj($.kSecMatchLimit) || $('m_Limit');",
		"  const kMatchOne = toObj($.kSecMatchLimitOne) || $('m_LimitOne');",
		"  const query = $.NSMutableDictionary.alloc.init;",
		"  query.setObjectForKey(kGenp, kClass);",
		"  query.setObjectForKey(service, kSvc);",
		"  query.setObjectForKey(account, kAcct);",
		"  query.setObjectForKey($.NSNumber.numberWithBool(true), kRetData);",
		"  query.setObjectForKey(kMatchOne, kMatchLimit);",
		"  step = 'copy-matching';",
		"  const outRef = Ref();",
		"  const status = $.SecItemCopyMatching(query, outRef);",
		"  if (status !== 0) { console.log(step + ' OSStatus ' + status); $.exit(1); }",
		"  const dataObj = toObj(outRef[0]);",
		"  if (!dataObj || (typeof dataObj.isNil === 'function' && dataObj.isNil())) { console.log('empty data'); $.exit(1); }",
		"  const b64 = ObjC.unwrap(dataObj.base64EncodedStringWithOptions(0));",
		"  const outData = $(b64 + '\\n').dataUsingEncoding($.NSUTF8StringEncoding);",
		"  $.NSFileHandle.fileHandleWithStandardOutput.writeData(outData);",
		"} catch (e) {",
		"  console.log(step + ' exception: ' + e);",
		"  $.exit(1);",
		"}",
	}, "\n") + "\n"
}

// buildMacKeychainWriteScript returns a JXA Security.framework script that updates an existing
// generic password item in place (preserving existing ACLs) and, when missing (-25300), creates
// it with trusted access for /usr/bin/osascript, /usr/bin/security, and Google's Antigravity
// Team ID partition (teamid:EQHXZ8M8AV) so Antigravity Desktop can read it without modal prompts.
func buildMacKeychainWriteScript(service, account string, secretBytes []byte) string {
	svcQ := macKeychainJSONQuote(service)
	acctQ := macKeychainJSONQuote(account)
	b64Q := macKeychainJSONQuote(base64.StdEncoding.EncodeToString(secretBytes))
	return strings.Join([]string{
		"ObjC.import('Foundation');",
		"ObjC.import('Security');",
		"ObjC.import('stdlib');",
		"let step = 'init';",
		"try {",
		"  if (typeof ObjC.bindFunction === 'function') {",
		"    ObjC.bindFunction('SecItemUpdate', ['int', ['id', 'id']]);",
		"    ObjC.bindFunction('SecItemAdd', ['int', ['id', 'void*']]);",
		"    ObjC.bindFunction('SecTrustedApplicationCreateFromPath', ['int', ['string', 'id*']]);",
		"    ObjC.bindFunction('SecAccessCreate', ['int', ['id', 'id', 'id*']]);",
		"    ObjC.bindFunction('SecAccessCopyMatchingACLList', ['id', ['id', 'id']]);",
		"    ObjC.bindFunction('SecACLSetContents', ['int', ['id', 'void*', 'id', 'int']]);",
		"    ObjC.bindFunction('SecACLCreateWithSimpleContents', ['int', ['id', 'void*', 'id', 'int', 'id*']]);",
		"    ObjC.bindFunction('SecACLUpdateAuthorizations', ['int', ['id', 'id']]);",
		"    ObjC.bindFunction('SecCopyErrorMessageString', ['id', ['int', 'void*']]);",
		"  }",
		"  const isRef = v => Boolean(v) && (Object.prototype.toString.call(v) === '[object Ref]' || String(v) === '[object Ref]');",
		"  const toObj = v => (isRef(v) && typeof ObjC.castRefToObject === 'function' ? ObjC.castRefToObject(v) : v);",
		"  const service = $(" + svcQ + ");",
		"  const account = $(" + acctQ + ");",
		"  const data = $.NSData.alloc.initWithBase64EncodedStringOptions($(" + b64Q + "), 0);",
		"  if (!data || data.isNil()) { console.log('invalid base64 payload'); $.exit(1); }",
		"  step = 'constants';",
		"  const kClass = toObj($.kSecClass) || $('class');",
		"  const kGenp = toObj($.kSecClassGenericPassword) || $('genp');",
		"  const kSvc = toObj($.kSecAttrService) || $('svce');",
		"  const kAcct = toObj($.kSecAttrAccount) || $('acct');",
		"  const kVal = toObj($.kSecValueData) || $('v_Data');",
		"  const kAccess = toObj($.kSecAttrAccess);",
		"  const query = $.NSMutableDictionary.alloc.init;",
		"  query.setObjectForKey(kGenp, kClass);",
		"  query.setObjectForKey(service, kSvc);",
		"  query.setObjectForKey(account, kAcct);",
		"  const attrs = $.NSMutableDictionary.alloc.init;",
		"  attrs.setObjectForKey(data, kVal);",
		"  step = 'update';",
		"  let status = $.SecItemUpdate(query, attrs);",
		"  if (status === -25300) {",
		"    const addQuery = query.mutableCopy;",
		"    addQuery.setObjectForKey(data, kVal);",
		"    const list = $.NSMutableArray.alloc.init;",
		"    for (const path of ['/usr/bin/osascript', '/usr/bin/security']) {",
		"      step = path === '/usr/bin/security' ? 'trusted-security' : 'trusted-self';",
		"      const app = Ref();",
		"      status = $.SecTrustedApplicationCreateFromPath(path, app);",
		"      if (status !== 0) break;",
		"      list.addObject(toObj(app[0]));",
		"    }",
		"    if (status === 0) {",
		"      step = 'access';",
		"      const access = Ref();",
		"      status = $.SecAccessCreate(service, list, access);",
		"      if (status === 0) {",
		"        const accessObj = toObj(access[0]);",
		"        const kPart = toObj($.kSecACLAuthorizationPartitionID) || $('ACLAuthorizationPartitionID');",
		"        const partitionXml = $('<?xml version=\"1.0\" encoding=\"UTF-8\"?><!DOCTYPE plist PUBLIC \"-//Apple//DTD PLIST 1.0//EN\" \"http://www.apple.com/DTDs/PropertyList-1.0.dtd\"><plist version=\"1.0\"><dict><key>Partitions</key><array><string>apple-tool:</string><string>apple:</string><string>teamid:EQHXZ8M8AV</string></array></dict></plist>');",
		"        const existingAcls = $.SecAccessCopyMatchingACLList(accessObj, kPart);",
		"        if (existingAcls && (!existingAcls.isNil || !existingAcls.isNil()) && existingAcls.count > 0) {",
		"          step = 'partition-update';",
		"          status = $.SecACLSetContents(existingAcls.objectAtIndex(0), null, partitionXml, 0);",
		"        } else {",
		"          step = 'partition-create';",
		"          const aclRef = Ref();",
		"          status = $.SecACLCreateWithSimpleContents(accessObj, null, partitionXml, 0, aclRef);",
		"          if (status === 0) {",
		"            step = 'partition-auth';",
		"            const auths = $.NSMutableArray.alloc.init;",
		"            auths.addObject(kPart);",
		"            status = $.SecACLUpdateAuthorizations(toObj(aclRef[0]), auths);",
		"          }",
		"        }",
		"        if (status === 0) {",
		"          if (!kAccess) { status = -50; }",
		"          else {",
		"            step = 'add';",
		"            addQuery.setObjectForKey(accessObj, kAccess);",
		"            status = $.SecItemAdd(addQuery, null);",
		"            if (status === -25299) { step = 'update-after-dup'; status = $.SecItemUpdate(query, attrs); }",
		"          }",
		"        }",
		"      }",
		"    }",
		"  }",
		"  if (status !== 0) {",
		"    const errRef = typeof $.SecCopyErrorMessageString === 'function' ? $.SecCopyErrorMessageString(status, null) : null;",
		"    const errObj = errRef ? toObj(errRef) : null;",
		"    const msg = errObj ? (typeof ObjC.unwrap === 'function' ? ObjC.unwrap(errObj) : String(errObj)) : '';",
		"    console.log(step + ' OSStatus ' + status + (msg ? ': ' + msg : ''));",
		"    $.exit(1);",
		"  }",
		"} catch (e) {",
		"  console.log(step + ' exception: ' + e);",
		"  $.exit(1);",
		"}",
	}, "\n") + "\n"
}

// writeMacKeychainGenericPassword writes a generic password item into the macOS Login Keychain
// without passing secrets in argv. Payloads < 3800 bytes use `/usr/bin/security -i` (hex or
// single-quoted ASCII) with automatic JXA Security.framework fallback; payloads >= 3800 bytes
// bypass security's 4096-byte interactive buffer and go directly to JXA with partition ACL
// (`apple-tool:`, `apple:`, `teamid:EQHXZ8M8AV`).
func writeMacKeychainGenericPassword(service, account, secret string) error {
	if !isMacKeychainSafeAttr(service) || !isMacKeychainSafeAttr(account) {
		return fmt.Errorf("invalid macOS keychain service or account attribute")
	}
	if secret == "" {
		return fmt.Errorf("macOS keychain secret cannot be empty")
	}

	writeViaJXA := func() error {
		script := buildMacKeychainWriteScript(service, account, []byte(secret))
		res := macKeychainExecFn(macKeychainCmdTimeout, script, macKeychainOsascriptBin, "-l", "JavaScript")
		if res.Err == nil && res.ExitCode == 0 {
			return nil
		}
		if isMacKeychainLockedOutput(res.Stdout, res.Stderr) {
			return errMacKeychainUnavailable
		}
		detail := strings.TrimSpace(string(res.Stderr))
		if detail == "" {
			detail = strings.TrimSpace(string(res.Stdout))
		}
		detail = redactMacKeychainSecret(detail, secret)
		if res.Err != nil {
			if detail != "" {
				return fmt.Errorf("osascript keychain write: %w: %s", res.Err, detail)
			}
			return fmt.Errorf("osascript keychain write: %w", res.Err)
		}
		if detail != "" {
			return fmt.Errorf("osascript keychain write (exit %d): %s", res.ExitCode, detail)
		}
		return fmt.Errorf("osascript keychain write failed (exit %d)", res.ExitCode)
	}

	if stdinCmd, _, ok := buildMacKeychainSecurityWriteCommand(service, account, secret); ok {
		res := macKeychainExecFn(macKeychainCmdTimeout, stdinCmd, macKeychainSecurityBin, "-i")
		if res.Err == nil && res.ExitCode == 0 {
			return nil
		}
		if isMacKeychainLockedOutput(res.Stdout, res.Stderr) {
			return errMacKeychainUnavailable
		}
		// Fallback to JXA Security.framework in case the existing item's ACL only trusts osascript
		// or /usr/bin/security -i failed on buffer/update semantics.
		if jxaErr := writeViaJXA(); jxaErr == nil {
			return nil
		} else {
			if errors.Is(jxaErr, errMacKeychainUnavailable) {
				return jxaErr
			}
			secDetail := strings.TrimSpace(string(res.Stderr))
			if secDetail == "" {
				secDetail = strings.TrimSpace(string(res.Stdout))
			}
			secDetail = redactMacKeychainSecret(secDetail, secret)
			if secDetail != "" {
				return fmt.Errorf("security -i (%s) and %w", secDetail, jxaErr)
			}
			return fmt.Errorf("security -i (%v) and %w", res.Err, jxaErr)
		}
	}

	return writeViaJXA()
}

// readMacKeychainGenericPassword reads a generic password item from the macOS Login Keychain.
// When preferJXA is true (e.g. for agy-powertools-account slots), tries non-interactive JXA first
// and falls back to `/usr/bin/security find-generic-password`. Returns (nil, false, nil) when
// the item does not exist (-25300 / exit 44).
func readMacKeychainGenericPassword(service, account string, preferJXA bool) ([]byte, bool, error) {
	if !isMacKeychainSafeAttr(service) || !isMacKeychainSafeAttr(account) {
		return nil, false, fmt.Errorf("invalid macOS keychain service or account attribute")
	}

	readViaJXA := func() (data []byte, found bool, unavailable bool, err error) {
		script := buildMacKeychainReadScript(service, account)
		res := macKeychainExecFn(macKeychainCmdTimeout, script, macKeychainOsascriptBin, "-l", "JavaScript")
		if res.Err == nil && res.ExitCode == 0 {
			b64 := strings.TrimSpace(string(res.Stdout))
			if b64 == "" {
				return nil, false, false, nil
			}
			decoded, decErr := base64.StdEncoding.DecodeString(b64)
			if decErr != nil {
				return nil, false, false, fmt.Errorf("decode osascript keychain payload: %w", decErr)
			}
			return decoded, true, false, nil
		}
		if isMacKeychainLockedOutput(res.Stdout, res.Stderr) {
			return nil, false, true, errMacKeychainUnavailable
		}
		combined := string(res.Stderr) + " " + string(res.Stdout)
		if strings.Contains(combined, "-25300") {
			return nil, false, false, nil
		}
		return nil, false, false, fmt.Errorf("osascript keychain read: %v", res.Err)
	}

	readViaSecurity := func() (data []byte, found bool, unavailable bool, err error) {
		res := macKeychainExecFn(macKeychainCmdTimeout, "", macKeychainSecurityBin, "find-generic-password", "-s", service, "-a", account, "-w")
		if res.Err == nil && res.ExitCode == 0 {
			trimmed := bytes.TrimRight(res.Stdout, "\r\n")
			if len(trimmed) == 0 {
				return nil, false, false, nil
			}
			out := make([]byte, len(trimmed))
			copy(out, trimmed)
			return out, true, false, nil
		}
		if isMacKeychainLockedOutput(res.Stdout, res.Stderr) {
			return nil, false, true, errMacKeychainUnavailable
		}
		if res.ExitCode == 44 {
			return nil, false, false, nil
		}
		return nil, false, false, fmt.Errorf("security keychain read (exit %d): %v", res.ExitCode, res.Err)
	}

	first, second := readViaSecurity, readViaJXA
	if preferJXA {
		first, second = readViaJXA, readViaSecurity
	}

	data, found, unavail, err1 := first()
	if found {
		return data, true, nil
	}
	if unavail {
		return nil, false, errMacKeychainUnavailable
	}

	data2, found2, unavail2, err2 := second()
	if found2 {
		return data2, true, nil
	}
	if unavail2 {
		return nil, false, errMacKeychainUnavailable
	}
	if err1 == nil || err2 == nil {
		// At least one backend definitively reported item not found.
		return nil, false, nil
	}
	return nil, false, err2
}

// buildMacKeychainDeleteScript returns a non-interactive JXA Security.framework script that
// deletes a generic password item, treating errSecItemNotFound (-25300) as success.
func buildMacKeychainDeleteScript(service, account string) string {
	svcQ := macKeychainJSONQuote(service)
	acctQ := macKeychainJSONQuote(account)
	return strings.Join([]string{
		"ObjC.import('Foundation');",
		"ObjC.import('Security');",
		"ObjC.import('stdlib');",
		"let step = 'init';",
		"try {",
		"  if (typeof ObjC.bindFunction === 'function') {",
		"    ObjC.bindFunction('SecKeychainSetUserInteractionAllowed', ['int', ['bool']]);",
		"    ObjC.bindFunction('SecItemDelete', ['int', ['id']]);",
		"    ObjC.bindFunction('SecCopyErrorMessageString', ['id', ['int', 'void*']]);",
		"  }",
		"  if (typeof $.SecKeychainSetUserInteractionAllowed === 'function') $.SecKeychainSetUserInteractionAllowed(false);",
		"  const isRef = v => Boolean(v) && (Object.prototype.toString.call(v) === '[object Ref]' || String(v) === '[object Ref]');",
		"  const toObj = v => (isRef(v) && typeof ObjC.castRefToObject === 'function' ? ObjC.castRefToObject(v) : v);",
		"  const service = $(" + svcQ + ");",
		"  const account = $(" + acctQ + ");",
		"  const kClass = toObj($.kSecClass) || $('class');",
		"  const kGenp = toObj($.kSecClassGenericPassword) || $('genp');",
		"  const kSvc = toObj($.kSecAttrService) || $('svce');",
		"  const kAcct = toObj($.kSecAttrAccount) || $('acct');",
		"  const query = $.NSMutableDictionary.alloc.init;",
		"  query.setObjectForKey(kGenp, kClass);",
		"  query.setObjectForKey(service, kSvc);",
		"  query.setObjectForKey(account, kAcct);",
		"  step = 'delete';",
		"  const status = $.SecItemDelete(query);",
		"  if (status !== 0 && status !== -25300) {",
		"    const errRef = typeof $.SecCopyErrorMessageString === 'function' ? $.SecCopyErrorMessageString(status, null) : null;",
		"    const errObj = errRef ? toObj(errRef) : null;",
		"    const msg = errObj ? (typeof ObjC.unwrap === 'function' ? ObjC.unwrap(errObj) : String(errObj)) : '';",
		"    console.log(step + ' OSStatus ' + status + (msg ? ': ' + msg : ''));",
		"    $.exit(1);",
		"  }",
		"} catch (e) {",
		"  console.log(step + ' exception: ' + e);",
		"  $.exit(1);",
		"}",
	}, "\n") + "\n"
}

// deleteMacKeychainGenericPassword removes a generic password item from the macOS Login Keychain.
// Missing items (exit 44 / OSStatus -25300) are treated as success so cleanup is idempotent.
func deleteMacKeychainGenericPassword(service, account string) error {
	if !isMacKeychainSafeAttr(service) || !isMacKeychainSafeAttr(account) {
		return fmt.Errorf("invalid macOS keychain service or account attribute")
	}

	res := macKeychainExecFn(macKeychainCmdTimeout, "", macKeychainSecurityBin, "delete-generic-password", "-s", service, "-a", account)
	if (res.Err == nil && res.ExitCode == 0) || res.ExitCode == 44 {
		return nil
	}
	if isMacKeychainLockedOutput(res.Stdout, res.Stderr) {
		return errMacKeychainUnavailable
	}

	script := buildMacKeychainDeleteScript(service, account)
	jxaRes := macKeychainExecFn(macKeychainCmdTimeout, script, macKeychainOsascriptBin, "-l", "JavaScript")
	if jxaRes.Err == nil && jxaRes.ExitCode == 0 {
		return nil
	}
	if isMacKeychainLockedOutput(jxaRes.Stdout, jxaRes.Stderr) {
		return errMacKeychainUnavailable
	}
	jxaCombined := strings.TrimSpace(string(jxaRes.Stderr) + " " + string(jxaRes.Stdout))
	if strings.Contains(jxaCombined, "-25300") {
		return nil
	}

	secDetail := strings.TrimSpace(string(res.Stderr))
	if secDetail == "" {
		secDetail = strings.TrimSpace(string(res.Stdout))
	}
	if jxaCombined != "" {
		if secDetail != "" {
			return fmt.Errorf("security delete-generic-password (%s) and osascript keychain delete: %s", secDetail, jxaCombined)
		}
		return fmt.Errorf("osascript keychain delete: %s", jxaCombined)
	}
	if jxaRes.Err != nil {
		return fmt.Errorf("osascript keychain delete: %w", jxaRes.Err)
	}
	return fmt.Errorf("osascript keychain delete failed (exit %d)", jxaRes.ExitCode)
}
