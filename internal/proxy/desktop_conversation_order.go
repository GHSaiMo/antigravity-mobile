package proxy

import (
	"bytes"
	_ "embed"
	"log/slog"
	"regexp"
	"strconv"
	"strings"
)

//go:embed desktop_conversation_order.js
var desktopConversationOrderJS string

type desktopOrderPatch struct {
	name     string
	re       *regexp.Regexp
	repl     string
	altRe    *regexp.Regexp
	altRepl  string
	optional bool // legacy feature-flag unblock already natively enabled in Antigravity 2.42+
}

// The desktop workbench is served by Antigravity. These structural regex signatures target the
// 2.36.0–2.43.0+ list comparators, settings, and sidebar reordering hooks while capturing
// minified identifiers dynamically so routine upstream minifier renames do not break injection.
// Leave the bundle intact (with an explicit warning log) when any signature misses or is ambiguous.
var reConversationRowIndented = regexp.MustCompile(`cascadeId:[a-zA-Z0-9_$]+,variant:[a-zA-Z0-9_$]+="sidebar",[^}]{0,200}isIndented:([a-zA-Z0-9_$]+)`)
var reEzeListKeys = regexp.MustCompile(`function [a-zA-Z0-9_$]+\(a\)\{var \{groupBy:[a-zA-Z0-9_$]+,visibleProjectIds:[a-zA-Z0-9_$]+,scopedIds:[a-zA-Z0-9_$]+,listKeys:([a-zA-Z0-9_$]+),`)
var reVxeLiveListKeys = regexp.MustCompile(`function [a-zA-Z0-9_$]+\(\{conversationIds:[a-zA-Z0-9_$]+,liveConversationIds:[a-zA-Z0-9_$]+,liveConversationIdsByPrompt:[a-zA-Z0-9_$]+,listKeys:[a-zA-Z0-9_$]+,liveListKeys:([a-zA-Z0-9_$]+),`)

