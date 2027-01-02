// Draws one run as a river. Time runs left to right. Strands leave the river when an item
// starts and rejoin it exactly when the item merges, so the picture never lies about time.
const el=(t,p={},...k)=>{const e=document.createElementNS(t.startsWith("s:")?"http://www.w3.org/2000/svg":"http://www.w3.org/1999/xhtml",t.replace("s:",""));
 for(const a in p)if(p[a]!=null&&p[a]!==false)a=="on"?Object.entries(p.on).forEach(([x,f])=>e.addEventListener(x,f)):e.setAttribute(a,p[a]);
 e.append(...k.flat(9).filter(x=>x!=null&&x!==false));return e};
const STAGE={write:"Writing",check:"Tests",review:"Review",queue:"Waiting to merge",merge:"Merging"};
const DOING={write:"being written",check:"in tests",review:"in review",queue:"waiting to merge",merge:"merging"};
const dur=m=>m<1?Math.max(1,Math.round(m*60))+" s":m>=60?Math.floor(m/60)+" h "+Math.round(m%60)+" min":Math.round(m)+" min";
const meas=document.createElement("canvas").getContext("2d");
const tw=(s,f="500 16px AS")=>{meas.font=f;return meas.measureText(s).width};
const clip=(s,w,f)=>{if(tw(s,f)<=w)return s;while(s&&tw(s+"…",f)>w)s=s.slice(0,-1);return s.length>3?s.trimEnd()+"…":""};

// The run as it looked t minutes in.
function at(r,t){if(t>=r.elapsed)return{...r,now:r.elapsed};
 const items=r.items.filter(i=>!(i.born>t)).map(i=>{const segs=i.segs.filter(s=>s[1]<t).map(([k,a,b])=>[k,a,Math.min(b,t)]),fail=(i.fail||[]).filter(f=>f<=t),end=i.segs.at(-1)?.[2];
  const state=!segs.length?"blocked":t>=end&&i.state=="done"?"done":t>=end&&i.state=="question"?"question":segs.at(-1)[0];
  return{...i,segs,fail,state,attempt:segs.length?1+fail.filter(f=>f<t).length:0,ask:(r.asks||[]).some(q=>q.item==i.id&&q.at<=t&&!(q.answered<=t))}});
 return{...r,items,now:t,state:"running",past:true}}

// Items not started yet: how many steps away is each?
function steps(r){const by=Object.fromEntries(r.items.map(i=>[i.id,i])),d={};
 const f=i=>d[i.id]??=(d[i.id]=1,1+Math.max(0,...i.after.map(a=>by[a]).filter(a=>a&&!a.segs.length).map(f)));
 r.items.filter(i=>!i.segs.length).forEach(f);return d}

// Give each item a lane above (+) or below (-) the river so strands cross as little as possible.
function lanes(r){const d=steps(r),E=r.elapsed,span=i=>i.segs.length?[i.segs[0][1],i.state=="done"?i.segs.at(-1)[2]:E+.5]:[E+d[i.id],E+d[i.id]+.9];
 const put=[];r.items.map(i=>({id:i.id,s:span(i)})).sort((a,b)=>a.s[0]-b.s[0]||a.s[1]-b.s[1]).forEach(i=>{let best;
  for(let n=1;n<=r.items.length;n++)for(const side of[1,-1]){const hit=put.some(p=>p.side==side&&p.n==n&&p.s[0]<i.s[1]-.02&&i.s[0]<p.s[1]-.02);if(hit)continue;
   const inside=(t,p)=>p.s[0]+.02<t&&t<p.s[1]-.02;
   const x=put.filter(p=>p.side==side&&p.n!=n).reduce((c,p)=>{const[o,q]=p.n<n?[i,p]:[p,i];return c+o.s.filter(t=>inside(t,q)).length},0),cost=x*100+n*10+(side<0?1:0);
   if(!best||cost<best.cost)best={...i,n,side,cost}}
  put.push(best)});
 return Object.fromEntries(put.map(p=>[p.id,p]))}

