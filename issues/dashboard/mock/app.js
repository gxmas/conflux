// The pages of the mock. Home is a list, sorted by what needs you. A run's page holds its pipeline graph.
const P=()=>new URLSearchParams(location.hash.slice(1));
const link=o=>{const p=P();for(const k in o)o[k]?p.set(k,o[k]):p.delete(k);return"#"+p};
const go=o=>{location.hash=link(o).slice(1)};
const $=c=>"$"+c.toFixed(2);
const and=a=>a.length<2?a.join(""):a.slice(0,-1).join(", ")+" and "+a.at(-1);
const NUM=["No","One","Two","Three","Four","Five","Six","Seven","Eight","Nine","Ten"],num=n=>NUM[n]||String(n);
const cost=r=>r.items.reduce((a,i)=>a+i.cost,0)+(r.extra||0);
const doneN=r=>r.items.filter(i=>i.state=="done").length;
const ended=r=>r.state=="done"||r.cancelled;
const ago=m=>m<1?Math.round(m*60)+" s ago":dur(m)+" ago";
const button=(text,f,cls="ghost")=>el("button",{type:"button",class:cls,on:{click:e=>{e.preventDefault();f()}}},text);
// Big screens get bigger type as well as more room. K is the enlargement, view() the width left to lay out in.
const K=()=>Math.max(1,Math.min(1.6,document.documentElement.clientWidth/1700));
const view=()=>document.documentElement.clientWidth/K();
const width=()=>Math.min(view(),2600)-64;

// ---- the situation on show, with what you did in the mock applied
let answered={},toasted={},paused={},cancelled={},chat={},confirming=null;
function scene(){const k=SCENES[P().get("view")]?P().get("view"):"now",s=SCENES[k];let runs=s.runs;const open=[],closed=[];
 for(const q of s.qs||[]){const a=answered[k+q.id];if(a){runs=runs.map(r=>r.id==q.run?q.apply(r):r);closed.push({...q,answer:a})}else open.push(q)}
 runs=runs.map(r=>paused[k+r.id]||cancelled[k+r.id]?{...r,paused:!!paused[k+r.id],cancelled:!!cancelled[k+r.id]}:r);
 return{key:k,runs,open,closed,stopped:!!s.stopped}}

// ---- a run is in exactly one condition
const COND={ask:"Waiting for you",stopped:"Stopped",stuck:"Stuck",paused:"Paused",working:"Working",problems:"Finished with problems",cancelled:"Stopped by you",complete:"Complete"};
const MARK={ask:"?",stopped:"!",stuck:"!",problems:"!",complete:"✓",working:"",paused:"II",cancelled:"×"};
function cond(r,sc){if(r.cancelled)return"cancelled";if(r.state=="done")return r.final?.[2]=="failed"?"problems":"complete";
 if(sc.stopped)return"stopped";if(sc.open.some(q=>q.run==r.id))return"ask";if(r.paused)return"paused";return(r.idle??.33)>=15?"stuck":"working"}
const badge=c=>el("span",{class:"cond c-"+c},el("i",{"aria-hidden":"true"},MARK[c]),COND[c]);
// What the items are doing, in one or two sentences.
function doing(r){const by={},o=[];r.items.forEach(i=>(by[i.ask?"ask":i.state]??=[]).push(i));
 if(by.ask)o.push(`${and(by.ask.map(i=>i.id))} ${by.ask.length>1?"wait":"waits"} for your answer.`);
 if(by.question)o.push(`${and(by.question.map(i=>i.id))} ${by.question.length>1?"have":"has"} stopped for your answer.`);
 for(const s in DOING)if(by[s])o.push(`${and(by[s].map(i=>i.id))} ${by[s].length>1?"are":"is"} ${DOING[s]}.`);
 const w=(by.blocked||[]).length;if(w)o.push(`${num(w)} ${w>1?"items haven't":"item hasn't"} started.`);
 if(!o.length)o.push("Every item is merged. The final check is running.");return o.join(" ")}