var desktopConversationOrderPatches = []desktopOrderPatch{
	{
		// Antigravity 2.43.0+: enrich pre-indexed listKeys entries with creation timestamps so
		// ID-based sidebar/folder/group comparators can sort by creation time without extra Redux reads.
		name:     "list_key_created_ms",
		re:       regexp.MustCompile(`(function [a-zA-Z0-9_$]+\(a,b,c\)\{var \{isAutomation:[a-zA-Z0-9_$]+,isPlugin:[a-zA-Z0-9_$]+\}=[a-zA-Z0-9_$]+\(a\);return\{projectId:a\.trajectoryMetadata\?\.projectId\?\?"",cloud:!!a\.cloud,workspaceUri:b\[[a-zA-Z0-9_$]+\]\?\?"",sidecar:[a-zA-Z0-9_$]+\?"automation":[a-zA-Z0-9_$]+\?"plugin":void 0,conversationGroupId:a\.annotations\?\.conversationGroupId\?\?"",hasUpdatedTime:\(c\?c\[0\]:[a-zA-Z0-9_$]+\(a,"lastUpdated"\)\)>0,hasPromptTime:\(c\?c\[1\]:[a-zA-Z0-9_$]+\(a,"lastPrompt"\)\)>0)(\}\})`),
		repl:     `${1},createdMs:mgyDesktopConversationOrder.creationTime(a)${2}`,
		optional: true,
	},
	{
		name:     "list_key_equality_created_ms",
		re:       regexp.MustCompile(`(function [a-zA-Z0-9_$]+\(a,b\)\{return a\.projectId===b\.projectId&&a\.cloud===b\.cloud&&a\.workspaceUri===b\.workspaceUri&&a\.sidecar===b\.sidecar&&a\.conversationGroupId===b\.conversationGroupId&&a\.hasUpdatedTime===b\.hasUpdatedTime&&a\.hasPromptTime===b\.hasPromptTime)(\})`),
		repl:     `${1}&&a.createdMs===b.createdMs${2}`,
		optional: true,
	},
	{
		name:    "sortRows_custom_hook",
		re:      regexp.MustCompile(`function ([a-zA-Z0-9_$]+)\(a,b,c\)\{return b==="custom"\?`),
		repl:    `function ${1}(a,b,c){if(mgyDesktopConversationOrder.byCreation)return mgyDesktopConversationOrder.sortRows(a,c??[]);return b==="custom"?`,
		altRe:   regexp.MustCompile(`(function [a-zA-Z0-9_$]+\(a,b,\{showAutomations:[a-zA-Z0-9_$]+=!0,showPlugins:[a-zA-Z0-9_$]+=!0,recentIds:[a-zA-Z0-9_$]+,conversationFilters:[a-zA-Z0-9_$]+,manualOrder:([a-zA-Z0-9_$]+)\}\)\{[\s\S]{0,240}?return )([a-zA-Z0-9_$]+\?[a-zA-Z0-9_$]+\(a,[a-zA-Z0-9_$]+\):a)(\})`),
		altRepl: `${1}mgyDesktopConversationOrder.byCreation?mgyDesktopConversationOrder.sortIDsByListKeys(a,b,${2}??[]):${3}${4}`,
	},
	{
		name:    "sortRows_group_hook",
		re:      regexp.MustCompile(`function ([a-zA-Z0-9_$]+)\(a,b,c\)\{return ([a-zA-Z0-9_$]+)\(a,\{sortMode:b,`),
		repl:    `function ${1}(a,b,c){if(mgyDesktopConversationOrder.byCreation)return mgyDesktopConversationOrder.sortRows(a,c??[]);return ${2}(a,{sortMode:b,`,
		altRe:   regexp.MustCompile(`sortMode:([a-zA-Z0-9_$]+)\.sortMode,items:[a-zA-Z0-9_$]+\.sortMode==="custom"\?([a-zA-Z0-9_$]+)\(([a-zA-Z0-9_$]+),[a-zA-Z0-9_$]+\.conversationIds\):[a-zA-Z0-9_$]+`),
		altRepl: `sortMode:mgyDesktopConversationOrder.byCreation?"custom":${1}.sortMode,items:mgyDesktopConversationOrder.byCreation?mgyDesktopConversationOrder.sortRowsByListKeys(${3},__MGY_VXE_LIVELISTKEYS__,${1}.conversationIds):${1}.sortMode==="custom"?${2}(${3},${1}.conversationIds):${3}`,
	},
	{
		name: "pinned_custom_selector_guard",
		re:   regexp.MustCompile(`\[d\]=([a-zA-Z0-9_$]+)\(\),f=([a-zA-Z0-9_$]+)\(g=>\{if\(d==="custom"\)return ([a-zA-Z0-9_$]+);`),
		repl: `[d]=${1}(),f=${2}(g=>{if(d==="custom"&&!mgyDesktopConversationOrder.byCreation)return ${3};`,
	},
	{
		name: "pinned_time_selector",
		re:   regexp.MustCompile(`\(g\[l\]=d==="last_user_prompt"\?([a-zA-Z0-9_$]+)\(k\)\?\?0:([a-zA-Z0-9_$]+)\(k\)\?\?0\);`),
		repl: `(g[l]=mgyDesktopConversationOrder.byCreation?mgyDesktopConversationOrder.creationTime(k):d==="last_user_prompt"?${1}(k)??0:${2}(k)??0);`,
	},
	{
		name: "pinned_sort_memo",
		re:   regexp.MustCompile(`return d!=="custom"\?([a-zA-Z0-9_$]+)\(g,\{sortMode:d,conversationIds:\[\]\},h=>h,h=>f\[h\]\?\?0\):([a-zA-Z0-9_$]+)\(g,c\)`),
		repl: `if(mgyDesktopConversationOrder.byCreation)return ${1}(g,{sortMode:"custom",conversationIds:c},h=>h,h=>f[h]??-Infinity);return d!=="custom"?${1}(g,{sortMode:d,conversationIds:[]},h=>h,h=>f[h]??0):${2}(g,c)`,
	},
	{
		name:    "sortIDs_hook",
		re:      regexp.MustCompile(`function ([a-zA-Z0-9_$]+)\(a,b,c\)\{return c==="last_user_prompt"\?`),
		repl:    `function ${1}(a,b,c){if(mgyDesktopConversationOrder.byCreation)return mgyDesktopConversationOrder.sortIDs(b,d=>mgyDesktopConversationOrder.creationTime(a?.summaries?.[d]));return c==="last_user_prompt"?`,
		altRe:   regexp.MustCompile(`(function [a-zA-Z0-9_$]+\(a=!0,b="lastUpdated"\)\{[\s\S]{0,260}?return\{summaries:\{summaries:([a-zA-Z0-9_$]+)\},orderedIds:)([a-zA-Z0-9_$]+\.orderedIds)(,currentWorkspaceUri:)`),
		altRepl: `${1}mgyDesktopConversationOrder.byCreation?mgyDesktopConversationOrder.sortIDs(${3},_id=>mgyDesktopConversationOrder.creationTime(${2}?.[_id])):${3}${4}`,
	},
	{
		name:    "general_settings_control",
		re:      regexp.MustCompile(`title:"General",description:"Configure agent execution, queued message delivery, and permissions\."\},([a-zA-Z0-9_$]+)\.createElement\("div",\{className:"space-y-6"\},`),
		repl:    `title:"General",description:"Configure agent execution, queued message delivery, and permissions."},${1}.createElement("div",{className:"space-y-6"},mgyDesktopConversationOrder.control(${1}.createElement),`,
		altRe:   regexp.MustCompile(`(\{title:[a-zA-Z0-9_$]+,description:[a-zA-Z0-9_$]+\},([a-zA-Z0-9_$]+)\.createElement\("div",\{className:"space-y-6"\},)([a-zA-Z0-9_$]+&&[a-zA-Z0-9_$]+\.createElement\([a-zA-Z0-9_$]+,\{title:[a-zA-Z0-9_$]+,id:"general-interface-layout"\})`),
		altRepl: `${1}mgyDesktopConversationOrder.control(${2}.createElement),${3}`,
	},
	{
		name: "sidebar_sort_lock_flag",
		re:   regexp.MustCompile(`("projectsSortBy",[^,]+,[^,]+,"last_updated"\),([a-zA-Z0-9_$]+)=)([a-zA-Z0-9_$]+&&(?:\()?a==="sidebar"(?:\|\|[a-zA-Z0-9_$]+\))?&&)`),
		repl: `${1}!mgyDesktopConversationOrder.byCreation&&${3}`,
	},
	{
		name: "sidebar_effective_sort_mode",
		re:   regexp.MustCompile(`,([a-zA-Z0-9_$]+)=([a-zA-Z0-9_$]+)\?([a-zA-Z0-9_$]+)\?"last_user_prompt":"last_updated":\s*([a-zA-Z0-9_$]+),`),
		repl: `,${1}=mgyDesktopConversationOrder.byCreation?"custom":${2}?${3}?"last_user_prompt":"last_updated":${4},`,
	},
	{
		name:    "group_sort_mode_override",
		re:      regexp.MustCompile(`var ([a-zA-Z0-9_$]+)=([a-zA-Z0-9_$]+\([a-zA-Z0-9_$]+\[[a-zA-Z0-9_$]+\.id\]\?\.sortMode\)\?\?"last_updated");`),
		repl:    `var ${1}=mgyDesktopConversationOrder.byCreation?"custom":${2};`,
		altRe:   regexp.MustCompile(`(id:[a-zA-Z0-9_$]+\([a-zA-Z0-9_$]+\.id\),sortMode:)([a-zA-Z0-9_$]+\.sortMode\?\?"last_updated")(,items:[a-zA-Z0-9_$]+\.items)`),
		altRepl: `${1}mgyDesktopConversationOrder.byCreation?"custom":(${2})${3}`,
	},
	{
		name:    "sort_mode_change_callback",
		re:      regexp.MustCompile(`var ([a-zA-Z0-9_$]+)=\(0,([a-zA-Z0-9_$]+)\.useCallback\)\(([a-zA-Z0-9_$]+)=>\s*\{([a-zA-Z0-9_$]+)===\s*"custom"&&([a-zA-Z0-9_$]+)\.length===0&&([a-zA-Z0-9_$]+)\(([a-zA-Z0-9_$]+)\(([a-zA-Z0-9_$]+),([a-zA-Z0-9_$]+),([a-zA-Z0-9_$]+)\)\.map\(([a-zA-Z0-9_$]+)=>[a-zA-Z0-9_$]+\.cascadeId\)\);([a-zA-Z0-9_$]+)\([a-zA-Z0-9_$]+\)\}`),
		repl:    `var ${1}=(0,${2}.useCallback)(${3}=>{if(mgyDesktopConversationOrder.byCreation&&${3}!=="custom"){${12}(${3});mgyDesktopConversationOrder.changeMode("activity");return}${4}==="custom"&&${5}.length===0&&${6}(${7}(${8},${9},${10}).map(${11}=>${11}.cascadeId));${12}(${3})}`,
		altRe:   regexp.MustCompile(`var ([a-zA-Z0-9_$]+)=\(0,([a-zA-Z0-9_$]+)\.useCallback\)\(([a-zA-Z0-9_$]+)=>\{if\(([a-zA-Z0-9_$]+)==="custom"&&([a-zA-Z0-9_$]+)\.length===0\)\{let \{orderedLiveIds:([a-zA-Z0-9_$]+)\}=\s*([a-zA-Z0-9_$]+)\(([a-zA-Z0-9_$]+)==="last_user_prompt"\?"lastPrompt":"lastUpdated"\);([a-zA-Z0-9_$]+)\(\[\.\.\.[a-zA-Z0-9_$]+\]\)\}([a-zA-Z0-9_$]+)\([a-zA-Z0-9_$]+\)\}`),
		altRepl: `var ${1}=(0,${2}.useCallback)(${3}=>{if(mgyDesktopConversationOrder.byCreation&&${3}!=="custom"){${10}(${3});mgyDesktopConversationOrder.changeMode("activity");return}if(${4}==="custom"&&${5}.length===0){let {orderedLiveIds:${6}}=${7}(${8}==="last_user_prompt"?"lastPrompt":"lastUpdated");${9}([...${6}])}${10}(${3})}`,
	},
	{
		name:     "reorder_main_creation_seed",
		re:       regexp.MustCompile(`(var \{state:[a-zA-Z0-9_$]+,liveKeys:([a-zA-Z0-9_$]+),coordSet:[a-zA-Z0-9_$]+\}=[a-zA-Z0-9_$]+\(\),([a-zA-Z0-9_$]+)=([a-zA-Z0-9_$]+)=>)([a-zA-Z0-9_$]+)==="custom"\?([a-zA-Z0-9_$]+)\([a-zA-Z0-9_$]+,([a-zA-Z0-9_$]+)\):[a-zA-Z0-9_$]+`),
		repl:     `${1}mgyDesktopConversationOrder.byCreation?mgyDesktopConversationOrder.sortIDsByListKeys(${4},${2},${7}):${5}==="custom"?${6}(${4},${7}):${4}`,
		optional: true,
	},
	{
		name: "drag_drop_target_guard",
		re:   regexp.MustCompile(`getReorder:([a-zA-Z0-9_$]+)=>\{if\(([a-zA-Z0-9_$]+\.dropTarget)\)return(\{kind:"(?:split|zone)",target:[a-zA-Z0-9_$]+\.dropTarget\});`),
		repl: `getReorder:${1}=>{if(${2})return mgyDesktopConversationOrder.byCreation?null:${3};`,
	},
	{
		name: "drag_cross_section_guard",
		re:   regexp.MustCompile(`var ([a-zA-Z0-9_$]+)=([a-zA-Z0-9_$]+)\(([a-zA-Z0-9_$]+)\),([a-zA-Z0-9_$]+)=([a-zA-Z0-9_$]+===[a-zA-Z0-9_$]+);if\((![a-zA-Z0-9_$]+\|\|[a-zA-Z0-9_$]+&&[a-zA-Z0-9_$]+!==[a-zA-Z0-9_$]+)\)\{`),
		repl: `var ${1}=${2}(${3}),${4}=${5};if((!mgyDesktopConversationOrder.byCreation||${4})&&(${6})){`,
	},
	{
		name: "keyboard_cross_section_move_guard",
		re:   regexp.MustCompile(`c=c\[d\+h\];if\(!c\)return null;b=b==="up"\?c\.rowIds\.length:0;`),
		repl: `if(mgyDesktopConversationOrder.byCreation)return null;c=c[d+h];if(!c)return null;b=b==="up"?c.rowIds.length:0;`,
	},
	{
		name:    "folder_sort_by_creation_hook",
		re:      regexp.MustCompile(`var ([a-zA-Z0-9_$]+)=\(a,b,c,d,f=\(\)=>!1\)=>\{`),
		repl:    `var ${1}=(a,b,c,d,f=()=>!1)=>{if(mgyDesktopConversationOrder.byCreation)return mgyDesktopConversationOrder.sortFoldersByCreation(a,b,d,f);`,
		altRe:   regexp.MustCompile(`function ([a-zA-Z0-9_$]+)\(a,b,c,d,f,g=\(\)=>!1\)\{`),
		altRepl: `function ${1}(a,b,c,d,f,g=()=>!1){if(mgyDesktopConversationOrder.byCreation)return mgyDesktopConversationOrder.sortFoldersByCreationFromListKeys(a,b,c,f,g);`,
	},
	{
		name: "folder_sort_default_mode",
		re:   regexp.MustCompile(`(\[[a-zA-Z0-9_$]+,[a-zA-Z0-9_$]+\]=[a-zA-Z0-9_$]+\("projectsFolderSortBy",[a-zA-Z0-9_$]+,[a-zA-Z0-9_$]+,)"custom"\)`),
		repl: `${1}"last_updated")`,
	},
	{
		name:    "folder_initial_seed_guard",
		re:      regexp.MustCompile(`(![a-zA-Z0-9_$]+\|\|[a-zA-Z0-9_$]+\|\|[a-zA-Z0-9_$]+!=="custom"\|\|)([a-zA-Z0-9_$]+\.length>0\|\|[a-zA-Z0-9_$]+\.length===0\|\|[a-zA-Z0-9_$]+\([a-zA-Z0-9_$]+\([^)]+\)\))`),
		repl:    `${1}!mgyDesktopConversationOrder.hasExplicitFolderOrder()||${2}`,
		altRe:   regexp.MustCompile(`(if\(![a-zA-Z0-9_$]+\|\|[a-zA-Z0-9_$]+\|\|[a-zA-Z0-9_$]+!=="custom"\|\|)([a-zA-Z0-9_$]+\.length>0\|\|[a-zA-Z0-9_$]+\.length===0\)return;)`),
		altRepl: `${1}!mgyDesktopConversationOrder.hasExplicitFolderOrder()||${2}`,
	},
	{
		name:    "folder_order_sticky_memo",
		re:      regexp.MustCompile(`var ([a-zA-Z0-9_$]+)=\(0,([a-zA-Z0-9_$]+)\.useMemo\)\(\(\)=>\{if\(([a-zA-Z0-9_$]+)==="last_updated"\|\|[a-zA-Z0-9_$]+==="last_user_prompt"\)return ([a-zA-Z0-9_$]+)\(([a-zA-Z0-9_$]+),([a-zA-Z0-9_$]+),[a-zA-Z0-9_$]+,([a-zA-Z0-9_$]+),([a-zA-Z0-9_$]+)\)\.map\(([a-zA-Z0-9_$]+)\);if\(([a-zA-Z0-9_$]+)\.length===0\)`),
		repl:    `var ${1}=(0,${2}.useMemo)(()=>{if(mgyDesktopConversationOrder.lockFolderOrder)return mgyDesktopConversationOrder.orderFoldersSticky(${5},${6},${7},${8},${10}).map(${9});if(${3}==="last_updated"||${3}==="last_user_prompt")return ${4}(${5},${6},${3},${7},${8}).map(${9});if(${10}.length===0)`,
		altRe:   regexp.MustCompile(`([a-zA-Z0-9_$]+)=\(0,([a-zA-Z0-9_$]+)\.useMemo\)\(\(\)=>\{if\(([a-zA-Z0-9_$]+)==="last_updated"\|\|[a-zA-Z0-9_$]+==="last_user_prompt"\)return ([a-zA-Z0-9_$]+)\(([a-zA-Z0-9_$]+),([a-zA-Z0-9_$]+),([a-zA-Z0-9_$]+),[a-zA-Z0-9_$]+,([a-zA-Z0-9_$]+),([a-zA-Z0-9_$]+)\)\.map\(([a-zA-Z0-9_$]+)\);if\(([a-zA-Z0-9_$]+)\.length===0\)`),
		altRepl: `${1}=(0,${2}.useMemo)(()=>{if(mgyDesktopConversationOrder.lockFolderOrder)return mgyDesktopConversationOrder.orderFoldersStickyFromListKeys(${5},${6},${7},${8},${9},${11}).map(${10});if(${3}==="last_updated"||${3}==="last_user_prompt")return ${4}(${5},${6},${7},${3},${8},${9}).map(${10});if(${11}.length===0)`,
	},
	{
		name:    "repo_group_sort_lock",
		re:      regexp.MustCompile(`(h==="last_updated"\|\|h==="last_user_prompt"\?[a-zA-Z0-9_$]+\.sort\(\(([a-zA-Z0-9_$]+),([a-zA-Z0-9_$]+)\)=>[a-zA-Z0-9_$]+\.lastUpdated!==[a-zA-Z0-9_$]+\.lastUpdated\?[a-zA-Z0-9_$]+\.lastUpdated-\s*[a-zA-Z0-9_$]+\.lastUpdated:[a-zA-Z0-9_$]+\.label\.localeCompare\([a-zA-Z0-9_$]+\.label\)\):[a-zA-Z0-9_$]+\.sort\(\([a-zA-Z0-9_$]+,[a-zA-Z0-9_$]+\)=>[a-zA-Z0-9_$]+\.label\.localeCompare\([a-zA-Z0-9_$]+\.label\)\));`),
		repl:    `mgyDesktopConversationOrder.lockFolderOrder||(${1});`,
		altRe:   regexp.MustCompile(`(([a-zA-Z0-9_$]+)==="last_updated"\|\|[a-zA-Z0-9_$]+==="last_user_prompt"\?[a-zA-Z0-9_$]+\.sort\(\(([a-zA-Z0-9_$]+),([a-zA-Z0-9_$]+)\)=>[a-zA-Z0-9_$]+\.rank!==[a-zA-Z0-9_$]+\.rank\?[a-zA-Z0-9_$]+\.rank-\s*[a-zA-Z0-9_$]+\.rank:[a-zA-Z0-9_$]+\.label\.localeCompare\([a-zA-Z0-9_$]+\.label\)\):[a-zA-Z0-9_$]+\.sort\(\([a-zA-Z0-9_$]+,[a-zA-Z0-9_$]+\)=>[a-zA-Z0-9_$]+\.label\.localeCompare\([a-zA-Z0-9_$]+\.label\)\));`),
		altRepl: `mgyDesktopConversationOrder.lockFolderOrder||(${1});`,
	},
	{
		name:    "unindexed_folder_sort_lock",
		re:      regexp.MustCompile(`(h==="last_updated"\|\|h==="last_user_prompt"\?([a-zA-Z0-9_$]+)\.sort\(\(([a-zA-Z0-9_$]+),\s*([a-zA-Z0-9_$]+)\)=>[a-zA-Z0-9_$]+\.lastUpdated!==[a-zA-Z0-9_$]+\.lastUpdated\?[a-zA-Z0-9_$]+\.lastUpdated-\s*[a-zA-Z0-9_$]+\.lastUpdated:(?:[a-zA-Z0-9_$]+\.sortLabel\.localeCompare\([a-zA-Z0-9_$]+\.sortLabel\)|[a-zA-Z0-9_$]+\([a-zA-Z0-9_$]+,\s*[a-zA-Z0-9_$]+\))\):[a-zA-Z0-9_$]+\.sort\((?:\([a-zA-Z0-9_$]+,\s*[a-zA-Z0-9_$]+\)=>[a-zA-Z0-9_$]+\.sortLabel\.localeCompare\([a-zA-Z0-9_$]+\.sortLabel\)|[a-zA-Z0-9_$]+)\))`),
		repl:    `mgyDesktopConversationOrder.lockFolderOrder?mgyDesktopConversationOrder.sortUnindexedFolders(${2},d):(${1})`,
		altRe:   regexp.MustCompile(`(([a-zA-Z0-9_$]+)==="last_updated"\|\|[a-zA-Z0-9_$]+==="last_user_prompt"\?([a-zA-Z0-9_$]+)\.sort\(\(([a-zA-Z0-9_$]+),\s*([a-zA-Z0-9_$]+)\)=>[a-zA-Z0-9_$]+\.rank!==[a-zA-Z0-9_$]+\.rank\?[a-zA-Z0-9_$]+\.rank-\s*[a-zA-Z0-9_$]+\.rank:[a-zA-Z0-9_$]+\([a-zA-Z0-9_$]+,\s*[a-zA-Z0-9_$]+\)\):[a-zA-Z0-9_$]+\.sort\([a-zA-Z0-9_$]+\))`),
		altRepl: `mgyDesktopConversationOrder.lockFolderOrder?mgyDesktopConversationOrder.sortUnindexedFolders(${3},__MGY_EZE_LISTKEYS__):(${1})`,
	},
	{
		name: "pinned_workspaces_sidebar_flag",
		re:   regexp.MustCompile(`(\[[a-zA-Z0-9_$]+,\s*[a-zA-Z0-9_$]+\]=[a-zA-Z0-9_$]+\(\),\s*([a-zA-Z0-9_$]+)=a==="sidebar")&&[a-zA-Z0-9_$]+(,\s*[a-zA-Z0-9_$]+=\(0,[a-zA-Z0-9_$]+\.useMemo\)\(\(\)=>)`),
		repl: `${1}${3}`,
	},
	{
		name: "pinned_workspace_context_flag",
		re:   regexp.MustCompile(`([a-zA-Z0-9_$]+=)[a-zA-Z0-9_$]+\(\)&&([a-zA-Z0-9_$]+&&[a-zA-Z0-9_$]+&&[a-zA-Z0-9_$]+!==\s*"outside-of-project"\?[a-zA-Z0-9_$]+:void 0)`),
		repl: `${1}${2}`,
	},
	{
		name:     "sortable_list_flag_enable",
		re:       regexp.MustCompile(`(function [a-zA-Z0-9_$]+\(a,b,c=!1,d\)\{var f=)[a-zA-Z0-9_$]+\(\),`),
		repl:     `${1}!0,`,
		optional: true,
	},
	{
		name:     "sortable_project_ids_ref",
		re:       regexp.MustCompile(`([a-zA-Z0-9_$]+\.current=)[a-zA-Z0-9_$]+\?([a-zA-Z0-9_$]+\.map\([a-zA-Z0-9_$]+=>[a-zA-Z0-9_$]+\.id\)):\[\];`),
		repl:     `${1}${2};`,
		optional: true,
	},
	{
		name: "sortable_project_filter_memo",
		re:   regexp.MustCompile(`(var [a-zA-Z0-9_$]+=\(0,[a-zA-Z0-9_$]+\.useMemo\)\(\(\)=>)\([a-zA-Z0-9_$]+\?([a-zA-Z0-9_$]+):[a-zA-Z0-9_$]+\)(\.filter\([a-zA-Z0-9_$]+=>[a-zA-Z0-9_$]+\.has\([a-zA-Z0-9_$]+\.id\)\),)`),
		repl: `${1}${2}${3}`,
	},
	{
		name: "sortable_projects_hook_enable",
		re:   regexp.MustCompile(`(new Map\([a-zA-Z0-9_$]+\.map\(\([a-zA-Z0-9_$]+,\s*[a-zA-Z0-9_$]+\)=>\[[a-zA-Z0-9_$]+\.id,\s*[a-zA-Z0-9_$]+\]\)\),\[[a-zA-Z0-9_$]+\]\),\s*([a-zA-Z0-9_$]+)=([a-zA-Z0-9_$]+)\(([a-zA-Z0-9_$]+),\s*([a-zA-Z0-9_$]+),\s*)[a-zA-Z0-9_$]+(,\s*([a-zA-Z0-9_$]+)\))`),
		repl: `${1}!0${6}`,
	},
	{
		name: "merged_project_groups_memo",
		re:   regexp.MustCompile(`([a-zA-Z0-9_$]+=\(0,[a-zA-Z0-9_$]+\.useMemo\)\(\(\)=>)[a-zA-Z0-9_$]+\?([a-zA-Z0-9_$]+\(([a-zA-Z0-9_$]+),[a-zA-Z0-9_$]+\)):[a-zA-Z0-9_$]+,\[[a-zA-Z0-9_$]+,([a-zA-Z0-9_$]+),([a-zA-Z0-9_$]+)\]\)`),
		repl: `${1}${2},[${4},${5}])`,
	},
	{
		name: "pinned_row_subtitle_indented_guard",
		re:   regexp.MustCompile(`([a-zA-Z0-9_$]+=[a-zA-Z0-9_$]+\(a,([a-zA-Z0-9_$]+)&&)(![a-zA-Z0-9_$]+&&b==="sidebar",[a-zA-Z0-9_$]+\))`),
		repl: `${1}!__MGY_INDENTED__&&${3}`,
	},
	{
		name: "pinned_row_indicator_indented",
		re:   regexp.MustCompile(`(b===\s*"sidebar"&&[a-zA-Z0-9_$]+&&)([a-zA-Z0-9_$]+)(&&[a-zA-Z0-9_$]+\.createElement\([a-zA-Z0-9_$]+,\{name:"keep",\s*size:14,\s*className:"text-muted-foreground shrink-0",\s*"data-testid":"conversation-pinned-indicator"\}\))`),
		repl: `${1}(${2}||__MGY_INDENTED__)${3}`,
	},
	{
		// Auto-collapse ALL sidebar folders (projects, unindexed/repo groups, and pinned workspaces)
		// whenever dragging a folder, and automatically restore the user's prior expand state on drop.
		name: "folder_drag_collapse_all_guard",
		re:   regexp.MustCompile(`=\(0,([a-zA-Z0-9_$]+)\.useMemo\)\(\(\)=>\{if\(([a-zA-Z0-9_$]+)\)\{var ([a-zA-Z0-9_$]+)=\{\.\.\.([a-zA-Z0-9_$]+)\};for\(var ([a-zA-Z0-9_$]+) of ([a-zA-Z0-9_$]+)\)[a-zA-Z0-9_$]+\[[a-zA-Z0-9_$]+\]=!0;return [a-zA-Z0-9_$]+\}\s*if\(!([a-zA-Z0-9_$]+)\)return [a-zA-Z0-9_$]+;\s*[a-zA-Z0-9_$]+=\{\.\.\.[a-zA-Z0-9_$]+\};for\([a-zA-Z0-9_$]+ of ([a-zA-Z0-9_$]+)\)[a-zA-Z0-9_$]+\[[a-zA-Z0-9_$]+\.id\]=!0;return [a-zA-Z0-9_$]+\},\[[a-zA-Z0-9_$,]+\]\)`),
		repl: `=(0,${1}.useMemo)(()=>{if(!${2}&&!${7})return ${4};var ${3}={...${4}};for(var ${5} of ${6})${3}[${5}]=!0;for(var ${5} of ${8})${3}[${5}.id]=!0;return new Proxy(${3},{get:(t,k)=>typeof k==="string"&&!(k in Object.prototype)&&k!=="then"&&k!=="toJSON"?!0:t[k]})},[${7},${2},${6},${4},${8}])`,
	},
	{
		// Re-sync listTop, scrollTop, slotHeight, bounds, and slotOffsets after auto-collapsing all folders
		// on drag start. Because khd applies `transition: transform 150ms` as soon as dragging starts,
		// getBoundingClientRect().top lags behind mid-transition; read the target virtualizer translateY
		// directly from inline style.transform (+ parent top) so slotOffsets & listTop are exact immediately
		// and immune to both CSS transition lag and D(I) drag-shift transforms.
		name:    "folder_drag_remeasure_sync",
		re:      regexp.MustCompile(`(([a-zA-Z0-9_$]+)=[a-zA-Z0-9_$]+;[a-zA-Z0-9_$]+=[a-zA-Z0-9_$]+\?\.getBoundingClientRect\(\);[a-zA-Z0-9_$]+=[a-zA-Z0-9_$]+\?\.scrollTop\?\?0;let [a-zA-Z0-9_$]+=[a-zA-Z0-9_$]+\?\.top\?\?[a-zA-Z0-9_$]+\?\.top\?\?0,\{topBound:[a-zA-Z0-9_$]+,bottomBound:[a-zA-Z0-9_$]+\}=([a-zA-Z0-9_$]+)\([a-zA-Z0-9_$]+,[a-zA-Z0-9_$]+,[a-zA-Z0-9_$]+,([a-zA-Z0-9_$]+)\);[\s\S]{0,420}?[a-zA-Z0-9_$]+\.current\?\.\(!0\);)([a-zA-Z0-9_$]+)&&requestAnimationFrame\(\(\)=>\{([a-zA-Z0-9_$]+)\([a-zA-Z0-9_$]+=>\{if\(![a-zA-Z0-9_$]+\)return [a-zA-Z0-9_$]+;var [a-zA-Z0-9_$]+=([a-zA-Z0-9_$]+)\(([a-zA-Z0-9_$]+)\.current\.map\([a-zA-Z0-9_$]+=>([a-zA-Z0-9_$]+)\.current\.get\([a-zA-Z0-9_$]+\)\?\.getBoundingClientRect\(\)\.top\),[a-zA-Z0-9_$]+\.slotHeight\);[a-zA-Z0-9_$]+=\{\.\.\.[a-zA-Z0-9_$]+,slotOffsets:[a-zA-Z0-9_$]+,clickOffset:[a-zA-Z0-9_$]+\.clickOffset-\(\([a-zA-Z0-9_$]+\[[a-zA-Z0-9_$]+\.draggedIndex\]\?\?0\)-\([a-zA-Z0-9_$]+\.slotOffsets\[[a-zA-Z0-9_$]+\.draggedIndex\]\?\?0\)\)\};return\{\.\.\.[a-zA-Z0-9_$]+,dropIndex:([a-zA-Z0-9_$]+)\([a-zA-Z0-9_$]+\)\}\}\)\}\)`),
		repl:    `${1}${5}&&(()=>{var _yt=_e=>{if(!_e)return void 0;if(_e.style&&_e.style.position==="absolute"){var _m=/^translateY\((-?[\d.]+)px\)/.exec(_e.style.transform||""),_p=_e.parentElement?.getBoundingClientRect();if(_m&&_p)return _p.top+parseFloat(_m[1])}return _e.getBoundingClientRect().top},_mr=()=>{${6}(_v=>{if(!_v)return _v;var _fe=${9}.current.get(${8}.current[0]),_fr=_fe?.getBoundingClientRect(),_pr=_fe?.parentElement?.getBoundingClientRect(),_se=${2},_sr=_se?.getBoundingClientRect(),_st=_se?.scrollTop??_v.currentScrollTop,_sh=_fr&&_fr.height>0?_fr.height:_v.slotHeight,_tops=${8}.current.map(_id=>_yt(${9}.current.get(_id))),_lt=_tops[0];if(_lt===void 0){for(var _i=1;_i<_tops.length;_i++){if(_tops[_i]!==void 0){_lt=_tops[_i]-_i*_sh;break}}}if(_lt===void 0)_lt=_pr?.top??_v.listTop;var _b=${3}(_sr,{top:_lt},_pr,${4}),_so=${7}(_tops,_sh);_v={..._v,slotHeight:_sh,slotOffsets:_so,listTop:_lt,initialScrollTop:_st,currentScrollTop:_st,topBound:_b.topBound,bottomBound:_b.bottomBound};return{..._v,dropIndex:${10}(_v)}})};requestAnimationFrame(()=>{_mr();requestAnimationFrame(_mr)});setTimeout(_mr,180)})()`,
		altRe:   regexp.MustCompile(`(([a-zA-Z0-9_$]+)\.current=[a-zA-Z0-9_$]+;[a-zA-Z0-9_$]+=[a-zA-Z0-9_$]+\?\.getBoundingClientRect\(\);[a-zA-Z0-9_$]+=[a-zA-Z0-9_$]+\?\.scrollTop\?\?0;var [a-zA-Z0-9_$]+=[a-zA-Z0-9_$]+\?\.top\?\?[a-zA-Z0-9_$]+\?\.top\?\?0,\{topBound:[a-zA-Z0-9_$]+,bottomBound:[a-zA-Z0-9_$]+\}=([a-zA-Z0-9_$]+)\([a-zA-Z0-9_$]+,[a-zA-Z0-9_$]+,[a-zA-Z0-9_$]+\);[\s\S]{0,420}?[a-zA-Z0-9_$]+\?\.\(!0\);)([a-zA-Z0-9_$]+)&&\(([a-zA-Z0-9_$]+)\.current!==null&&\(cancelAnimationFrame\([a-zA-Z0-9_$]+\.current\),[a-zA-Z0-9_$]+\.current=null\),[a-zA-Z0-9_$]+\.current=requestAnimationFrame\(\(\)=>\{[a-zA-Z0-9_$]+\.current=null;([a-zA-Z0-9_$]+\.setDragState)\([a-zA-Z0-9_$]+=>\{if\(![a-zA-Z0-9_$]+\)return [a-zA-Z0-9_$]+;var [a-zA-Z0-9_$]+=([a-zA-Z0-9_$]+)\(([a-zA-Z0-9_$]+)\.current\.map\([a-zA-Z0-9_$]+=>([a-zA-Z0-9_$]+)\.get\([a-zA-Z0-9_$]+\)\?\.getBoundingClientRect\(\)\.top\),[a-zA-Z0-9_$]+\.slotHeight\);[a-zA-Z0-9_$]+=\{\.\.\.[a-zA-Z0-9_$]+,slotOffsets:[a-zA-Z0-9_$]+,clickOffset:[a-zA-Z0-9_$]+\.clickOffset-\(\([a-zA-Z0-9_$]+\[[a-zA-Z0-9_$]+\.draggedIndex\]\?\?0\)-\([a-zA-Z0-9_$]+\.slotOffsets\[[a-zA-Z0-9_$]+\.draggedIndex\]\?\?0\)\)\};return\{\.\.\.[a-zA-Z0-9_$]+,dropIndex:([a-zA-Z0-9_$]+)\([a-zA-Z0-9_$]+,\s*[a-zA-Z0-9_$]+\.current\.length\)\}\}\)\}\)\)`),
		altRepl: `${1}${4}&&(()=>{var _yt=_e=>{if(!_e)return void 0;if(_e.style&&_e.style.position==="absolute"){var _m=/^translateY\((-?[\d.]+)px\)/.exec(_e.style.transform||""),_p=_e.parentElement?.getBoundingClientRect();if(_m&&_p)return _p.top+parseFloat(_m[1])}return _e.getBoundingClientRect().top},_mr=()=>{${6}(_v=>{if(!_v)return _v;var _fe=${9}.get(${8}.current[0]),_fr=_fe?.getBoundingClientRect(),_pr=_fe?.parentElement?.getBoundingClientRect(),_se=${2}.current,_sr=_se?.getBoundingClientRect(),_st=_se?.scrollTop??_v.currentScrollTop,_sh=_fr&&_fr.height>0?_fr.height:_v.slotHeight,_tops=${8}.current.map(_id=>_yt(${9}.get(_id))),_lt=_tops[0];if(_lt===void 0){for(var _i=1;_i<_tops.length;_i++){if(_tops[_i]!==void 0){_lt=_tops[_i]-_i*_sh;break}}}if(_lt===void 0)_lt=_pr?.top??_v.listTop;var _b=${3}(_sr,{top:_lt},_pr),_so=${7}(_tops,_sh);_v={..._v,slotHeight:_sh,slotOffsets:_so,listTop:_lt,initialScrollTop:_st,currentScrollTop:_st,topBound:_b.topBound,bottomBound:_b.bottomBound};return{..._v,dropIndex:${10}(_v,${8}.current.length)}})};if(${5}.current!==null){cancelAnimationFrame(${5}.current);${5}.current=null}${5}.current=requestAnimationFrame(()=>{${5}.current=null;_mr();requestAnimationFrame(_mr)});setTimeout(_mr,180)})()`,
	},
}