const ease=u=>u<=0?0:u>=1?1:u*u*u*(u*(6*u-15)+10);
// A ribbon between two x positions, following y(x) with thickness w(x).
function ribbon(y,w,a,b){const up=[],dn=[],n=Math.max(2,Math.ceil((b-a)/2));for(let k=0;k<=n;k++){const x=a+(b-a)*k/n,s=(y(x+.5)-y(x-.5)),l=Math.hypot(1,s),h=w(x)/2,nx=-s/l*h,ny=h/l;
  up.push(`${(x+nx).toFixed(1)} ${(y(x)+ny).toFixed(1)}`);dn.unshift(`${(x-nx).toFixed(1)} ${(y(x)-ny).toFixed(1)}`)}
 return"M"+up.concat(dn).join("L")+"Z"}

// A strand is one smooth ribbon; each stage shows through its own upright window.
let uid=0;
function band(S,d,a,b,fill,...k){const id="c"+ ++uid;return S("g",{"clip-path":`url(#${id})`},S("clipPath",{id},S("rect",{x:a,y:-500,width:Math.max(.1,b-a),height:2000})),S("path",{d,fill},...k))}

function river(full,{width,small=false,now=full.elapsed,sel=null,pick=null,names=false}){
 const r=at(full,now),S=(t,p,...k)=>el("s:"+t,p,...k),L=lanes(full),live=r.items.filter(i=>i.segs.length),wait=r.items.filter(i=>!i.segs.length),over=full.state=="done";
 const th=small?15:24,pitch=small?27:62,dep=steps(r),deepF=Math.max(0,...Object.values(steps(full)));
 const maxCols=small?4:width>=1500?4:2,colW=small?138:Math.round(Math.max(190,Math.min(330,width*.14))),statusW=over?(small?10:215):0,nextW=over?0:small?Math.min(Math.min(maxCols,deepF+1)*colW+20,width*.5):Math.min(maxCols,deepF+1)*colW+26,left=8,span=Math.max(120,width-left-statusW-nextW-8),x=t=>left+t/full.elapsed*span;
 const up=Math.max(1,...full.items.map(i=>L[i.id].side>0?L[i.id].n:0)),down=Math.max(0,...full.items.map(i=>L[i.id].side<0?L[i.id].n:0));
 const top=small?12:40,base=small?24:46,R=top+(small?up*pitch-4:up*pitch+12),H=R+(down?down*pitch+(small?10:18):0)+(small?14:base);
 const laneY=i=>L[i.id].side>0?R-L[i.id].n*pitch-(small?-4:-14)+(small?0:0):R+L[i.id].n*pitch-(small?4:14),xn=x(r.now);
 const g=[],lab=[],marks=[];
 // the river: wider after every merge
 const merged=live.filter(i=>i.state=="done").map(i=>x(i.segs.at(-1)[2])).sort((a,b)=>a-b),w0=small?4:6,step=Math.min(small?3:5,(small?12:24)/full.items.length);
 const rw=X=>w0+merged.reduce((a,m)=>a+step*ease((X-m+4)/26),0),flat=()=>R,tip=over&&!r.past?xn+(small?4:30):xn;
 // zones and time
 if(!small){lab.push(S("text",{x:left,y:21,class:"zone"},"Done so far"));
  if(!over||r.past){g.push(S("line",{x1:xn,x2:xn,y1:30,y2:H-base+16,stroke:"var(--line)","stroke-width":1.5}));
   if(xn>150)lab.push(S("text",{x:xn-12,y:21,class:"id","text-anchor":"end"},"Now"))}
  const st=[1,2,5,10,15,30,60,120].find(s=>s/full.elapsed*span>=86)||240;for(let t=0;t<=r.now+.01;t+=st)lab.push(S("text",{x:x(t),y:H-8,class:"axis","text-anchor":t?"middle":"start"},t?t+" min":"Start"))}
 // the pipeline ahead: what running items still have to go through, where they merge, and what starts then
 const running=live.filter(i=>i.state!="done"),endX={};let ahead=()=>{};
 if(running.length||wait.length){const px=xn,xe=width-4,tail=small?20:26,need0=running.length?1:0,last=need0+Math.max(0,...wait.map(i=>dep[i.id])),cols=Math.max(1,Math.min(last,maxCols,Math.floor((xe-px-tail)/colW))),cw=Math.min(440,(xe-px-tail)/cols);
  const colEnd=n=>px+n*cw-10,stag=(i,grp)=>(Math.max(...grp.map(o=>L[o.id].n))-L[i.id].n)*(small?12:20);
  running.forEach(i=>endX[i.id]=colEnd(1)-stag(i,running));
  const shown=wait.filter(i=>dep[i.id]+need0<=cols),hid=wait.length-shown.length,outl=[],fill=[],text=[],dots=new Map();
  g.push(S("path",{d:small?`M${px} 0H${xe-12}a12 12 0 0 1 12 12V${H-(down?27:12)}a12 12 0 0 1-12 12H${px}Z`:`M${px} 0H${xe-18}a18 18 0 0 1 18 18V${H-base+2}a18 18 0 0 1-18 18H${px}Z`,fill:"var(--up)"}));if(!small)lab.push(S("text",{x:px+18,y:21,class:"id"},"Still to come"));
  outl.push(ribbon(flat,()=>small?7:14,px,xe-tail/2));
  const dot=(X,id)=>dots.set(Math.round(X),[...(dots.get(Math.round(X))||[]),id]);
  shown.forEach(i=>{const grp=shown.filter(o=>dep[o.id]==dep[i.id]),a=px+(dep[i.id]+need0-1)*cw+12,b=colEnd(dep[i.id]+need0)-stag(i,grp),Y=laneY(i),c=small?22:30+L[i.id].n*8,k=X=>Math.min(ease((X-a)/c),ease((b-X)/c)),y=X=>R+(Y-R)*k(X),above=L[i.id].side>0;
   const need=i.after.filter(n=>r.items.find(j=>j.id==n)?.state!="done"),on=()=>pick&&pick(i.id),all=i.ask?"Waits for your answer":"Waits for "+(need.length>1?need.slice(0,-1).join(", ")+" and "+need.at(-1):need[0]||"the last merge"),lo=a+c*.85,hi=b-c*.85;
   const idw=tw(i.id,"700 16px AS")+8,ty=above?Y-th/2-7:Y+th/2+18,d=ribbon(y,X=>(small?3:6)+(th-(small?3:6))*k(X),a,b),inner=grp.some(o=>L[o.id].side==L[i.id].side&&L[o.id].n>L[i.id].n);
   outl.push(d);fill.push(d);dot(b,i.id);
   text.push(S("g",{class:"item"+(sel==i.id?" sel":""),"data-id":i.id,tabindex:pick?0:null,role:pick?"button":null,"aria-label":`${i.id}, ${i.title}, waits for ${need.join(", ")}`,on:pick?{click:on,keydown:e=>{if(e.key=="Enter"||e.key==" "){e.preventDefault();on()}}}:null},
    S("path",{d,class:"ring",style:"pointer-events:all"}),small?S("text",{x:(a+b)/2,y:Y+4.5,"text-anchor":"middle",style:"font-size:13px;font-weight:700"},clip(i.id,hi-lo+8,"700 13px AS")):[S("text",{x:(a+b)/2,y:Y+5,"text-anchor":"middle",style:"font-size:15px"},tw(all,"500 15px AS")<hi-lo?all:tw(`Waits for ${need.length} others`,"500 15px AS")<hi-lo?`Waits for ${need.length} others`:""),
    i.ask&&[S("circle",{cx:lo+(inner?16:0)+9,cy:ty-5.5,r:10,fill:"var(--call)"}),S("text",{x:lo+(inner?16:0)+9,y:ty,"text-anchor":"middle",style:"font-weight:800;font-size:15px;fill:var(--dark)"},"?")],S("text",{x:lo+(inner?16:0)+(i.ask?26:0),y:ty},S("tspan",{class:"id"},i.id),S("tspan",{dx:8},clip(i.title,b-c*.5-lo-(inner?16:0)-idw-(i.ask?26:0))))],S("title",{},`${i.id}: ${i.title}. Waits for ${need.join(", ")}.`)))});
  ahead=(i,y,w,c)=>{const b=endX[i.id],Y=laneY(i),d=ribbon(y,w,xn,b),order=["write","check","review","merge"],q=i.state=="question",s=i.segs.at(-1),at=order.indexOf(s[0]=="queue"?"review":s[0]),rem=order.slice(at+1),x0=xn+th/2+8,x1=b-c*.6,step=(x1-x0)/Math.max(1,rem.length);
   outl.push(d);fill.push(d);dot(b,i.id);
   if(small){const lx=xn+(q&&xn-x(s[2])<3?16:14),room=b-c*.7-lx,say=q?"needs you":i.state=="write"?"writing":DOING[i.state],full=tw(i.id,"700 13px AS")+4+tw(say,"500 13px AS")<=room;return[S("text",{x:lx,y:Y+4.5,style:"font-size:13px"},S("tspan",{class:"id"},clip(i.id,room,"700 13px AS")),full&&S("tspan",{dx:4},say))]}
   const ty=L[i.id].side>0?Y-th/2-7:Y+th/2+18;
   const t=[S("text",{x:xn+20,y:ty},S("tspan",{class:"id"},i.id),S("tspan",{dx:7,style:q?"font-weight:700":null},q?"needs your answer":[`${DOING[i.state]}, ${dur(s[2]-s[1])} so far`,`${DOING[i.state]}, ${dur(s[2]-s[1])}`,DOING[i.state]].find(t=>tw(t)<b-xn-c*.5-28-tw(i.id,"700 16px AS"))||""))];
   if(Math.abs(y(xn+30)-Y)<2)rem.forEach((m,n)=>{if(tw(STAGE[m],"500 15px AS")+10<step)t.push(S("text",{x:x0+step*(n+.5)-(n==rem.length-1?c*.12:0),y:Y+5,"text-anchor":"middle",class:"t",style:"font-size:15px"},STAGE[m]));if(n)t.push(S("line",{x1:x0+step*n,x2:x0+step*n,y1:Y-th/2,y2:Y+th/2,stroke:"var(--edge)","stroke-width":1}))});
   return t};
  ahead.flush=()=>{const line=outl.map(d=>S("path",{d,fill:"none",stroke:"var(--edge)","stroke-width":small?2.4:3}));return[...line,...fill.map(d=>S("path",{d,fill:"var(--bed)"})),S("path",{d:outl[0],fill:"var(--bed)"}),...text]};
  ahead.top=()=>[...[...dots].map(([X,ids])=>S("circle",{cx:X,cy:R,r:small?4.5:7,fill:"var(--up)",stroke:"var(--ink)","stroke-width":small?1.6:2},S("title",{},ids.join(", ")+" will merge here"))),S("circle",{cx:xe-tail/2,cy:R,r:small?7:9,fill:"var(--up)",stroke:"var(--ink)","stroke-width":small?1.6:2},S("title",{},"Final check")),S("path",{transform:small?`translate(${(xe-tail/2)*.25} ${R*.25}) scale(.75)`:null,d:`M${xe-tail/2-4} ${R}l3 3.2 5.4-6`,fill:"none",stroke:"var(--ink)","stroke-width":2,"stroke-linecap":"round","stroke-linejoin":"round"}),
   small?hid&&S("text",{x:xe-8,y:R-13,"text-anchor":"end",style:"font-size:13px"},`${hid} more`):S("text",{x:xe-8,y:R+(down?30:28),"text-anchor":"end",style:"font-size:15px"},hid?`${hid} more, then the final check`:"Final check")]}
 const water=[S("path",{d:ribbon(flat,rw,0,Math.max(tip,1)),fill:"var(--river)"})];if(over&&!r.past)water.push(S("circle",{cx:tip,cy:R,r:rw(tip)/2,fill:"var(--river)"}));
 // strands, outer lanes first
 const mark=g.length;[...live].sort((a,b)=>L[b.id].n-L[a.id].n).forEach(i=>{const a=x(i.segs[0][1]),done=i.state=="done",b=done?x(i.segs.at(-1)[2]):endX[i.id],e0=done?b:xn,Y=laneY(i),f=i.segs[0]&&full.items.find(j=>j.id==i.id),whole=done?x(f.state=="done"?f.segs.at(-1)[2]:full.elapsed)-a:b-a;
  const c=Math.min(small?26:30+L[i.id].n*8,whole*.42),k=X=>Math.min(ease((X-a)/c),ease((b-X)/c)),y=X=>R+(Y-R)*k(X),narrow=i.segs.filter(s=>s[0]=="queue").map(s=>[x(s[1]),x(s[2])]);
  const w=X=>(small?3:5)+(th-(small?3:5))*Math.min(1,k(X)*1.15)-(narrow.some(([p,q])=>X>p&&X<q)?th*.62*ease((k(X)-.55)/.45):0);
  const parts=[S("path",{d:ribbon(y,X=>w(X)+(small?5:8),a+1,e0-(done?1:0)),fill:"var(--bg)"}),S("path",{d:ribbon(y,X=>w(X)+5,a+6,e0-(done?6:0)),class:"ring"})];
  const body=ribbon(y,w,a,Math.max(a+1,x(i.segs.at(-1)[2])));
  i.segs.forEach(([s,p,q],n)=>{const X1=x(p)+(n?1:0),X2=x(q)-(n<i.segs.length-1?1:0),active=!done&&n==i.segs.length-1&&i.state!="question"&&!r.past;if(X2-X1<.5)return;
   parts.push(band(S,body,n?X1:X1-20,n==i.segs.length-1?X2+20:X2,`var(--${s=="queue"?"review":s})`,S("title",{},`${i.id}: ${STAGE[s]}, ${dur(q-p)}`)));
   if(!small&&s!="queue"){const hit=t=>(i.fail||[]).includes(t)?13:0,lo=Math.max(X1+(n?hit(p):0),a+c*.8),hi=Math.min(X2-(i.state=="question"&&n==i.segs.length-1?19:hit(q)),done?b-c*.8:e0-(active?16:0)),long=STAGE[s]+" "+dur(q-p),t=tw(long,"500 15px AS")+14<=hi-lo?long:tw(STAGE[s],"500 15px AS")+8<=hi-lo?STAGE[s]:"";if(t)parts.push(S("text",{x:(lo+hi)/2,y:Y+5,"text-anchor":"middle",style:`font-size:15px;fill:var(--t-${s})`},t))}
   if(active)parts.push(S("circle",{cx:xn,cy:y(xn),r:th/2+(small?2:3),fill:`var(--${s=="queue"?"review":s})`,stroke:"var(--bg)","stroke-width":2.5}),S("circle",{cx:xn,cy:y(xn),r:small?3:4.5,fill:`var(--t-${s=="queue"?"review":s})`,class:"breathe"}))});
  // stopped, waiting for the user
  const e=x(i.segs.at(-1)[2]);
  if(i.state=="question"){if(xn-e>2)parts.push(S("path",{d:ribbon(()=>Y,()=>th,e+1,xn),fill:"var(--bg)",stroke:"var(--call)","stroke-width":2,"stroke-dasharray":"5 4"}));
   const room=xn-e-th*2;if(!small&&room>tw("Waiting for you","500 15px AS"))parts.push(S("text",{x:(e+xn)/2+8,y:Y+5,"text-anchor":"middle",style:"font-size:15px"},"Waiting for you"));
   parts.push(S("circle",{cx:e,cy:Y,r:small?10:17,fill:"var(--call)",stroke:"var(--bg)","stroke-width":3}),S("text",{x:e,y:Y+(small?5:7.5),"text-anchor":"middle",style:`font-weight:800;font-size:${small?15:22}px;fill:var(--dark)`},"?"))}
  // sent back
  (i.fail||[]).forEach((t,n)=>{const X=x(t);if(i.state=="question"&&Math.abs(X-e)<3)return;parts.push(S("circle",{cx:X,cy:Y,r:small?7:11,fill:"var(--mark)",stroke:"var(--bg)","stroke-width":2.5}),S("path",{d:small?`M${X+3.2} ${Y+2.6}v-1.6a2 2 0 0 0-2-2h-4m2-2.4-2.4 2.4 2.4 2.4`:`M${X+4.8} ${Y+4.5}v-2.4a3 3 0 0 0-3-3h-6.4m3.4-3.6-3.6 3.6 3.6 3.6`,fill:"none",stroke:"var(--markink)","stroke-width":small?1.5:2.1,"stroke-linecap":"round","stroke-linejoin":"round"},S("title",{},`Sent back: ${WHY[i.id]?.[n]||"see the notes"}`)));
   if(!small)parts.push(S("text",{x:X+13,y:L[i.id].side>0?Y+th/2+16:Y-th/2-7,class:"t",style:"font-size:15px"},"Try "+(n+2)))});
  // names
  if(!small){const outer=live.some(o=>o!=i&&L[o.id].side==L[i.id].side&&L[o.id].n>L[i.id].n&&Math.abs(o.segs[0][1]-i.segs[0][1])<1),lx=a+c*(outer?1.25:.9),rm=(done?b-c*.9:e0)-lx-4,idw=tw(i.id,"700 16px AS")+8;if(rm>idw-8||!done)parts.push(S("text",{x:lx,y:L[i.id].side>0?Y-th/2-7:Y+th/2+18},S("tspan",{class:"id"},i.id),S("tspan",{dx:8,class:"t"},(t=>t==i.title||t.length>13?t:"")(clip(i.title,rm-idw)))))}
  else if(names){const n=i.id,lo=a+c*.8,hi=done?b-c*.8:e0-10;if(hi-lo>tw(n,"700 13px AS")+4)parts.push(S("text",{x:lo+3,y:Y+4.5,style:`font-size:13px;font-weight:700;fill:var(--t-${i.segs[0][0]})`},n))}
  if(!done&&!(r.past&&over&&false))parts.push(...ahead(i,y,w,c))
  const on=()=>pick&&pick(i.id);
  g.push(S("g",{class:"item"+(sel==i.id?" sel":""),"data-id":i.id,tabindex:pick?0:null,role:pick?"button":null,"aria-label":`${i.id}, ${i.title}, ${done?"merged":i.state=="question"?"needs your answer":DOING[i.state]}`,on:pick?{click:on,keydown:e=>{if(e.key=="Enter"||e.key==" "){e.preventDefault();on()}}}:null},parts))});
 if(ahead.flush)g.splice(mark,0,...ahead.flush());g.push(...water);if(!small){merged.forEach(X=>g.push(S("circle",{cx:X,cy:R,r:6,fill:"var(--bg)",stroke:"var(--river)","stroke-width":3})));}if(ahead.top)g.push(...ahead.top().filter(Boolean))
 // count, written beside the water it explains
 if(!small){const n=merged.length,t=`${n} of ${full.items.length} merged`;lab.push(S("text",{x:xn+(over&&!r.past?52:20),y:over&&!r.past?R+6:R+26,class:"water"},over&&!r.past?`All ${n} merged`:t))}
 const svg=S("svg",{viewBox:`0 0 ${width} ${H}`,width,height:H,role:"group","aria-label":`River of ${full.id}: ${merged.length} of ${full.items.length} merged`},g,lab,marks);
 // pointing at an item keeps what it waited for, and what waits for it, in view
 const by=Object.fromEntries(full.items.map(i=>[i.id,i]));svg.querySelectorAll(".item").forEach(n=>{const id=n.dataset.id,rel=new Set([id,...by[id].after,...full.items.filter(i=>i.after.includes(id)).map(i=>i.id)]);
  const show=()=>{svg.classList.add("has");svg.querySelectorAll(".item").forEach(m=>m.classList.toggle("on",rel.has(m.dataset.id)))},hide=()=>svg.classList.remove("has");n.addEventListener("mouseenter",show);n.addEventListener("mouseleave",hide)});
 svg._now=xn;svg._end=x(full.elapsed);return svg}