function line(r,c){if(c=="complete")return`All ${r.items.length} items merged, final check passed.`;
 if(c=="problems")return`All ${r.items.length} items merged, but the final check failed.`;
 if(c=="cancelled")return`You stopped it with ${doneN(r)} of ${r.items.length} items merged. That work is kept.`;
 if(c=="stopped")return`Conflux isn't running, so nothing is moving. It stopped ${ago(r.idle)}.`;
 if(c=="paused")return"You paused it. Items already being worked on will finish, and nothing new will start.";
 if(c=="stuck")return`Nothing has happened for ${dur(r.idle)}. ${doing(r).split(". ")[0].replace(/\.$/,"")}, but there's no sign of life.`;
 return`${doing(r)} Last activity ${ago(r.idle??.33)}.`}

// ---- runs of the same work belong together
function works(sc){const m=new Map();sc.runs.forEach(r=>{const k=r.work||r.id;m.has(k)||m.set(k,[]);m.get(k).push(r)});
 const rank=["ask","stopped","stuck","paused","working","problems","cancelled","complete"];
 return[...m].map(([name,runs])=>({name,runs,cur:runs.at(-1),c:cond(runs.at(-1),sc),items:runs.flatMap(r=>r.items),cost:runs.reduce((a,r)=>a+cost(r),0)}))
  .sort((a,b)=>rank.indexOf(a.c)-rank.indexOf(b.c))}
// One cell per item: full when merged, half when being worked on, empty when not started.
function bar(w){const n=w.items.filter(i=>i.state=="done").length;
 return el("span",{class:"bar",role:"img","aria-label":`${n} of ${w.items.length} items done`},w.runs.map((r,k)=>r.items.map((i,j)=>
  el("b",{class:(i.state=="done"?"done":i.ask?"stop":i.state=="blocked"?"todo":i.state=="question"?"stop":"live")+(k&&!j?" gap":"")}))))}

// ---- what needs you: one short row each
const need=(mark,name,what,when,href,cls="")=>el(href?"a":"div",{class:"need "+cls,href},el("i",{"aria-hidden":"true"},mark),el("span",{class:"name"},name),el("span",{class:"what"},what),el("span",{class:"when soft"},when||""),href?el("span",{class:"go","aria-hidden":"true"},"›"):null);
function needs(sc,runs,home){const ids=runs.map(r=>r.id),o=[];
 if(sc.stopped)o.push(need("!","Conflux",["isn't running. Nothing moves until it's started again, in a terminal: ",el("code",{},"conflux serve")],""));
 sc.open.filter(q=>ids.includes(q.run)).forEach(q=>o.push(need("?",q.run,q.short,`asked ${dur(q.wait)} ago`,link({ask:q.id,run:"",item:""}))));
 runs.filter(r=>cond(r,sc)=="stuck").forEach(r=>o.push(need("!",r.id,`looks stuck. Nothing has happened for ${dur(r.idle)}.`,"",home?link({run:r.id,item:""}):null)));
 sc.closed.filter(q=>ids.includes(q.run)).forEach(q=>o.push(need("✓",q.run,`You answered “${q.answer.label}”. It's carrying on.`,"see the question",link({ask:q.id,run:"",item:""}),"ok")));
 return o.length?el("section",{class:"needs"},el("h2",{class:"sec"},"Needs you"),o):null}
// Pausing and stopping a whole run.
function controls(r,sc){const k=sc.key+r.id;if(ended(r)||sc.stopped)return null;
 if(confirming==k)return el("p",{class:"ctl",role:"alertdialog"},el("span",{},`Stop ${r.id} for good? Merged work is kept, but the rest won't be built.`),button("Yes, stop it",()=>{cancelled[k]=1;confirming=null;draw()}),button("Keep it going",()=>{confirming=null;draw()}));
 return el("p",{class:"ctl"},button(paused[k]?"Resume":"Pause",()=>{paused[k]=!paused[k];draw()}),button("Stop this run…",()=>{confirming=k;draw()}))}

