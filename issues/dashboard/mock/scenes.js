// The situations the mock can show. Real ones are cut from the two real runs; the rest are invented.
// A run as it stood t minutes in. Costs count only items that had finished by then.
const snap=(r,t,o={})=>{const a=at(r,t);return{...a,past:false,now:undefined,elapsed:t,state:"running",idle:.33,extra:0,
 final:undefined,items:a.items.map(i=>({...i,cost:i.state=="done"?i.cost:0})),...o}};
// After you answer, a stopped item carries on.
const resume=(r,id)=>({...r,idle:.1,items:r.items.map(i=>i.id!=id?i:{...i,state:i.segs.at(-1)[0],segs:[...i.segs.slice(0,-1),[i.segs.at(-1)[0],i.segs.at(-1)[1],r.elapsed]],fail:(i.fail||[]).filter(f=>f<r.elapsed-4)})});
const ask=REAL.asks[0],added=REAL.items.find(i=>i.id==ask.item);
const QS={
 real:{id:"real",run:"manifest",item:ask.item,wait:72-ask.at,short:"Add one more item to this run?",text:`${added.by[0]} suggests one more item. Add it to this run?`,
  brief:"pr10 deleted an old documentation page, as planned. It then noticed that 11 code files have a comment at the top saying “see that page”. It offers to fix those comments as one small extra task.",
  simple:"An old page was removed. Eleven files still mention it. pr10 asks: shall I fix those mentions too? It's tidying up, nothing more.",
  advice:"I'd add it. It only touches comments, so it can't change how Pantry works, and leaving it means 11 files point at a page that no longer exists. The cost is a few more minutes.",
  who:"pr10 (Docs cutover, delete the proposal), while it was being written.",
  why:"pr10 deleted the page docs/manifest-proposal.md. Comments at the top of 11 source and test files still send readers to that deleted page. Fixing them isn't part of what pr10 was asked to do, so it suggests a separate item.",
  waiting:"Nothing is blocked. pr10 carries on, but the run can't finish until you answer.",
  opts:[{label:"Add it",then:"The comments get fixed. Nothing about how Pantry works changes."},{label:"Leave it out",then:"The comments keep pointing at a page that no longer exists. Nothing breaks."}],
  doc:["The suggested item, as pr10 wrote it",`Point code comments at the docs that replaced the manifest proposal

Goal: docs/manifest-proposal.md is deleted, but the header comments of these files still send readers to it. Point them at docs/design.md and docs/installs.md.

Out of scope: any change other than comments.

How it's checked: a search for "manifest-proposal" in src and test finds nothing, and the whole project still builds.`],
  talk:[["What is “the proposal”?","A planning page that described the manifest feature before it was built. The finished docs replaced it, so pr10 deleted it."],["So is this just cleanup?","Yes. Only comments change. No behaviour, no tests, no docs."],["Is this risky?","Very little. Only comments change, in 11 files. It's checked by a search for the old page's name and a full build."],["What happens if I leave it out?","The run finishes with its 7 planned items. The comments stay wrong, which confuses readers but breaks nothing."],["How long will it add?","Hard to say exactly. It's a small item that waits for pr10, then goes through writing, tests, review and merge like the others."]],
  apply:()=>snap(REAL,77)},
 table:{id:"table",run:"billing",item:"api-2",wait:12,short:"Which table should hold refunds?",text:"Which table should hold refunds?",
  brief:"api-2 has to save refunds somewhere, and the plan doesn't say where. It can put them in the existing list of payments, or in a new list of their own. The two lead to different code, so it stopped to ask.",
  simple:"Refunds need a home. Either they share one with payments, or they get their own. api-2 can't guess which you want.",
  advice:"I'd give refunds their own table. Nothing that already works has to change, and it's the easier choice to undo.",
  who:"api-2 (Store refunds), while it was being written.",
  why:"A refund could be a row in the existing payments table with a negative amount, or a row in a new refunds table. The plan doesn't say which, and the two lead to different code.",
  waiting:"api-2 has stopped. ui-4 can't start until api-2 has merged.",
  opts:[{label:"payments",then:"No new table. Every report that adds up payments has to learn to skip refunds."},
   {label:"refunds",rec:true,then:"One new table. Existing reports aren't touched. Conflux recommends it because the refund model from api-1 already has fields a payment doesn't have."}],
  doc:["What api-2 was asked to do","Store refunds\n\nSave each refund with its amount, reason and the payment it belongs to, so the refund endpoint (api-3) and the refund button (ui-4) can use it."],
  talk:[["Which is easier to undo later?","The refunds table. Dropping a separate table is simpler than untangling refund rows from payments."],["Does this affect existing data?","No. Neither choice changes payments that are already stored."]],
  apply:r=>resume(r,"api-2")},
 tests:{id:"tests",run:"billing",item:"api-3",wait:3,short:"api-3 failed its tests three times. Try again?",text:"api-3 failed its tests three times. Try again?",
  brief:"api-3 has tried three times, and the same test failed each time: a refund bigger than the original payment is accepted when it should be refused. Conflux stops after three tries and asks what you want.",
  simple:"api-3 keeps getting one thing wrong. Do you want it to try once more, or give up on it?",
  advice:"I'd try once more. The failure is one specific missing check, and the next try is told exactly which one.",
  who:"Conflux itself, after api-3 used up its three tries.",
  why:"The same refund test failed each time: a refund larger than its payment is accepted when it should be refused. Each try fixed something else and left that one.",
  waiting:"api-3 has stopped. Nothing else waits for it, so the run can finish without it.",
  opts:[{label:"Try again",rec:true,then:"api-3 gets one more try, with the failing test pointed out to it. The earlier tries cost about $0.70 each."},
   {label:"Raise the spending limit",then:"The run may spend more than its $15 limit, then api-3 tries again."},{label:"Drop the item",then:"billing finishes without the refund endpoint. You'd have to build it another way."}],
  doc:["The failing test","refuses a refund larger than the payment\n\nExpected the request to be refused. It was accepted and the refund was stored."],
  talk:[["Why did it fail three times?","Each try changed the endpoint but never added the check that compares the refund with the payment."],["What has api-3 cost so far?","$2.10 over three tries."]],
  apply:r=>resume(r,"api-3")}};
const docs=fin("docs-site",5,3.1,42),half=snap(REAL,20),search=many[0],auth=many[1];
const bad={...fin("billing",4,4.2,47,"api-"),final:[44,47,"failed"],problem:"Two tests fail once all four items are combined."};
const SCENES={
 now:{label:"Working",runs:[EARLIER,half,docs]},
 ask:{label:"Needs your answer",runs:[EARLIER,snap(REAL,72),search,docs],qs:[QS.real]},
 stuck:{label:"One is stuck",runs:[EARLIER,half,{...search,idle:25},docs]},
 stopped:{label:"Conflux stopped",runs:[EARLIER,{...half,idle:12},{...search,idle:12},docs],stopped:true},
 many:{label:"Many at once",runs:[billing("qf"),EARLIER,snap(REAL,45),search,{...auth,idle:25},many[2],many[3],many[4],many[5],docs,fin("cleanup",2,.8,11)],qs:[QS.table,QS.tests]},
 done:{label:"Finished",runs:[EARLIER,REAL,docs]},
 bad:{label:"Finished with problems",runs:[bad,docs]},
 empty:{label:"Nothing yet",runs:[]}};
