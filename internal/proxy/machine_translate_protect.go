package proxy

import (
	"encoding/xml"
	"html"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

var (
	machinePrefix    = regexp.MustCompile(`^(?:[ \t]+|> ?|#{1,6}[ \t]+|(?:[-+*]|\d+[.)]|\[[ xX]\])[ \t]+)*`)
	machineSeparator = regexp.MustCompile(`^\|?\s*:?-+:?\s*(?:\|\s*:?-+:?\s*)+\|?$`)
	machineFence     = regexp.MustCompile("^(`{3,}|~{3,})")
	machineCmdPrefix = regexp.MustCompile(`^(?:(?i:(?:Ran|Running|Executed|Executing)\s+command|Ran|Running|Executed|Executing|Command)\s*:\s+|(?:Ran|Running|Executed|Executing)\s+)`)
	// Protect inline code, URLs, paths, placeholders, PowerShell cmdlet invocations (including trailing
	// -Flags / PascalCase property lists such as `Select-Object -First 10 Name, Length, LastWriteTime`
	// and piped cmdlets), PowerShell variables ($_ / $env:PATH), and CLI long/Pascal flags.
	machinePSCmdSpan = `\b(?:Get|Set|New|Remove|Add|Clear|Copy|Move|Rename|Select|Where|Sort|Group|Measure|Format|Out|ConvertTo|ConvertFrom|Import|Export|Invoke|Start|Stop|Restart|Test|Resolve|Join|Split|Write|Read|ForEach|Compare|Tee|Update|Enable|Disable|Register|Unregister|Wait|Watch|Show|Hide|Push|Pop|Enter|Exit|Expand|Compress|Send|Receive|Resume|Suspend|Find|Install|Uninstall|Save|Publish|Trace|Debug|Use)-[A-Z][A-Za-z0-9]+(?:[ \t]+(?:-[A-Za-z][A-Za-z0-9_-]*(?:[:=][^\s,;)]+)?|\$(?:_|[A-Za-z_][A-Za-z0-9_]*(?::[A-Za-z0-9_]+)?)|[A-Z][A-Za-z0-9_]*(?:\.[A-Za-z0-9_]+)*(?:,[ \t]*[A-Z][A-Za-z0-9_]*(?:\.[A-Za-z0-9_]+)*)*|\d+|\*|[|][ \t]*(?:[A-Z][a-z]+-[A-Z][A-Za-z0-9]+|[%?])|"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'))*`
	machineInline    = regexp.MustCompile("``[^\\n]*?``|`[^`\\n]+`|" +
		`(?i:https?://|ftp://|www\.)[^\s<>()]+|` +
		`(?:[A-Za-z]:[\\/]|\\\\|(?:~|\.{1,2})?/|[\w.-]+/)[^\s<>()|]+|` +
		machinePSCmdSpan + `|` +
		`\$(?:_|[A-Za-z_][A-Za-z0-9_]*(?::[A-Za-z0-9_]+)?)\b|` +
		`--[A-Za-z][A-Za-z0-9_-]*(?:=[^\s,;)]+)?|` +
		`\[\[MGY_\d+\]\]|\[REDACTED(?:_[A-Z0-9_]+)?\]|\{\d+\}`)
	machinePlainID   = regexp.MustCompile(`\{(\d+)\}`)
	machineXMLID     = regexp.MustCompile(`<mgy id="(\d+)"\s*/>`)
	machineXMLEntity = regexp.MustCompile(`&(?:#\d+|#x[0-9A-Fa-f]+|[A-Za-z][A-Za-z0-9]+);`)
)

func limitMachineOutput(text string, maxRunes int) string {
	if utf8.RuneCountInString(text) <= maxRunes {
		return text
	}
	return strings.TrimSpace(string([]rune(text)[:maxRunes]))
}

// finalizeMachineOutput 对已还原的机翻结果做基础规整与长度封顶，保留行内代码、引号、反引号和标签字符。
func finalizeMachineOutput(text string, maxRunes int, singleLine bool) string {
	s := reControlChars.ReplaceAllString(text, " ")
	if singleLine {
		s = strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(s)
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	return limitMachineOutput(s, maxRunes)
}

func utf16Units(s string) int {
	units := 0
	for _, r := range s {
		units += utf16.RuneLen(r)
	}
	return units
}

type machineBodyChunk struct {
	text      string
	joiner    string
	translate bool
}

func chunkHasLetters(seg string, asXML bool) bool {
	plain := seg
	if asXML {
		plain = machineXMLID.ReplaceAllString(plain, "")
		plain = machineXMLEntity.ReplaceAllString(plain, "")
	} else {
		plain = machinePlainID.ReplaceAllString(plain, "")
	}
	return strings.IndexFunc(plain, unicode.IsLetter) >= 0
}

// splitMachineBody 将超过单个提供商 UTF-16 上限的保护后正文拆分为多个安全子段，
// 优先在句末标点或空白处切分，且绝不切碎占位符或 XML 实体。
func splitMachineBody(body string, maxUnits int, asXML bool) ([]machineBodyChunk, bool) {
	if utf16Units(body) <= maxUnits {
		return []machineBodyChunk{{text: body, translate: true}}, true
	}
	var spans [][]int
	if asXML {
		spans = append(machineXMLID.FindAllStringIndex(body, -1), machineXMLEntity.FindAllStringIndex(body, -1)...)
		sort.Slice(spans, func(i, j int) bool { return spans[i][0] < spans[j][0] })
	} else {
		spans = machinePlainID.FindAllStringIndex(body, -1)
	}

	var chunks []machineBodyChunk
	for chunkStart := 0; chunkStart < len(body); {
		pos := chunkStart
		units := 0
		lastSentenceCut := -1
		lastSpaceCut := -1
		spanIdx := sort.Search(len(spans), func(i int) bool { return spans[i][0] >= pos })
		exceeded := false

		for pos < len(body) {
			var nextPos, atomUnits int
			var isAtomic bool
			if spanIdx < len(spans) && spans[spanIdx][0] == pos {
				nextPos = spans[spanIdx][1]
				atomUnits = utf16Units(body[pos:nextPos])
				isAtomic = true
			} else {
				r, size := utf8.DecodeRuneInString(body[pos:])
				nextPos = pos + size
				atomUnits = utf16.RuneLen(r)
			}
			if units+atomUnits > maxUnits {
				if pos == chunkStart {
					return nil, false
				}
				exceeded = true
				break
			}
			units += atomUnits
			if isAtomic {
				spanIdx++
			} else {
				r, _ := utf8.DecodeRuneInString(body[pos:nextPos])
				if unicode.IsSpace(r) {
					lastSpaceCut = nextPos
					if pos > chunkStart {
						prev, _ := utf8.DecodeLastRuneInString(body[chunkStart:pos])
						if strings.ContainsRune(".!?;:", prev) {
							lastSentenceCut = nextPos
						}
					}
				} else if strings.ContainsRune("。！？；", r) {
					lastSentenceCut = nextPos
				} else if strings.ContainsRune("，、", r) {
					lastSpaceCut = nextPos
				}
			}
			pos = nextPos
		}

		cut := pos
		if exceeded {
			switch {
			case lastSentenceCut > chunkStart:
				cut = lastSentenceCut
			case lastSpaceCut > chunkStart:
				cut = lastSpaceCut
			}
		}

		rawSeg := body[chunkStart:cut]
		trimmed := strings.TrimSpace(rawSeg)
		nextStart := cut
		for nextStart < len(body) {
			r, size := utf8.DecodeRuneInString(body[nextStart:])
			if !unicode.IsSpace(r) {
				break
			}
			nextStart += size
		}
		joiner := ""
		if nextStart < len(body) {
			hadTrailSpace := false
			if len(rawSeg) > 0 {
				lastR, _ := utf8.DecodeLastRuneInString(rawSeg)
				hadTrailSpace = unicode.IsSpace(lastR)
			}
			if hadTrailSpace || nextStart > cut {
				joiner = " "
			}
		}
		if trimmed != "" {
			chunks = append(chunks, machineBodyChunk{
				text:      trimmed,
				joiner:    joiner,
				translate: chunkHasLetters(trimmed, asXML),
			})
		}
		chunkStart = nextStart
	}
	if len(chunks) == 0 {
		return nil, false
	}
	return chunks, true
}

type machineLine struct {
	original, local, body, suffix string
	values                        []string
}

func stripFenceContainer(raw string, quoteDepth int) (string, bool) {
	rest := raw
	for range quoteDepth {
		rest = strings.TrimLeft(rest, " \t")
		if !strings.HasPrefix(rest, ">") {
			return "", false
		}
		rest = rest[1:]
		if strings.HasPrefix(rest, " ") {
			rest = rest[1:]
		}
	}
	return strings.Trim(rest, " \t\r\n"), true
}

func shouldProtectMachineToken(tok string) bool {
	if tok == "" {
		return false
	}
	switch tok[0] {
	case '`', '[', '{', '/', '~', '$':
		return true
	}
	if strings.HasPrefix(tok, "--") {
		return true
	}
	// PowerShell Verb-Noun cmdlet span (first word matches strict approved Verb-Noun pattern).
	firstWord := tok
	if idx := strings.IndexAny(tok, " \t"); idx > 0 {
		firstWord = tok[:idx]
	}
	if rePowerShellCmdlet.MatchString(firstWord) {
		return true
	}
	lower := strings.ToLower(tok)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") ||
		strings.HasPrefix(lower, "ftp://") || strings.HasPrefix(lower, "www.") {
		return true
	}
	if (len(tok) >= 3 && tok[1] == ':' && (tok[2] == '\\' || tok[2] == '/')) ||
		strings.HasPrefix(tok, `\\`) ||
		strings.HasPrefix(tok, ".") {
		return true
	}
	// Relative POSIX paths: require >=2 slashes (a/b/c), underscore identifier (step_detail/foo),
	// or a file extension in the final segment (docs/guide.md) so ordinary English slash pairs
	// such as "read/write", "and/or", "client/server", "true/false" remain translatable.
	trimmed := strings.TrimRight(tok, ".,;:!?")
	if strings.Count(trimmed, "/") >= 2 || strings.Contains(trimmed, "_") {
		return true
	}
	if slash := strings.LastIndexByte(trimmed, '/'); slash >= 0 && slash+1 < len(trimmed) {
		lastSeg := trimmed[slash+1:]
		if dot := strings.LastIndexByte(lastSeg, '.'); dot > 0 && dot+1 < len(lastSeg) {
			ext := lastSeg[dot+1:]
			if len(ext) <= 10 && ((ext[0] >= 'a' && ext[0] <= 'z') || (ext[0] >= 'A' && ext[0] <= 'Z')) {
				allAlnum := true
				for i := 1; i < len(ext); i++ {
					c := ext[i]
					if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')) {
						allAlnum = false
						break
					}
				}
				if allAlnum {
					return true
				}
			}
		}
	}
	return false
}

func protectMachineText(text string, asXML bool) []machineLine {
	var lines []machineLine
	fence := ""
	fenceQuotes := 0
	// 仅对跨行 PEM 私钥做全文脱敏（保留代码围栏与其余行原貌，单行凭据在真正要出网的文本行上脱敏）。
	text = rePrivateKey.ReplaceAllString(text, "[REDACTED_PRIVATE_KEY]")
	for raw := range strings.SplitAfterSeq(text, "\n") {
		part := machineLine{original: raw, local: raw}
		if fence != "" {
			if closeBody, ok := stripFenceContainer(raw, fenceQuotes); ok && strings.HasPrefix(closeBody, fence) && strings.Trim(closeBody, fence[:1]) == "" {
				fence = ""
				fenceQuotes = 0
			}
			lines = append(lines, part)
			continue
		}
		prefix := machinePrefix.FindString(raw)
		body := strings.TrimRight(raw[len(prefix):], " \t\r\n")
		if marker := machineFence.FindString(body); marker != "" {
			fence = marker
			fenceQuotes = strings.Count(prefix, ">")
		} else if body != "" && !machineSeparator.MatchString(body) {
			// 对出网文本行执行统一凭据脱敏，并将行内代码、URL、路径及占位符替换为本地占位符。
			redactedBody := redactAIText(body)
			suffix := raw[len(prefix)+len(body):]
			part.original = prefix + redactedBody + suffix

			var protected strings.Builder
			pos := 0
			hasText := false
			writeProse := func(segment string) {
				if segment == "" {
					return
				}
				hasText = hasText || strings.IndexFunc(segment, unicode.IsLetter) >= 0
				if asXML {
					_ = xml.EscapeText(&protected, []byte(segment))
				} else {
					protected.WriteString(segment)
				}
			}
			// Check prefixed command lines FIRST ("Ran command: <shell>" / "Ran <shell>") so the leading
			// action label still translates while the entire command tail is protected as one placeholder.
			if loc := machineCmdPrefix.FindStringIndex(redactedBody); loc != nil && loc[1] < len(redactedBody) {
				tail := redactedBody[loc[1]:]
				if looksLikeShellCommand(tail) {
					writeProse(redactedBody[:loc[1]])
					id := strconv.Itoa(len(part.values))
					if asXML {
						protected.WriteString(`<mgy id="` + id + `"/>`)
					} else {
						protected.WriteString("{" + id + "}")
					}
					part.values = append(part.values, tail)
					if hasText {
						part.local, part.body, part.suffix = prefix, protected.String(), suffix
					}
					lines = append(lines, part)
					continue
				}
			}
			// If the entire line is a raw shell command (without an English action prefix), keep it verbatim.
			if looksLikeShellCommand(redactedBody) {
				part.local = prefix + redactedBody + suffix
				lines = append(lines, part)
				continue
			}
			for _, span := range machineInline.FindAllStringIndex(redactedBody, -1) {
				tok := redactedBody[span[0]:span[1]]
				if !shouldProtectMachineToken(tok) {
					continue
				}
				writeProse(redactedBody[pos:span[0]])
				id := strconv.Itoa(len(part.values))
				if asXML {
					protected.WriteString(`<mgy id="` + id + `"/>`)
				} else {
					protected.WriteString("{" + id + "}")
				}
				part.values = append(part.values, tok)
				pos = span[1]
			}
			writeProse(redactedBody[pos:])
			if hasText {
				part.local, part.body, part.suffix = prefix, protected.String(), suffix
			}
		}
		lines = append(lines, part)
	}
	return lines
}

func (line machineLine) restore(reply string, asXML bool) (string, bool) {
	if line.body == "" {
		return line.local, true
	}
	reply = strings.TrimSpace(reply)
	if reply == "" || strings.ContainsAny(reply, "\r\n") {
		return "", false
	}
	pattern := machinePlainID
	if asXML {
		pattern = machineXMLID
	}
	seen := make([]bool, len(line.values))
	spans := pattern.FindAllStringSubmatchIndex(reply, -1)
	if len(spans) != len(seen) {
		return "", false
	}
	var result strings.Builder
	result.WriteString(line.local)
	pos := 0
	for _, span := range spans {
		id, err := strconv.Atoi(reply[span[2]:span[3]])
		if err != nil || id >= len(seen) || seen[id] || strconv.Itoa(id) != reply[span[2]:span[3]] {
			return "", false
		}
		seen[id] = true
		segment := reply[pos:span[0]]
		if asXML {
			if strings.ContainsAny(segment, "<>") {
				return "", false
			}
			segment = html.UnescapeString(segment)
		}
		result.WriteString(segment)
		result.WriteString(line.values[id])
		pos = span[1]
	}
	tail := reply[pos:]
	if asXML {
		if strings.ContainsAny(tail, "<>") {
			return "", false
		}
		tail = html.UnescapeString(tail)
	}
	result.WriteString(tail)
	result.WriteString(line.suffix)
	return result.String(), true
}