// ---- Home
function home(sc){const ws=works(sc),live=ws.filter(w=>!ended(w.cur)),fin=ws.filter(w=>ended(w.cur)),n=sc.open.length,stuck=live.filter(w=>w.c=="stuck").length,probs=fin.filter(w=>w.c=="problems").length;
 if(!ws.length)return[el("h1",{},"Nothing yet"),el("p",{class:"lede"},"When you start a run, it shows up here with how far along it is and whether it needs you."),
  el("p",{style:"margin-top:20px"},el("code",{class:"cmd"},"conflux start <unit-folder>"))];
 const ok=live.filter(w=>w.c=="working").length;
 const head=sc.stopped?"Nothing is moving":n?`${num(n)} ${n>1?"things need":"thing needs"} your answer`:stuck?`${num(stuck)} ${stuck>1?"runs look":"run looks"} stuck`:live.length?"Nothing needs you":probs?`${num(probs)} ${probs>1?"runs":"run"} finished with problems`:"Everything is finished";
 const lede=sc.stopped?"":live.length?(ok?`${num(ok)} ${ok>1?"runs are":"run is"} working${n||stuck?" without you":""}.`:""):"No runs are going.";
 const row=w=>{const d=w.items.filter(i=>i.state=="done").length,early=w.runs.slice(0,-1).reduce((a,r)=>a+r.items.length,0),k=sc.key+w.cur.id;
  return el("div",{class:"work"},el("a",{class:"name",href:link({run:w.cur.id,item:""})},w.name),badge(w.c),bar(w),el("span",{class:"count"},`${d} of ${w.items.length} done`),el("span",{class:"cost"},$(w.cost)),
   sc.stopped?el("span"):button(paused[k]?"Resume":"Pause",()=>{paused[k]=!paused[k];draw()}),
   el("span",{class:"line"},line(w.cur,w.c),early?` This is its ${["","first","second","third"][w.runs.length]||w.runs.length+"th"} run; ${early} of the items were done in an earlier one.`:""))};
 const done=w=>el("a",{class:"work finrow",href:link({run:w.cur.id,item:""})},el("span",{class:"name"},w.name),badge(w.c),
  el("span",{class:"line"},line({...w.cur,items:w.c=="cancelled"?w.cur.items:w.items},w.c),w.runs.length>1?` ${num(w.runs.length)} runs.`:""),el("span",{class:"count soft"},dur(w.runs.reduce((a,r)=>a+r.elapsed,0))),el("span",{class:"cost"},$(w.cost)));
 return[el("h1",{},head),lede&&el("p",{class:"lede"},lede),needs(sc,live.map(w=>w.cur),true),
  el("div",{class:"homecols"},live.length?el("section",{},el("h2",{class:"sec"},"Running"),live.map(row)):null,fin.length?el("section",{},el("h2",{class:"sec"},"Finished"),fin.map(done)):null)]}

