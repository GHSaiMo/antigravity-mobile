package proxy

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"antigravity-mobile/internal/i18n"
)

func TestV243DesktopConversationOrderSignatures(t *testing.T) {
	// Representative Antigravity 2.43.0 main.js fragments covering every 2.43.0-specific signature
	// plus shared 2.42+/2.43+ signatures required by patchDesktopConversationOrder.
	sample243 := strings.Join([]string{
		`function tBa(a,b,c){var {isAutomation:d,isPlugin:f}=bo(a);return{projectId:a.trajectoryMetadata?.projectId??"",cloud:!!a.cloud,workspaceUri:b[NBa]??"",sidecar:d?"automation":f?"plugin":void 0,conversationGroupId:a.annotations?.conversationGroupId??"",hasUpdatedTime:(c?c[0]:fo(a,"lastUpdated"))>0,hasPromptTime:(c?c[1]:fo(a,"lastPrompt"))>0}}`,
		`function OBa(a,b){return a.projectId===b.projectId&&a.cloud===b.cloud&&a.workspaceUri===b.workspaceUri&&a.sidecar===b.sidecar&&a.conversationGroupId===b.conversationGroupId&&a.hasUpdatedTime===b.hasUpdatedTime&&a.hasPromptTime===b.hasPromptTime}`,
		`function Dze(a,b,{showAutomations:c=!0,showPlugins:d=!0,recentIds:f,conversationFilters:g,manualOrder:h}){a=ize(a,b,c,d);if(f){let k=new Set(f);a=e4(a,l=>k.has(l))}g&&(a=jze(a,g.summariesById,g.filters,g.activeWorkspaceUri));return h?mze(a,h):a}`,
		`function Vxe({conversationIds:a,liveConversationIds:b,liveConversationIdsByPrompt:c,listKeys:d,liveListKeys:f,groupBy:g}){return{id:wa.id,name:wa.name,sortMode:wa.sortMode,items:wa.sortMode==="custom"?Uxe(ia,wa.conversationIds):ia}}`,
		`[d]=lhd(),f=useM(g=>{if(d==="custom")return r;return x})`,
		`(g[l]=d==="last_user_prompt"?fnA(k)??0:fnB(k)??0);`,
		`return d!=="custom"?X5d(g,{sortMode:d,conversationIds:[]},h=>h,h=>f[h]??0):Mxe(g,c)`,
		`function O2d(a=!0,b="lastUpdated"){var c=HU(),d=Ml(a?L2d:M2d);a=(0,I.useMemo)(()=>d?K2d(b):N2d,[d,b]);var f=Ml(a);return(0,I.useMemo)(()=>{var g=f.summaries,h=c&&Object.hasOwn(g,c)?g[c]:void 0;return{summaries:{summaries:g},orderedIds:f.orderedIds,currentWorkspaceUri:h&&jo(h)?h.workspaces[0]?.workspaceFolderAbsoluteUri??"":"",currentCascadeId:c||""}},[f,c])}`,
		`{title:J,description:K},I.createElement("div",{className:"space-y-6"},d&&I.createElement(yW,{title:L,id:"general-interface-layout"},null))`,
		`[ha,ka]=Bk("projectsSortBy",Ygd,ahd,"last_updated"),va=M&&(a==="sidebar"||K)&&(U==="project"||U==="status"),ua=va?T?"last_user_prompt":"last_updated":` + "\n" + `ha,qa=ua==="last_user_prompt"?"lastPrompt":"lastUpdated"`,
		`Kb=g.map(Hb=>({id:$2(Hb.id),sortMode:Hb.sortMode??"last_updated",items:Hb.items}))`,
		`var rd=(0,I.useCallback)(Lb=>{if(Lb==="custom"&&da.length===0){let {orderedLiveIds:xc}=` + "\n" + `Wb(ua==="last_user_prompt"?"lastPrompt":"lastUpdated");ia([...xc])}ka(Lb)},[da,Wb,ka,ia,ua])`,
		`var {state:Te,liveKeys:Ze,coordSet:Je}=mc(),$e=nd=>ua==="custom"?mze(nd,da):nd,kd=p`,
		`getReorder:z=>{if(z.dropTarget)return{kind:"zone",target:z.dropTarget};return null}`,
		`var pa=getP(a),same=pa===pb;if(!same||hasPin&&pa!==pb){move()}`,
		`c=c[d+h];if(!c)return null;b=b==="up"?c.rowIds.length:0;`,
		`function nze(a,b,c,d,f,g=()=>!1){if(a.length<=1)return[...a];return a}`,
		`[Ba,ra]=Bk("projectsFolderSortBy",Ygd,bhd,"custom")`,
		`if(!Ob||Hb||Ba!=="custom"||ca.length>0||Xc.length===0)return;`,
		`Jd=(0,I.useMemo)(()=>{if(Ba==="last_updated"||Ba==="last_user_prompt")return nze(bd,Cd,gb,Ba,Ab,ed).map(Zi);if(ca.length===0)return nze(bd,Cd,gb,ua,Ab,ed).map(Zi);return ca})`,
		`function Eze(a){var {groupBy:b,visibleProjectIds:c,scopedIds:d,listKeys:f,waitingStepIds:g}=a;n==="last_updated"||n==="last_user_prompt"?Z.sort((aa,ja)=>aa.rank!==ja.rank?aa.rank-ja.rank:aa.label.localeCompare(ja.label)):Z.sort((aa,ja)=>aa.label.localeCompare(ja.label));n==="last_updated"||n==="last_user_prompt"?W.sort((Y,ba)=>Y.rank!==ba.rank?Y.rank-ba.rank:Z(Y,ba)):W.sort(Z)}`,
		`[pw,spw]=usePW(),en=a==="sidebar"&&flag,m=(0,I.useMemo)(()=>{})`,
		`ctx=flagFn()&&x&&y&&z!=="outside-of-project"?x:void 0`,
		`var sp=(0,I.useMemo)(()=>(cond?listA:listB).filter(x=>set.has(x.id)),[])`,
		`new Map(arr.map((x,i)=>[x.id,i])),[arr]),hk=useHook(a,b,flag,c)`,
		`mg=(0,I.useMemo)(()=>cond?mergeFn(base,extra):base,[cond,base,extra])`,
		`function Row({cascadeId:a,variant:b="sidebar",isIndented:f}){sub=mkSub(a,g&&!h&&b==="sidebar",k);b==="sidebar"&&g&&p&&I.createElement(Icon,{name:"keep",size:14,className:"text-muted-foreground shrink-0","data-testid":"conversation-pinned-indicator"})}`,
		`x=(0,I.useMemo)(()=>{if(a){var b={...c};for(var d of e)b[d]=!0;return b}if(!g)return c;b={...c};for(d of h)b[d.id]=!0;return b},[a,c,e,g,h])`,
		`r.current=el;rc=el?.getBoundingClientRect();st=el?.scrollTop??0;var lt=a?.top??b?.top??0,{topBound:tb,bottomBound:bb}=calcBounds(rc,a,b);cb?.(!0);f&&(raf.current!==null&&(cancelAnimationFrame(raf.current),raf.current=null),raf.current=requestAnimationFrame(()=>{raf.current=null;stMgr.setDragState(v=>{if(!v)return v;var so=calcOff(ids.current.map(id=>els.get(id)?.getBoundingClientRect().top),v.slotHeight);v={...v,slotOffsets:so,clickOffset:v.clickOffset-((so[v.draggedIndex]??0)-(v.slotOffsets[v.draggedIndex]??0))};return{...v,dropIndex:calcDrop(v,ids.current.length)}})}))`,
	}, "\n")

	patched := string(patchDesktopConversationOrder([]byte(sample243), "zh"))
	if patched == sample243 {
		t.Fatal("patchDesktopConversationOrder skipped 2.43.0 bundle")
	}

	wants := []string{
		`createdMs:mgyDesktopConversationOrder.creationTime(a)`,
		`&&a.createdMs===b.createdMs}`,
		`mgyDesktopConversationOrder.sortIDsByListKeys(a,b,h??[])`,
		`mgyDesktopConversationOrder.sortRowsByListKeys(ia,f,wa.conversationIds)`,
		`mgyDesktopConversationOrder.sortIDs(f.orderedIds,_id=>mgyDesktopConversationOrder.creationTime(g?.[_id]))`,
		`mgyDesktopConversationOrder.control(I.createElement)`,
		`mgyDesktopConversationOrder.byCreation?"custom":(Hb.sortMode??"last_updated")`,
		`mgyDesktopConversationOrder.changeMode(Lb==="custom"?"creation":Lb==="last_user_prompt"?"last_prompt":"activity")`,
		`mgyDesktopConversationOrder.sortIDsByListKeys(nd,Ze,da)`,
		`mgyDesktopConversationOrder.sortFoldersByCreationFromListKeys(a,b,c,f,g)`,
		`!mgyDesktopConversationOrder.hasExplicitFolderOrder()||ca.length>0`,
		`mgyDesktopConversationOrder.orderFoldersStickyFromListKeys(bd,Cd,gb,Ab,ed,ca).map(Zi)`,
		`mgyDesktopConversationOrder.lockFolderOrder||(n==="last_updated"`,
		`mgyDesktopConversationOrder.sortUnindexedFolders(W,f)`,
	}
	for _, want := range wants {
		if !strings.Contains(patched, want) {
			t.Errorf("patched 2.43.0 bundle missing expected injection %q", want)
		}
	}
}