func patchDesktopConversationOrder(raw []byte, lang string) []byte {
	type replacement struct {
		old string
		new string
	}
	indentedVar := "f"
	if m := reConversationRowIndented.FindSubmatch(raw); len(m) == 2 {
		indentedVar = string(m[1])
	}
	ezeListKeysVar := ""
	hasEzeListKeys := false
	if m := reEzeListKeys.FindSubmatch(raw); len(m) == 2 {
		ezeListKeysVar = string(m[1])
		hasEzeListKeys = true
	}
	vxeLiveListKeysVar := ""
	hasVxeLiveListKeys := false
	if m := reVxeLiveListKeys.FindSubmatch(raw); len(m) == 2 {
		vxeLiveListKeysVar = string(m[1])
		hasVxeLiveListKeys = true
	}
	replacements := make([]replacement, 0, len(desktopConversationOrderPatches))
	var missed []string
	for _, patch := range desktopConversationOrderPatches {
		activeRe := patch.re
		activeRepl := patch.repl
		matches := activeRe.FindAllSubmatchIndex(raw, 2)
		if len(matches) != 1 && patch.altRe != nil {
			altMatches := patch.altRe.FindAllSubmatchIndex(raw, 2)
			if len(altMatches) == 1 {
				activeRe = patch.altRe
				activeRepl = patch.altRepl
				matches = altMatches
			}
		}
		if len(matches) != 1 {
			if patch.optional && len(matches) == 0 {
				continue
			}
			missed = append(missed, patch.name+"(count="+strconv.Itoa(len(matches))+")")
			continue
		}
		if strings.Contains(activeRepl, "__MGY_EZE_LISTKEYS__") && !hasEzeListKeys {
			missed = append(missed, patch.name+"(missing_eze_listkeys)")
			continue
		}
		if strings.Contains(activeRepl, "__MGY_VXE_LIVELISTKEYS__") && !hasVxeLiveListKeys {
			missed = append(missed, patch.name+"(missing_vxe_livelistkeys)")
			continue
		}
		loc := matches[0]
		matched := raw[loc[0]:loc[1]]
		replTemplate := strings.NewReplacer(
			"__MGY_INDENTED__", indentedVar,
			"__MGY_EZE_LISTKEYS__", ezeListKeysVar,
			"__MGY_VXE_LIVELISTKEYS__", vxeLiveListKeysVar,
		).Replace(activeRepl)
		expanded := activeRe.Expand(nil, []byte(replTemplate), raw, loc)
		replacements = append(replacements, replacement{old: string(matched), new: string(expanded)})
	}
	if len(missed) > 0 {
		slog.Warn("[DesktopConvOrder] Skipping bundle injection because upstream signatures drifted",
			"missed_count", len(missed),
			"total_patches", len(desktopConversationOrderPatches),
			"missed", strings.Join(missed, ", "),
		)
		return raw
	}

	pairs := make([]string, 0, len(replacements)*2)
	for _, r := range replacements {
		if bytes.Count(raw, []byte(r.old)) != 1 {
			slog.Warn("[DesktopConvOrder] Skipping bundle injection due to ambiguous matched literal", "snippet_len", len(r.old))
			return raw
		}
		pairs = append(pairs, r.old, r.new)
	}

	var result strings.Builder
	result.Grow(len(raw) + len(desktopConversationOrderJS) + 1024)
	result.WriteString(strings.TrimSpace(desktopConversationOrderJS))
	result.WriteString("(" + strconv.Quote(lang) + ");\n")
	_, _ = strings.NewReplacer(pairs...).WriteString(&result, string(raw))
	return []byte(result.String())
}