// ---- one question: a plain summary, the choices, and a conversation for when that isn't enough
function question(q,sc){const k=sc.key+q.id,log=chat[k]??=[],rk=sc.key+q.run,shut=!!q.answer;
 const reply=(t,text)=>{const m={t:null};log.push({me:1,t},m);redraw();setTimeout(()=>{m.t=text;chat[k].cost=(chat[k].cost||0)+.01;if(P().get("ask")==q.id)redraw()},900)};
 const redraw=()=>{const y=scrollY;draw();scrollTo(0,y)};
 const say=t=>{t=t.trim();if(!t)return;const hit=q.talk.find(x=>x[0]==t);reply(t,hit?hit[1]:"This mock only knows the suggested questions. The real dashboard would pass yours to Conflux and show its reply here.")};
 const input=el("input",{type:"text",placeholder:"Type a question","aria-label":"Ask Conflux about this question"});
 const asked=t=>log.some(m=>m.me&&m.t==t),chips=[...q.talk.filter(x=>!asked(x[0])).slice(0,3).map(x=>button(x[0],()=>say(x[0]),"chip")),
  !asked("Explain it more simply")&&button("Explain it more simply",()=>reply("Explain it more simply",q.simple),"chip"),!asked("Which would you pick, and why?")&&button("Which would you pick, and why?",()=>reply("Which would you pick, and why?",q.advice),"chip")];
 const left=el("div",{},el("section",{class:"brief"},el("h2",{},"In short"),el("p",{},q.brief)),
  shut?el("p",{class:"answered"},el("span",{class:"cond c-complete"},el("i",{"aria-hidden":"true"},"✓"),`You answered “${q.answer.label}”`),el("span",{},q.answer.then))
  :[el("div",{class:"opts"},q.opts.map(o=>el("div",{class:"opt2"},el("button",{type:"button",class:"choice"+(o.rec?" rec":""),on:{click:()=>{answered[k]=o;paused[rk]=false;go({ask:""})}}},o.label,o.rec&&el("small",{},"Conflux recommends this")),el("p",{},o.then)))),
   el("p",{class:"later"},paused[rk]?[`${q.run} is paused until you answer. `,button("Resume it",()=>{paused[rk]=false;redraw()})]:["Can't decide yet? ",button("Pause the run until I decide",()=>{paused[rk]=true;redraw()})])],
  el("details",{class:"more"},el("summary",{},"Details"),el("dl",{class:"ctx"},el("dt",{},"Who's asking"),el("dd",{},q.who),el("dt",{},"In its words"),el("dd",{},q.why),el("dt",{},"What's waiting"),el("dd",{},q.waiting)),
   el("h3",{},q.doc[0]),el("div",{class:"doc"},q.doc[1])));
 const right=el("section",{class:"chat","aria-label":"Ask about this question"},el("h2",{},shut?"What you asked before answering":"Not sure? Ask about it"),
  shut?(log.length?null:el("p",{class:"soft"},"You answered without asking anything.")):el("p",{class:"soft"},"Ask as many questions as you need. Asking never answers for you: only the buttons on the left do."),
  el("div",{class:"msgs","aria-live":"polite"},log.map(m=>el("p",{class:"msg "+(m.me?"me":"it")+(m.t==null?" wait":"")},m.me?null:el("b",{},"Conflux "),m.t??"is thinking…"))),
  shut?null:[el("div",{class:"chips"},chips),el("form",{class:"say",on:{submit:e=>{e.preventDefault();say(input.value)}}},input,el("button",{type:"submit",class:"ghost"},"Ask"))],
  log.cost?el("p",{class:"soft spent"},`Asking has cost ${$(log.cost)} so far. It's added to the run's total.`):null);
 return[el("a",{class:"back soft",href:link({ask:""})},"All work"),el("p",{class:"from"},el("span",{class:"cond c-ask"},el("i",{"aria-hidden":"true"},"?")),el("a",{href:link({ask:"",run:q.run,item:q.item})},q.run),` asked ${dur(q.wait)} ago`),
  el("h1",{style:"max-width:40ch"},q.text),el("div",{class:"qgrid"},left,right)]}