// The key is one strand, drawn the same way as the real ones.
function legend(width){const S=(t,p,...k)=>el("s:"+t,p,...k),W=Math.max(540,Math.min(width,660)),R=62,Y=24,parts=[["write",0,.27],["check",.27,.45],["review",.45,.64],["merge",.64,.86]],a=58,span=W-a-10,x=u=>a+u*span,b=x(.86),c=44;
 const k=X=>Math.min(ease((X-a)/c),ease((b-X)/c)),y=X=>R+(Y-R)*k(X),w=X=>5+19*Math.min(1,k(X)*1.15);
 return S("svg",{class:"key",viewBox:`0 0 ${W} 80`,width:W,height:80,role:"img","aria-label":"How to read a strand: an item leaves the river, is written, tested and reviewed, and merges back. The colour deepens as it gets closer."},
  
  parts.map(([s,p,q])=>band(S,ribbon(y,w,a,b),p?x(p)+1:0,s=="merge"?W:x(q)-1,`var(--${s})`)),S("path",{d:ribbon(()=>R,X=>6+10*ease((X-b+4)/26),0,W),fill:"var(--river)"}),
  parts.map(([s,p,q])=>S("text",{x:s=="write"?(x(p)+c+x(q))/2:s=="merge"?(x(p)+x(q)-c*.6)/2:(x(p)+x(q))/2,y:Y+5,"text-anchor":"middle",style:`font-size:15px;fill:var(--t-${s})`},STAGE[s])),
  S("circle",{cx:b,cy:R,r:6,fill:"var(--bg)",stroke:"var(--river)","stroke-width":3}),S("text",{x:0,y:R-12,class:"t"},"Starts"),S("text",{x:b+12,y:R-16,class:"t"},"Merged"))}
