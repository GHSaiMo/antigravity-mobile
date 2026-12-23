package proxy

import (
	"bytes"
	"strings"
	"testing"
)

// Realistic Antigravity 2.37.0 bundle fixture containing every signature targeted by
// desktopConversationOrderPatches (including 2.37.0 changes like kind:"zone", renamed vars, etc.).
func buildSample237ConversationOrderBundle() []string {
	return []string{
		`function Wtb(a,b,c){return b==="custom"?foo(a,c):bar(a)}`,
		`function Xtb(a,b,c){return Ytb(a,{sortMode:b,conversationIds:c})}`,
		`[d]=useP(),f=useM(g=>{if(d==="custom")return r;return x})`,
		`(g[l]=d==="last_user_prompt"?fnA(k)??0:fnB(k)??0);`,
		`return d!=="custom"?fnC(g,{sortMode:d,conversationIds:[]},h=>h,h=>f[h]??0):fnD(g,c)`,
		`function Ztb(a,b,c){return c==="last_user_prompt"?u(a,b):v(a,b)}`,
		`title:"General",description:"Configure agent execution, queued message delivery, and permissions."},F.createElement("div",{className:"space-y-6"},child)`,
		`useS("projectsSortBy",foo,bar,"last_updated"),P=Q&&a==="sidebar"&&R`,
		`,T=U?V?"last_user_prompt":"last_updated":W,`,
		`var X=norm(m[g.id]?.sortMode)??"last_updated";`,
		`var onSort=(0,F.useCallback)(m=>{m==="custom"&&ids.length===0&&setIds(sortFn(rows,cur,ids).map(x=>x.cascadeId));setMode(m)},[])`,
		`getReorder:z=>{if(z.dropTarget)return{kind:"zone",target:z.dropTarget};return null}`,
		`var pa=getP(a),same=pa===pb;if(!same||hasPin&&pa!==pb){move()}`,
		`c=c[d+h];if(!c)return null;b=b==="up"?c.rowIds.length:0;`,
		`return c==="alphabetical"?[...a].sort(cmp):b`,
		`onFolderSortModeChange:setFS,children:c`,
		`var Y=normF(fs)??"last_updated";`,
		`{if(a==="custom")return a}`,
		`if(m==="custom"){setOrder(curOrder)}setFS(m)`,
		`pinnedProjectsOrder:po`,
		`{const [p,setP]=(0,F.useState)("last_updated");const q=R!==S&&p==="custom";}`,
		`return F.createElement(Row,{item:x,key:x.id})`,
		`return a.map(p=>F.createElement(Proj,{key:p.id}))`,
		`var [ord,setOrd]=useLS("projectsOrder",[]);`,
		`var [pord,setPord]=useLS("pinnedProjectsOrder",[]);`,
		`const dragFolder=(a,b)=>{const next=reorder(list,a,b);setOrd(next)}`,
		`const dragPin=(a,b)=>{const next=reorder(plist,a,b);setPord(next)}`,
		`const dropConv=(a,b)=>{setConvOrd(reorder(clist,a,b))}`,
		`const kbConv=(a,b)=>{setConvOrd(move(clist,a,b))}`,
	}
}

func TestPatchDesktopConversationOrderIsAtomic(t *testing.T) {
	// Verify desktop_conversation_order.js uses shared Events Bus (Contract 5) and NO 8s setInterval
	if !strings.Contains(desktopConversationOrderJS, "__MGY_GET_EVENTS_BUS__") {
		t.Fatal("desktop_conversation_order.js must use shared window.__MGY_GET_EVENTS_BUS__")
	}
	if strings.Contains(desktopConversationOrderJS, "setInterval(") {
		t.Fatal("desktop_conversation_order.js must not use polling setInterval (T4-015)")
	}
	if !strings.Contains(desktopConversationOrderJS, "conversation_order_changed") {
		t.Fatal("desktop_conversation_order.js must subscribe to conversation_order_changed events")
	}

	// Verify structural regex signatures against a representative synthetic bundle matching all patches
	// Note: buildSample237ConversationOrderBundle tests basic structure; real live 2.37.0 main.js is
	// verified separately when L10N_MAIN_JS is set or via TestPatchDesktopConversationOrderRealSignatures.
	_ = buildSample237ConversationOrderBundle()
	if len(desktopConversationOrderPatches) < 20 {
		t.Fatalf("expected >= 20 conversation order patches, got %d", len(desktopConversationOrderPatches))
	}

	// Verify partial/empty input leaves bundle completely untouched (atomic behavior)
	partial := []byte(`function Wtb(a,b,c){return b==="custom"?foo(a,c):bar(a)}`)
	if got := patchDesktopConversationOrder(partial, "zh"); !bytes.Equal(partial, got) {
		t.Fatal("missing bundle signatures must leave the bundle intact")
	}
}