// ---- one item's story, in plain words
const prose=s=>s.split("`").map((t,k)=>k%2?el("code",{},t):t);
function story(r,i,sc){const li=(t,...k)=>el("li",{},el("time",{},t==null?"":t<.05?"Start":dur(t)),el("span",{},k)),o=[];let n=0;
 const todo=i.after.filter(a=>r.items.find(j=>j.id==a)?.state!="done"),q=sc.open.find(q=>q.item==i.id);
 const head=[el("h2",{},`${i.id}: ${i.title}`),i.by&&el("p",{class:"soft",style:"margin-top:6px"},`Suggested by ${and(i.by)} during the run. It wasn't in the original plan.`)];
 if(i.ask)return el("aside",{class:"story"},head,el("p",{style:"margin-top:10px"},el("span",{class:"callword"},"Waits for your answer")," It's only added to the run if you say so."));
 if(!i.segs.length)return el("aside",{class:"story"},head,el("p",{class:"soft",style:"margin-top:10px"},todo.length?`Not started. It begins when ${and(todo)} ${todo.length>1?"have":"has"} merged.`:"Not started yet."));
 i.segs.forEach(([s,a,b],k)=>{const first=!k||(i.fail||[]).includes(i.segs[k-1][2]),last=k==i.segs.length-1&&i.state!="done";
  if(first)o.push(li(a,n?`Try ${n+1} began`:i.after.length?`Started, once ${and(i.after)} had merged`:"Started"));
  if((i.fail||[]).includes(b)){o.push(li(b,el("span",{class:"sent"},last&&i.state=="question"?`Failed in ${STAGE[s].toLowerCase()} again`:`Sent back from ${STAGE[s].toLowerCase()}`),el("span",{class:"why"},WHY[i.id]?.[n]||"")));n++}
  else if(last&&i.state=="question")o.push(li(b,el("span",{class:"callword"},"Stopped to ask you"),el("span",{class:"why"},q?.text||"")));
  else if(last)o.push(li(a,`${STAGE[s]}, ${dur(b-a)} so far`));
  else if(s=="check")o.push(li(b,"Passed its tests"));else if(s=="review")o.push(li(b,"Passed review"));else if(s=="merge")o.push(li(b,el("b",{},"Merged")))});
 if(i.state=="question"&&!o.at(-1).querySelector(".callword"))o.push(li(null,el("span",{class:"callword"},"Needs your answer"),el("span",{class:"why"},q?.text||"")));
 return el("aside",{class:"story","aria-live":"polite"},head,el("ol",{},o),
  i.notes?.length?[el("h3",{},`${num(i.notes.length)} ${i.notes.length>1?"notes":"note"} from its builder`),el("p",{class:"soft"},"Things it wants you to know. They aren't failures."),el("ul",{class:"notes"},i.notes.map(t=>el("li",{},prose(t))))]:null)}

// ---- what a finished run has to tell you
function summary(r,w,c){const again=r.items.filter(i=>i.attempt>1),extra=r.items.filter(i=>i.by),notes=r.items.reduce((a,i)=>a+(i.notes?.length||0),0),all=doneN(r)==r.items.length;
 const li=(m,...k)=>el("li",{class:m=="✓"?"yes":m=="!"?"warn":"info"},el("i",{"aria-hidden":"true"},m),el("span",{},k));
 if(c=="cancelled")return el("section",{class:"sum"},el("h2",{},badge(c)),el("ul",{},li("",`${doneN(r)} of ${r.items.length} items were merged before you stopped it.`),li("","The final check didn't run, so nobody has checked that the merged items work together.")),
  el("p",{class:"nums"},`${dur(r.elapsed)}, ${$(cost(r))}.`),el("p",{class:"next"},el("b",{},"What's next: "),"the merged work is kept on the run's branch. To build the rest, start a new run."));
 return el("section",{class:"sum"},el("h2",{},badge(c)),el("ul",{},
  li(all?"✓":"!",all?`All ${r.items.length} items are merged.`:`${doneN(r)} of ${r.items.length} items are merged.`),
  c=="problems"?li("!",el("b",{},"The final check failed. "),r.problem||""):li("✓","The final check passed: everything works together."),
  again.length?li("",`${num(again.length)} ${again.length>1?"items":"item"} needed more than one try: ${and(again.map(i=>`${i.id} (${i.attempt} tries)`))}. The reasons are in the list below.`):li("✓","Every item passed on its first try."),
  extra.length?li("",`${num(extra.length)} ${extra.length>1?"items were":"item was"} added during the run, with your approval: ${and(extra.map(i=>i.id))}.`):null,
  notes?li("",`The builders left ${notes} notes about things to know. Each item's story has its own.`):null),
  el("p",{class:"nums"},`${dur(r.elapsed)}, ${$(cost(r))}${r.limit?` of the $${r.limit} limit`:""}.`,w.runs.length>1?` With the earlier ${w.runs.length>2?"runs":"run"}: ${$(w.cost)}.`:""),
  el("p",{class:"next"},el("b",{},"What's next: "),c=="problems"?"nothing was merged into your main branch. Look at the failed check before using the result.":r.branch?["the finished work is on the branch ",el("code",{},r.branch),". Review it, then merge it when you're happy."]:"the finished work is on the run's branch, ready for you to review."))}