func TestV243DesktopConversationOrderJSBehavior(t *testing.T) {
	nodeBin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed; skipping JS behavioral verification")
	}

	script := `
const store = new Map();
globalThis.Storage = function Storage() {};
Storage.prototype.getItem = function (k) { return store.has(k) ? store.get(k) : null; };
Storage.prototype.setItem = function (k, v) { store.set(String(k), String(v)); };
Storage.prototype.removeItem = function (k) { store.delete(String(k)); };
globalThis.localStorage = Object.create(Storage.prototype);
globalThis.window = {
  localStorage: globalThis.localStorage,
  dispatchEvent() {},
  addEventListener() {},
  location: { protocol: "http:", host: "127.0.0.1:0" },
};
globalThis.document = { hidden: true, visibilityState: "hidden", addEventListener() {}, getElementById() { return null; } };
globalThis.StorageEvent = function StorageEvent(type, init) { this.type = type; Object.assign(this, init); };
globalThis.fetch = async () => ({ ok: false, json: async () => null });

` + strings.TrimSpace(desktopConversationOrderJS) + `("zh");
const api = mgyDesktopConversationOrder;

function assertEq(label, got, want) {
  const gs = JSON.stringify(got), ws = JSON.stringify(want);
  if (gs !== ws) throw new Error(label + ": got " + gs + ", want " + ws);
}

const listKeys = {
  c1: { projectId: "p1", createdMs: 1000 },
  c2: { projectId: "p1", createdMs: 3000 },
  c3: { projectId: "p2", createdMs: 2000 },
  c4: { projectId: "p3", createdMs: 5000 },
};

// 1. sortIDsByListKeys: unranked newest first, then ranked in explicit order
assertEq("sortIDsByListKeys_unranked", api.sortIDsByListKeys(["c1", "c3", "c2"], listKeys, []), ["c2", "c3", "c1"]);
assertEq("sortIDsByListKeys_ranked", api.sortIDsByListKeys(["c1", "c2", "c3"], listKeys, ["c1", "c3"]), ["c2", "c1", "c3"]);

// 2. sortRowsByListKeys: custom group item wrappers
const rows = [{ cascadeId: "c1" }, { cascadeId: "c3" }, { cascadeId: "c2" }];
assertEq(
  "sortRowsByListKeys",
  api.sortRowsByListKeys(rows, listKeys, ["c1"]).map((r) => r.cascadeId),
  ["c2", "c3", "c1"]
);

// 3. orderFoldersStickyFromListKeys: initial anchor, then 1 brand-new folder jumps to top even when ids=[]
const titleOf = (id) => id;
const first = api.orderFoldersStickyFromListKeys(["p1", "p2"], ["c1", "c2", "c3"], listKeys, titleOf, () => false, []);
assertEq("sticky_initial", first, ["p2", "p1"]);

// Steady-state 2.43.0 case: Cd is [] when Uc.length <= 1, but listKeys still has all live conversations.
const afterNew = api.orderFoldersStickyFromListKeys(["p1", "p2", "p3"], [], listKeys, titleOf, () => false, ["p2", "p1"]);
assertEq("sticky_brand_new_with_empty_ids", afterNew, ["p3", "p2", "p1"]);

// 4. sortUnindexedFolders with 2.43.0 plain listKeys map
const unindexed = [
  { id: "u1", label: "Old", items: ["c1"] },
  { id: "u2", label: "New", items: ["c4"] },
];
api.sortUnindexedFolders(unindexed, listKeys);
assertEq("sortUnindexedFolders_listKeys", unindexed.map((u) => u.id), ["u2", "u1"]);

// 5. Three-state mode <-> projectsSortBy bidirectional sync
api.changeMode("last_prompt");
assertEq("mode_last_prompt", api.mode, "last_prompt");
assertEq("byLastPrompt_true", api.byLastPrompt, true);
assertEq("byCreation_false", api.byCreation, false);
assertEq("projectsSortBy_last_prompt", localStorage.getItem("projectsSortBy"), "last_user_prompt");

api.changeMode("creation");
assertEq("mode_creation", api.mode, "creation");
assertEq("byCreation_true", api.byCreation, true);
assertEq("projectsSortBy_custom", localStorage.getItem("projectsSortBy"), "custom");

// Native Desktop sidebar changing projectsSortBy updates mgy mode
localStorage.setItem("projectsSortBy", "last_user_prompt");
assertEq("sidebar_set_last_prompt", api.mode, "last_prompt");
localStorage.setItem("projectsSortBy", "last_updated");
assertEq("sidebar_set_last_updated", api.mode, "activity");
console.log("JS_BEHAVIOR_OK");
`

	tmpScript := filepath.Join(t.TempDir(), "verify_order_243.js")
	if err := os.WriteFile(tmpScript, []byte(script), 0o600); err != nil {
		t.Fatalf("write test script: %v", err)
	}
	cmd := exec.Command(nodeBin, tmpScript)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("node behavioral test failed: %v\n%s", err, string(out))
	}
	if !strings.Contains(string(out), "JS_BEHAVIOR_OK") {
		t.Fatalf("unexpected node output: %s", string(out))
	}
}

