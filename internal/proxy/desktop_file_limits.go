package proxy

import (
	"bytes"
	"log/slog"
	"regexp"
	"strconv"
	"strings"
)

type desktopFileLimitPatch struct {
	name string
	re   *regexp.Regexp
	repl string
}

// desktopFileLimitPatches replaces Antigravity Desktop's hardcoded 20MB / 200MB in-memory
// readFile limits with user-configurable inline preview limits, blocks oversized inline preview
// cleanly without buffering into JS memory, and injects a zero-memory streaming download action
// backed by GET /api/v1/files/raw?download=1.
// Uses identifier-agnostic regexes for patches containing volatile minified variables (e.g.
// c5a->f5a, QE(Zf(a))->WE(ag(a))) so upstream releases keep matching cleanly.
var desktopFileLimitPatches = []desktopFileLimitPatch{
	{
		name: "stat_preview_limit",
		re:   regexp.MustCompile(`let ([a-zA-Z0-9_$]+)((?:,[a-zA-Z0-9_$]+=[a-zA-Z0-9_$]+\(a\.toString\(\),[a-zA-Z0-9_$]+\))?),([a-zA-Z0-9_$]+)=([a-zA-Z0-9_$]+)\.test\(a\.path\.split\("#"\)\[0\]\.split\("\?"\)\[0\]\)(,|;)([a-zA-Z0-9_$]+)=[a-zA-Z0-9_$]+\?209715200:20971520;try\{[a-zA-Z0-9_$]+=([a-zA-Z0-9_$]+)\(await ([a-zA-Z0-9_$]+)\(b\.stat\((a\.toString\(\)|[a-zA-Z0-9_$]+),\{\.\.\.c,maxContentBytes:[a-zA-Z0-9_$]+\?0:20971520\}\)\)\)\}`),
		repl: `let ${1}${2},${3}=${4}.test(a.path.split("#")[0].split("?")[0])${5}${6}=window.__mgyPreviewLimitBytes?window.__mgyPreviewLimitBytes(${3}):(${3}?209715200:20971520);let _mgyStatMax=Math.min(${6},20971520);try{${1}=${7}(await ${8}(b.stat(${9},{...c,maxContentBytes:${3}?0:_mgyStatMax})))}`,
	},
	{
		name: "error_blocked_msg",
		re:   regexp.MustCompile(`if\(([a-zA-Z0-9_$]+)&&[a-zA-Z0-9_$]+\.size>([a-zA-Z0-9_$]+)\)return\{type:"error",error:(?:` + "`File exceeds the \\$\\{[a-zA-Z0-9_$]+/1048576\\}MB display limit \\(\\$\\{Math\\.ceil\\([a-zA-Z0-9_$]+\\.size/1048576\\)\\}MB\\), so it can't be opened or downloaded here\\.`" + `|"File exceeds the "\+String\([a-zA-Z0-9_$]+/1048576\)\+"MB display limit \("\+\s*String\(Math\.ceil\([a-zA-Z0-9_$]+\.size/1048576\)\)\+"MB\), so it can't be opened or downloaded here\."|chrome\.i18n\.getMessage\("[^"]+",\[String\(Math\.ceil\([a-zA-Z0-9_$]+\.size/\s*1048576\)\),String\([a-zA-Z0-9_$]+/\s*1048576\)\]\))\};`),
		repl: "if(${1}&&${1}.size>${2})return{type:\"error\",error:window.__mgyPreviewBlockedMsg?window.__mgyPreviewBlockedMsg(${1}.size,${2}):`File exceeds the $${Math.round(${2}/1048576)}MB preview limit ($${Math.ceil(${1}.size/1048576)}MB). Inline preview is disabled; use Direct Download below.`,mgyDownloadUri:a.toString(),mgyFileSize:${1}.size,mgyConvId:c?.conversationId};",
	},
	{
		name: "srb_cap",
		re:   regexp.MustCompile(`if\(([a-zA-Z0-9_$]+\+[a-zA-Z0-9_$]+\.byteLength)>209715200\)throw Error\("File exceeds the 200MB display limit, so it can't be opened or downloaded here\."\);`),
		repl: `var _mgySrbCap=window.__mgyPreviewLimitBytes?window.__mgyPreviewLimitBytes(!0):209715200;if(${1}>_mgySrbCap)throw Error(window.__mgyPreviewBlockedMsg?window.__mgyPreviewBlockedMsg(${1},_mgySrbCap):"File exceeds the preview limit.");`,
	},
	{
		name: "render_direct_download_btn",
		re:   regexp.MustCompile(`(a\.type==="error"&&a\.error&&([a-zA-Z0-9_$]+)\.createElement\("p",\{className:" text-secondary-foreground mt-4 max-w-full px-16"\},\s*a\.error\))`),
		repl: `${1},a.type==="error"&&a.mgyDownloadUri&&window.__mgyRenderDirectDownloadBtn&&window.__mgyRenderDirectDownloadBtn(${2},a.mgyDownloadUri,a.mgyConvId,a.mgyFileSize)`,
	},
	{
		name: "trigger_direct_download",
		re:   regexp.MustCompile(`if\(([a-zA-Z0-9_$]+)\?\.type==="exists"&&[a-zA-Z0-9_$]+\.data\.kind==="binary"&&a\)\{(var [a-zA-Z0-9_$]+=[a-zA-Z0-9_$]+\([a-zA-Z0-9_$]+\(a\)\))`),
		repl: `if(a&&window.__mgyTriggerDirectDownload&&window.__mgyTriggerDirectDownload(a,(typeof n!=="undefined"&&n!=null?n:(typeof p!=="undefined"?p:void 0)),${1}?.version?.size))return;if(${1}?.type==="exists"&&${1}.data.kind==="binary"&&a){${2}`,
	},
}

func patchDesktopFileLimits(raw []byte) []byte {
	pairs := make([]string, 0, len(desktopFileLimitPatches)*2)
	var missed []string
	for _, p := range desktopFileLimitPatches {
		matches := p.re.FindAllSubmatchIndex(raw, 2)
		if len(matches) != 1 {
			missed = append(missed, p.name+"(count="+strconv.Itoa(len(matches))+")")
			continue
		}
		loc := matches[0]
		oldSnippet := string(raw[loc[0]:loc[1]])
		if bytes.Count(raw, []byte(oldSnippet)) != 1 {
			missed = append(missed, p.name+"(ambiguous)")
			continue
		}
		expanded := string(p.re.Expand(nil, []byte(p.repl), raw, loc))
		pairs = append(pairs, oldSnippet, expanded)
	}
	if len(missed) > 0 {
		slog.Warn("[DesktopFileLimits] One or more bundle patches did not match cleanly",
			"missed_count", len(missed),
			"total_patches", len(desktopFileLimitPatches),
			"missed", strings.Join(missed, ", "),
		)
	}
	if len(pairs) == 0 {
		return raw
	}
	return []byte(strings.NewReplacer(pairs...).Replace(string(raw)))
}