// ---- one run
let stop=()=>{},keep=null;
function detail(r,sc){const c=cond(r,sc),w=works(sc).find(w=>w.runs.includes(r)),over=ended(r);
 const want=P().get("item"),i=r.items.find(i=>i.id==want)||r.items.find(i=>i.ask||i.state=="question")||r.items.find(i=>i.state!="done"&&i.fail?.length)||r.items.find(i=>i.state!="done")||r.items.find(i=>i.fail?.length)||r.items[0];
 let t=r.elapsed,timer;const W=Math.max(width(),900),pick=id=>{const y=scrollY;go({item:id});keep=y};
 const sc_=el("div",{class:"scroll"}),out=el("output");
 const paint=()=>{const s=river(r,{width:W,now:t,sel:i.id,pick});sc_.replaceChildren(s);s.style.minHeight=s.getAttribute("height")+"px";out.value=t>=r.elapsed?(over?"End":"Now"):dur(t)+" in"};
 const rg=el("input",{type:"range",min:.5,max:r.elapsed,step:"any",value:r.elapsed,"aria-label":"Move through the run",on:{input:()=>{halt();t=+rg.value;paint()}}});
 const halt=()=>{cancelAnimationFrame(timer);timer=null;btn.textContent="Replay the run"};stop=halt;
 const btn=el("button",{type:"button",on:{click:()=>{if(timer)return halt();btn.textContent="Pause the replay";const from=t>=r.elapsed?.5:t,t0=performance.now();
  const f=n=>{t=Math.min(r.elapsed,from+(n-t0)/1000*r.elapsed/14);rg.value=t;paint();if(t<r.elapsed)timer=requestAnimationFrame(f);else halt()};timer=requestAnimationFrame(f)}}},"Replay the run");
 paint();if(W==width())rg.style.flex=`0 0 ${sc_.firstChild._end}px`;
 const others=w.runs.filter(x=>x!=r);
 const state=j=>j.ask?el("span",{class:"callword"},"Waits for your answer"):j.state=="done"?"Merged"+(j.attempt>1?` on try ${j.attempt}`:""):j.state=="question"?el("span",{class:"callword"},"Needs your answer")
  :j.state=="blocked"?(n=>n.length?`Not started. Waits for ${and(n)}`:"Not started")(j.after.filter(a=>r.items.find(x=>x.id==a)?.state!="done")):STAGE[j.state]+(j.attempt>1?`, try ${j.attempt}`:"");
 return[el("div",{class:"top"},el("div",{},el("a",{class:"back soft",href:link({run:"",item:""})},"All work"),el("h1",{class:"runname"},r.id),
   over?null:[el("p",{class:"status"},badge(c),el("span",{},line(r,c))),el("p",{class:"soft"},`${doneN(r)} of ${r.items.length} done, ${dur(r.elapsed)} so far, ${$(cost(r))}${r.limit?` of the $${r.limit} limit`:""}`)],
   others.length?el("p",{class:"soft",style:"margin-top:6px"},`Run ${w.runs.indexOf(r)+1} of ${w.runs.length} for ${w.name}. `,others.map(x=>el("a",{href:link({run:x.id,item:""})},`${x==w.runs[0]&&x!=w.cur?"Earlier":"Latest"} run: ${doneN(x)} of ${x.items.length} merged, ${$(cost(x))}`))):null,
   controls(r,sc)),el("div",{class:"legend"},legend(540))),
  needs(sc,[r],false),over?summary(r,w,c):null,
  el("div",{style:"margin-top:36px"},sc_),el("div",{class:"replay"},rg,btn,out),
  el("div",{class:"cols"},el("section",{},el("h2",{},"Items"),el("div",{class:"rows"},r.items.map(j=>el("button",{class:"row",type:"button","aria-pressed":j==i,on:{click:()=>pick(j.id)}},el("b",{},j.id),
    el("span",{},j.title,el("small",{},state(j)),(j.fail||[]).map((f,n)=>el("small",{class:"back2"},el("b",{},`Sent back${j.fail.length>1?` (${n+1})`:""}: `),WHY[j.id]?.[n]||"see its story"))),el("span",{class:"c"},j.cost?$(j.cost):""))))),story(r,i,sc))]}