func TestV243RealMainJSBundlePatches(t *testing.T) {
	realPath := strings.TrimSpace(os.Getenv("MGY_TEST_REAL_MAIN_JS"))
	if realPath == "" {
		t.Skip("set MGY_TEST_REAL_MAIN_JS to verify against a real Antigravity 2.43.0 main.js bundle")
	}
	raw, err := os.ReadFile(realPath)
	if err != nil {
		t.Fatalf("read real main.js: %v", err)
	}

	patched := patchDesktopConversationOrder(patchDesktopFileLimits(raw), "zh")
	if bytes.Contains(raw, []byte(`hasUpdatedTime:`)) && bytes.Contains(raw, []byte(`hasPromptTime:`)) {
		// 2.43.0+ pre-indexed listKeys bundle: verify optional 2.43.0 patches actually applied
		for _, want := range []string{
			`createdMs:mgyDesktopConversationOrder.creationTime(a)`,
			`&&a.createdMs===b.createdMs}`,
			`mgyDesktopConversationOrder.sortIDsByListKeys(`,
			`mgyDesktopConversationOrder.orderFoldersStickyFromListKeys(`,
		} {
			if !bytes.Contains(patched, []byte(want)) {
				t.Errorf("patched 2.43.0 main.js missing %q", want)
			}
		}
	}
}