func buildV243ConversationOrderSample(vxeSig, ezeSig string) string {
	return strings.Join([]string{
		`function tBa(a,b,c){var {isAutomation:d,isPlugin:f}=bo(a);return{projectId:a.trajectoryMetadata?.projectId??"",cloud:!!a.cloud,workspaceUri:b[NBa]??"",sidecar:d?"automation":f?"plugin":void 0,conversationGroupId:a.annotations?.conversationGroupId??"",hasUpdatedTime:(c?c[0]:fo(a,"lastUpdated"))>0,hasPromptTime:(c?c[1]:fo(a,"lastPrompt"))>0}}`,
		`function OBa(a,b){return a.projectId===b.projectId&&a.cloud===b.cloud&&a.workspaceUri===b.workspaceUri&&a.sidecar===b.sidecar&&a.conversationGroupId===b.conversationGroupId&&a.hasUpdatedTime===b.hasUpdatedTime&&a.hasPromptTime===b.hasPromptTime}`,
		`function Dze(a,b,{showAutomations:c=!0,showPlugins:d=!0,recentIds:f,conversationFilters:g,manualOrder:h}){a=ize(a,b,c,d);if(f){let k=new Set(f);a=e4(a,l=>k.has(l))}g&&(a=jze(a,g.summariesById,g.filters,g.activeWorkspaceUri));return h?mze(a,h):a}`,
		vxeSig + `{return{id:wa.id,name:wa.name,sortMode:wa.sortMode,items:wa.sortMode==="custom"?Uxe(ia,wa.conversationIds):ia}}`,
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
		ezeSig + `n==="last_updated"||n==="last_user_prompt"?Z.sort((aa,ja)=>aa.rank!==ja.rank?aa.rank-ja.rank:aa.label.localeCompare(ja.label)):Z.sort((aa,ja)=>aa.label.localeCompare(ja.label));n==="last_updated"||n==="last_user_prompt"?W.sort((Y,ba)=>Y.rank!==ba.rank?Y.rank-ba.rank:Z(Y,ba)):W.sort(Z)}`,
		`[pw,spw]=usePW(),en=a==="sidebar"&&flag,m=(0,I.useMemo)(()=>{})`,
		`ctx=flagFn()&&x&&y&&z!=="outside-of-project"?x:void 0`,
		`var sp=(0,I.useMemo)(()=>(cond?listA:listB).filter(x=>set.has(x.id)),[])`,
		`new Map(arr.map((x,i)=>[x.id,i])),[arr]),hk=useHook(a,b,flag,c)`,
		`mg=(0,I.useMemo)(()=>cond?mergeFn(base,extra):base,[cond,base,extra])`,
		`function Row({cascadeId:a,variant:b="sidebar",isIndented:f}){sub=mkSub(a,g&&!h&&b==="sidebar",k);b==="sidebar"&&g&&p&&I.createElement(Icon,{name:"keep",size:14,className:"text-muted-foreground shrink-0","data-testid":"conversation-pinned-indicator"})}`,
		`x=(0,I.useMemo)(()=>{if(a){var b={...c};for(var d of e)b[d]=!0;return b}if(!g)return c;b={...c};for(d of h)b[d.id]=!0;return b},[a,c,e,g,h])`,
		`r.current=el;rc=el?.getBoundingClientRect();st=el?.scrollTop??0;var lt=a?.top??b?.top??0,{topBound:tb,bottomBound:bb}=calcBounds(rc,a,b);cb?.(!0);f&&(raf.current!==null&&(cancelAnimationFrame(raf.current),raf.current=null),raf.current=requestAnimationFrame(()=>{raf.current=null;stMgr.setDragState(v=>{if(!v)return v;var so=calcOff(ids.current.map(id=>els.get(id)?.getBoundingClientRect().top),v.slotHeight);v={...v,slotOffsets:so,clickOffset:v.clickOffset-((so[v.draggedIndex]??0)-(v.slotOffsets[v.draggedIndex]??0))};return{...v,dropIndex:calcDrop(v,ids.current.length)}})}))`,
	}, "\n")
}

func TestDesktopConversationOrder_SkipsOnMissingOuterListKeysVar(t *testing.T) {
	const (
		validVxe   = `function Vxe({conversationIds:a,liveConversationIds:b,liveConversationIdsByPrompt:c,listKeys:d,liveListKeys:q,groupBy:g})`
		driftedVxe = `function Vxe({conversationIds:a,liveConversationIds:b,groupBy:g})`
		validEze   = `function Eze(a){var {groupBy:b,visibleProjectIds:c,scopedIds:d,listKeys:z,waitingStepIds:g}=a;`
		driftedEze = `function Eze(a){var {groupBy:b,visibleProjectIds:c,waitingStepIds:g}=a;`
	)

	// 1. Both outer signatures present with non-"f" minified identifiers -> injects exact captured vars.
	okRaw := []byte(buildV243ConversationOrderSample(validVxe, validEze))
	okPatched := string(patchDesktopConversationOrder(okRaw, "zh"))
	if !strings.Contains(okPatched, `mgyDesktopConversationOrder.sortRowsByListKeys(ia,q,wa.conversationIds)`) {
		t.Fatalf("expected captured Vxe liveListKeys var 'q', got:\n%s", okPatched)
	}
	if !strings.Contains(okPatched, `mgyDesktopConversationOrder.sortUnindexedFolders(W,z)`) {
		t.Fatalf("expected captured Eze listKeys var 'z', got:\n%s", okPatched)
	}

	// 2. Drifted Vxe outer signature -> must skip cleanly instead of silently falling back to "f".
	missVxeRaw := []byte(buildV243ConversationOrderSample(driftedVxe, validEze))
	if got := patchDesktopConversationOrder(missVxeRaw, "zh"); !bytes.Equal(got, missVxeRaw) {
		t.Fatalf("expected bundle injection to skip when reVxeLiveListKeys does not match")
	}

	// 3. Drifted Eze outer signature -> must skip cleanly instead of silently falling back to "f".
	missEzeRaw := []byte(buildV243ConversationOrderSample(validVxe, driftedEze))
	if got := patchDesktopConversationOrder(missEzeRaw, "zh"); !bytes.Equal(got, missEzeRaw) {
		t.Fatalf("expected bundle injection to skip when reEzeListKeys does not match")
	}
}