// ---- the page, the tab's title, and the notification
function draw(){stop();const p=P(),sc=scene(),r=sc.runs.find(r=>r.id==p.get("run")),ask=[...sc.open,...sc.closed].find(q=>q.id==p.get("ask")),day=p.get("light")=="day";
 document.documentElement.dataset.light=day?"day":"dusk";document.documentElement.classList.toggle("wide",view()>=1700);document.body.style.zoom=K();
 const radio=(name,on,text,f)=>{const b=el("input",{type:"radio",name,on:{change:f}});b.checked=on;return el("label",{},b,text)};
 document.getElementById("mock").replaceChildren(el("b",{},"Mock. Show:"),...Object.entries(SCENES).map(([n,s])=>radio("v",n==sc.key,s.label,()=>{answered={};paused={};cancelled={};chat={};confirming=null;go({view:n,run:"",item:"",ask:""})})),
  el("span",{class:"end"},radio("l",!day,"Dusk",()=>go({light:""})),radio("l",day,"Day",()=>go({light:"day"}))));
 document.getElementById("app").replaceChildren(...(ask?question(ask,sc):r?detail(r,sc):home(sc)).flat(9).filter(Boolean));if(keep!=null){scrollTo(0,keep);keep=null}
 const stuck=sc.runs.find(r=>cond(r,sc)=="stuck"),q=sc.open[0];
 document.title=sc.stopped?"! Conflux isn't running":q?`? ${q.run} needs your answer · Conflux`:stuck?`! ${stuck.id} looks stuck · Conflux`:"Conflux";
 const note=sc.stopped?["Conflux isn't running","Nothing will move until it's started again."]:q?[`${q.run} needs your answer`,q.short]:stuck?[`${stuck.id} looks stuck`,`Nothing has happened for ${dur(stuck.idle)}.`]:null;
 document.getElementById("toast")?.remove();if(note&&!ask&&!toasted[sc.key+note[0]]&&p.get("toast")!="0")document.body.append(el("button",{id:"toast",type:"button","aria-label":"Dismiss the example notification",on:{click:e=>{toasted[sc.key+note[0]]=1;e.currentTarget.remove()}}},
  el("small",{},"Desktop notification (example)"),el("b",{},note[0]),el("span",{},note[1])))}
let last=location.hash;addEventListener("hashchange",()=>{const a=new URLSearchParams(last.slice(1)),b=P(),same=a.get("run")==b.get("run")&&a.get("view")==b.get("view")&&a.get("ask")==b.get("ask");last=location.hash;const y=scrollY;draw();scrollTo(0,same?y:0)});
let iw=innerWidth;addEventListener("resize",()=>{if(iw!=innerWidth){iw=innerWidth;draw()}});
Promise.all(["500 16px AS","700 16px AS","italic 500 18px AS"].map(f=>document.fonts.load(f))).then(draw);