func TestV243LocalizeRPCQuotaDailyAndThirdParty(t *testing.T) {
	payload := []byte(`{"groups":[{"displayName":"Third-Party Models","buckets":[{"displayName":"Daily Limit Remaining","description":"Your daily limit refreshes in 5 hours, 30 minutes."},{"displayName":"Pay-as-you-go","description":"You have used some of your daily limit, it will fully refresh in 12 hours."}]}]}`)
	path := "/exa.language_server_pb.LanguageServerService/RetrieveUserQuotaSummary"

	// English passes through unchanged
	if got := LocalizeRPCResponseForLang(path, payload, i18n.LangEn); !bytes.Equal(got, payload) {
		t.Fatalf("expected English RPC payload verbatim, got %s", string(got))
	}

	// Simplified Chinese exact assertions
	zhOut := string(LocalizeRPCResponseForLang(path, payload, i18n.LangZh))
	for _, want := range []string{
		`"第三方模型"`,
		`"每日剩余额度"`,
		`"按量计费"`,
		`"您的每日额度将在 5 小时 30 分钟 后刷新。"`,
		`"您已使用部分每日额度，将在 12 小时 后完全刷新。"`,
	} {
		if !strings.Contains(zhOut, want) {
			t.Errorf("[zh] missing %s in %s", want, zhOut)
		}
	}

	// All 19 non-English locales must translate Daily Limit Remaining, Third-Party Models, and both daily refresh descriptions
	nonEnLangs := []string{
		i18n.LangZh, i18n.LangZhHant, i18n.LangJa, i18n.LangTr, i18n.LangVi,
		i18n.LangKo, i18n.LangPtBR, i18n.LangRu, i18n.LangEs, i18n.LangDe,
		i18n.LangFr, i18n.LangId, i18n.LangTh, i18n.LangIt, i18n.LangPl,
		i18n.LangAr, i18n.LangUk, i18n.LangHe, i18n.LangMs,
	}
	for _, lang := range nonEnLangs {
		out := string(LocalizeRPCResponseForLang(path, payload, lang))
		for _, untranslated := range []string{
			`"Daily Limit Remaining"`,
			`"Third-Party Models"`,
			`"Your daily limit refreshes in `,
			`"You have used some of your daily limit`,
		} {
			if strings.Contains(out, untranslated) {
				t.Errorf("[%s] left %s untranslated in %s", lang, untranslated, out)
			}
		}
	}
}

func TestV243LsRpcSnapshotHasNewMethods(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "ls_rpc_methods.txt"))
	if err != nil {
		t.Fatalf("read ls_rpc_methods.txt: %v", err)
	}
	text := string(raw)
	for _, m := range []string{
		"AddCustomMarketplace",
		"GetLocalMachineBridgeStatus",
		"ListCustomMarketplaces",
		"ListLocalMachines",
		"MigrateAgentToPool",
		"ProbeMcpServerAuth",
		"RemoveCustomMarketplace",
		"SetLocalMachineBridgeConnected",
		"SyncCustomMarketplace",
	} {
		if !strings.Contains(text, "\n"+m+"\n") {
			t.Errorf("testdata/ls_rpc_methods.txt missing 2.43.0 RPC %q", m)
		}
	}
}
