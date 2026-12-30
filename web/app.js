'use strict';
(()=>{
// Canonicalize before touching saved sessions or showing the password form.
const home='https://'+location.hostname+'/routes/';
if(location.origin!=='https://'+location.hostname||location.pathname!=='/routes/'){
 const a=document.createElement('a');
 a.href=home;a.textContent='Открыть «Маршруты» по HTTPS';
 document.getElementById('loading').replaceChildren(a);
 location.replace(home);
 return;
}
// Network operations use the router's own administration session.
const $=x=>document.getElementById(x);
const el=(tag,t='',cl='')=>{const n=document.createElement(tag);n.textContent=t;n.className=cl;return n};
const regions=new Intl.DisplayNames(['ru'],{type:'region'}), flag=x=>x==='AUTO'?'◎':String.fromCodePoint(...[...x.slice(4,6)].map(c=>127397+c.charCodeAt(0)));
const icon=i=>i===2?'<svg width="23" height="23" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7"><rect x="6" y="2" width="12" height="20" rx="3"/><path d="M10 18h4"/></svg>':(i=>'<svg viewBox="0 0 24 24" width="23" height="23" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linejoin="round">'+(i==0||i==3?'<rect x="2" y="4" width="20" height="14" rx="2"/><path d="M8 21h8M12 18v3"/>':'<rect x="4" y="4" width="16" height="13" rx="1"/><path d="M4 17l-3 3h22l-3-3"/>')+'</svg>')(i);
const sessionKey='supacudy.session',lang=new Intl.Collator('ru');
let data,target,draft,original,tab='nodes',mode='nodes',busy=false,timer,session=sessionStorage.getItem(sessionKey),options,deviceList;
const errors={automation:'Выбери конкретный сервер и разрешённые страны.',qualitybusy:'Проверка уже идёт или мониторинг временно недоступен.',auth:'Войди заново.',lan:'Подключись к Wi-Fi Cudy и открой панель по HTTPS.',origin:'Открой панель по IPv4-адресу своего роутера через HTTPS.',lanchange:'Сеть роутера изменилась. Проверь адреса и привязки устройств перед переносом настроек.',choice:'Обнови список и выбери доступный сервер.',core:'Mihomo не отвечает. Проверь службу Nikki.',invalid:'Проверь имя и список сайтов.',term:'Проверь домен.',stale:'Данные изменились в другой вкладке. Обнови страницу.',lock:'Проверяется подписка или сохраняются правила. Повтори через несколько секунд.',address:'Адрес устройства изменился. Обнови список.',offline:'Подключи устройство к Cudy и обнови список.',reservation:'Изменилась привязка IP. Проверь закреплённые адреса в Supa Cudy.',guard:'Не удалось проверить защиту сети.',conflict:'В Nikki изменён профиль или включены дополнительные правила. Сохранение приостановлено, чтобы не затереть правки.',probe:'Сервер не ответил на проверку. Попробуй другой.',switch:'Не удалось переключить сервер. Проверь список устройств.',profile:'Mihomo отклонил профиль. Прежние правила оставлены.',storage:'Не удалось сохранить данные на роутере.',rollback:'Не удалось полностью вернуть прежнюю конфигурацию. Проверь Nikki.',network:'Проверь подключение к Cudy. Если сохранял изменения, обнови страницу и проверь результат.',capacity:'Достигнут предел в 32 индивидуальные настройки.',verify:'Не удалось проверить правила после применения.',reload:'Не удалось загрузить профиль. Проверь текущие настройки.'};
function msg(t,e=false){clearTimeout(timer);$('toast').textContent=t;$('toast').className=e?'err':'';$('toast').hidden=false;timer=setTimeout(()=>$('toast').hidden=true,e?7100:3200)}
function human(err){return errors[err.message]||'Не удалось выполнить действие. Обнови страницу и проверь настройки.'}
function login(){$('profiles').close();$('renameBox').close();$('qualityBox').close();$('autoBox').close();$('sections').hidden=true;$('about').close();sessionStorage.removeItem(sessionKey);session=null;$('more').hidden=$('loading').hidden=$('panel').hidden=true;$('login').hidden=false;$('password').focus()}
async function call(url,body){
 let r;try{r=await fetch(url,{method:'POST',cache:'no-store',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)})}catch{throw Error('network')}
 if(!r.ok)throw Error(r.status===403?'auth':'network');
 const o=await r.json();if(o.Error){if(o.Error==='auth')login();throw Error(o.Error)}return o
}
const api=(Action,payload={})=>call('/cgi-bin/routes',{Session:session,Action,...payload});
let shared,commonView=location.hash==='#rules';
const emptyRules=()=>({Overrides:{},Sites:[]});
function editing(){return commonView?shared:draft.Personal}
function personalChanged(){return JSON.stringify(draft.Personal)!==JSON.stringify(original.Personal)}
function deviceChanged(){return !!draft&&JSON.stringify(draft)!==JSON.stringify(original)}
function rulesChanged(){return !!draft&&JSON.stringify(shared)!==JSON.stringify(data.Shared)}
function changed(){return deviceChanged()||rulesChanged()}
function modeName(d){return d?.Direct?'Напрямую':(d?.Categories??data.DefaultRules)?'По правилам':'Глобально'}
function mayLeave(){return !busy&&(!changed()||confirm('Отменить несохранённые изменения?'))}
function client(m){return deviceList.find(v=>v.Mac===m)}
function cc(k){return k.startsWith('LOC_')?k.slice(4):k.slice(0,2)}
function country(k){let c=cc(k);if(c==='XX')return 'Без страны';return flag('LOC_'+c)+' '+regions.of(c)}
function shortName(k){
 if(k==='SelectedVPN')return 'Основной · '+country(data.Active.SelectedVPN);
 if(k==='AUTO')return 'Резерв Mihomo';
 if(k==='DEVICE')return 'Сервер устройства';
 if(k==='DIRECT')return 'Напрямую';
 if(k==='REJECT')return 'Блокировать';
 if(k==='Travel')return shortName(data.Active.Travel);
 if(k.startsWith('LOC_'))return country(k);
 if(k.includes('_N_'))return node(k)?.Label||country(k);
 return 'Нет данных'
}
function pretty(v){return [v.Name,v.Hostname].find(x=>x&&x!==v.IP&&x!=='*')||'Устройство'}
function prepare(s){
 if(s.Setup){data=s;$('loading').hidden=$('login').hidden=true;$('profileClose').hidden=$('addBack').hidden=true;$('profiles').showModal();addProfile();return}
 if(!s.Shared||Object.values(s.Devices).some(d=>!d.Personal))throw Error('stale');
 data=s;const all=new Map();
 for(const c of s.Clients||[])if(c.Online||s.Devices[c.Mac]||s.Names?.[c.Mac])all.set(c.Mac,c)
 for(const v of Object.values(s.Devices))if(!all.has(v.Mac))all.set(v.Mac,{Mac:v.Mac,IP:v.IP,Online:false})
 for(const a of Object.values(s.Names||{}))if(!all.has(a.Mac))all.set(a.Mac,{...a,Online:false})
 deviceList=[...all.values()].sort((a,b)=>Number(b.IP===s.Me)-Number(a.IP===s.Me)||Number(b.Online)-Number(a.Online)||a.IP.localeCompare(b.IP));
 options=['DEVICE','AUTO','SelectedVPN','DIRECT','REJECT',...sortedCountries(),...s.Nodes.map(x=>x.ID).filter(x=>s.Choices.includes(x))];
 const state=s.Status.split(' '),ok=['unchanged','refreshed'].includes(state[2]);
 $('subscription').textContent=ok?'Подписка проверена в '+state[1].slice(0,5)+' UTC':s.Status?'Проверь обновление подписки':'Обновление раз в час';
 const rs=(s.RuleStatus||'').split(' ');
 $('ruleStatus').textContent=['unchanged','updated'].includes(rs[2])?'Группы проверены в '+rs[1].slice(0,5)+' · маршруты задаются вручную':s.RuleStatus?'Обновление групп не прошло. Оставлены прежние списки.':'Состав групп проверяется раз в час.';
 const current=activeProfile();
 $('stats').textContent=sortedCountries().length+' стран · '+s.Nodes.length+' серверов';
 $('stats').textContent=current.Title+' · '+$('stats').textContent;
 $('profilePage').title='Профиль VPN · '+current.Title;
 $('ruleStatus').textContent='Группы сохранены в профиле. Обновляются только серверы.';

 if(state[2]==='review')$('subscription').textContent='Проверь замены серверов в разделе «Профили»';
 $('warning').hidden=!s.Busy;$('warning').textContent=s.Busy?errors.conflict:'';
 $('panel').hidden=$('loading').hidden=$('login').hidden=$('more').hidden=true;
 $('panel').hidden=$('more').hidden=$('sections').hidden=false;
 choose(client(target)?target:deviceList[0].Mac)
}
async function load(){
 $('refreshShared').disabled=$('refresh').disabled=true;
 try{prepare(await api('list'))}catch(err){if(err.message!=='auth'){msg(human(err),true);$('loading').textContent=human(err)}}
 finally{$('refreshShared').disabled=$('refresh').disabled=false}
}
function choose(m){
 target=m;const c=client(m);
 original=data.Devices[m]||{Mac:m,IP:c.IP,Name:data.Names?.[m]?.Name||'',Choice:data.Active.Travel,Categories:!!data.DefaultRules,Direct:false,Personal:emptyRules()};
 draft=structuredClone(original);shared=structuredClone(data.Shared);
 $('search').value='';$('filter').value='';$('site').value='';
 $('deviceLayout').hidden=commonView;$('sharedCard').hidden=!commonView;
 $('devicePage').setAttribute('aria-pressed',String(!commonView));
 $('sharedPage').setAttribute('aria-pressed',String(commonView));
 $(commonView?'sharedCard':'settings').append($('rulesPane'));
 $(commonView?'sharedCard':'deviceCard').append($('footer'));
 if(!commonView)display();else updateFooter();
 switchTab(tab)
}
function changeSection(sharedPage){
 if(!data||sharedPage===commonView||!mayLeave())return;
 $('toast').hidden=true;commonView=sharedPage;subsection='groups';
 history.replaceState(null,'',location.pathname+(commonView?'#rules':''));
 choose(target);window.scrollTo(0,0)
}
$('devicePage').onclick=()=>changeSection(false);
$('sharedPage').onclick=()=>changeSection(true);
function display(){
 $('onlineCount').textContent='В сети · '+deviceList.filter(v=>v.Online).length;
 const list=$('devices');list.replaceChildren();
 for(const v of deviceList){
  const d=data.Devices[v.Mac],self=v.IP===data.Me;
  const b=el('button','','device'+(target===v.Mac?' active':''));b.setAttribute('aria-pressed',target===v.Mac);
  const mark=el('span','','pic');mark.innerHTML=icon(self||v.Type==='laptop'?1:v.Type==='phone'?2:0);
  const t=el('div','','info'),name=(target===v.Mac?draft.Name:d?.Name||data.Names?.[v.Mac]?.Name)||pretty(v);
  const route=d?.Choice||data.Active.Travel,resolved=data.Active[route]||route;
  t.append(el('b',name),el('small',v.IP,'ip'),el('small',!v.Online?'Вне сети':(self?'Это устройство':modeName(d))+(d?.Auto?' · Авто':''),'detail'));
  b.append(mark,t,el('span',d?.Direct?'↗':flag('LOC_'+cc(resolved)),'mark right'));
  b.title=name+' · '+v.IP+' · '+(d?.Direct?'Напрямую':shortName(route));
  b.onclick=()=>{if(v.Mac!==target&&mayLeave()){choose(v.Mac);$('devices').querySelector('.active')?.scrollIntoView({behavior:'smooth',block:'nearest',inline:'nearest'})}};list.append(b)
 }
 const v=client(target);
 $('name').textContent=draft.Name||pretty(v);$('address').textContent=v.IP;
 $('facts').textContent=[v.IP,target.toUpperCase(),v.Online?(v.Connection==='wifi'?'Wi-Fi '+(v.Band==='5g'?'5 ГГц':v.Band==='2g'?'2,4 ГГц':''):'Кабель'):'Вне сети'].join(' · ');
 $('active').textContent=original.Direct?'Без VPN':shortName(data.Active[original.Choice]||original.Choice);
 updateFooter()
}
function updateFooter(){
 const diff=changed();
 $('footer').hidden=!diff&&!busy;
 $('save').disabled=!diff||busy||data.Busy;$('cancel').disabled=!diff||busy;
 $('save').textContent=busy?'Сохраняю…':'Сохранить';
 $('explain').textContent=busy?'Проверяю настройки…':commonView?'Общие правила':(personalChanged()?'Личные правила':modeName(draft))+' · '+(draft.Name||draft.IP);
 $('devicePage').disabled=$('sharedPage').disabled=busy;
 for(const [id,on] of [['byRules',draft.Categories&&!draft.Direct],['vpn',!draft.Direct&&!draft.Categories],['direct',draft.Direct]]){
  $(id).classList.toggle('on',on);$(id).setAttribute('aria-pressed',String(on))
 }
 showMode()
}
function showMode(){
 showAuto();
 if(commonView){
  $('rulesPane').hidden=false;
  $('policyHint').textContent='Для всех устройств в режиме «По правилам». Личные правила имеют приоритет.';
  return;
 }
 const [nodes,areas]=$('tabs').children;
 if(draft.Direct&&tab==='areas')tab='nodes';
 nodes.textContent=draft.Direct?'Подключение':'Серверы';areas.hidden=draft.Direct;
 for(const b of $('tabs').children)b.classList.toggle('on',tab===b.dataset.page);
 $('bypass').hidden=!draft.Direct||tab==='policy';$('locationPane').hidden=draft.Direct||tab==='policy';$('rulesPane').hidden=tab!=='policy';
 $('policyHint').textContent=draft.Categories&&!draft.Direct?'Только для этого устройства. Личные правила применяются раньше общих.':'Правила сохранятся. Чтобы они действовали, включи режим «По правилам».';
}
let subsection='groups',measuring=false,measuringIds=new Set();
function switchTab(page){
 if(!busy)$('toast').hidden=true;
 if(!commonView)tab=page;
 showMode();page=commonView?'policy':tab;
 $('groupsButton').classList.toggle('on',subsection==='groups');$('sitesButton').classList.toggle('on',subsection==='sites');
 $('policy').hidden=subsection!=='groups';$('personal').hidden=subsection!=='sites';
 if(page==='policy'){if(subsection==='groups')paintRules();else paintSites()}
 else{mode=tab;paintCountries()}
}
function sortedCountries(){return data.Choices.filter(c=>c.startsWith('LOC_')).sort((a,b)=>lang.compare(regions.of(cc(a)),regions.of(cc(b))))}
function node(id){return data.Nodes.find(x=>x.ID===(data.Active[id]||id))}
const states={great:'Отличное',good:'Хорошее',fair:'Среднее',bad:'Плохое'};
const fmtRate=v=>v?(v/1000).toLocaleString('ru',{maximumFractionDigits:2})+' Мбит/с':'—';
const grade=k=>data.Quality?.Grades?.[node(k)?.ID];
const pending=n=>data.Quality?.Pending?.includes(n);
const timeLabel=t=>new Date(t*1000).toLocaleTimeString('ru',{hour:'2-digit',minute:'2-digit'});
function allowed(k){return data.Nodes.some(n=>n.ID===k)&&data.Choices.includes(k)}
function selectLocation(k){
 const n=node(k);
 if(draft.Auto){
  if(!n||!allowed(n.ID))return msg('Сейчас нет доступного сервера.',true);
  if(draft.Auto.Mode==='smart'&&!draft.Auto.Countries.includes(cc(n.ID)))return msg('Добавь эту страну в список автосмены или выключи автосмену.',true);
  draft.Choice=n.ID;
  if(draft.Auto.Mode==='country')draft.Auto.Countries=[cc(n.ID)]
 }else draft.Choice=k.startsWith('LOC_')&&n?n.ID:k;
 paintCountries();updateFooter()
}
function showAuto(){
 const a=draft.Auto,move=data.Quality?.Moves?.[target];
 $('autoValue').textContent=!a?'Выключена':a.Mode==='country'?'В одной стране':'Умный выбор';
 $('autoValue').classList.toggle('on',!!a);
 let hint='';
 if(a){
  const pool=data.Nodes.filter(n=>a.Countries.includes(cc(n.ID))&&allowed(n.ID));
  if(pool.length<2)hint='В выбранных странах пока нет замены';
  else if(move&&move.To===draft.Choice)hint=timeLabel(move.At)+' · '+shortName(move.From)+' → '+shortName(move.To);
  else hint=a.Countries.map(c=>flag('LOC_'+c)).join(' ')+' · серверов '+pool.length
 }else if(draft.Choice==='AUTO'||draft.Choice.startsWith('LOC_'))hint='Выбрана резервная группа Mihomo. Чтобы закрепить сервер, выбери его в списке.';
 $('autoInfo').textContent=hint
}
let plan,anchor;
$('autoEdit').onclick=()=>{
 anchor=node(draft.Choice)?.ID;
 if(!anchor||!allowed(anchor))return msg('Сначала выбери доступный сервер.',true);
 plan=structuredClone(draft.Auto||{Mode:'country',Countries:[cc(anchor)]});
 $('autoWho').textContent=(draft.Name||pretty(client(target)))+' · '+draft.IP;
 $('autoOn').checked=!!draft.Auto;renderPlan();$('autoBox').showModal()
};
function renderPlan(){
 const on=$('autoOn').checked,smart=plan.Mode==='smart',here=cc(anchor);
 $('autoOptions').hidden=!on;
 for(const [id,active] of [['sameCountry',!smart],['smartCountry',smart]]){
  $(id).classList.toggle('on',active);$(id).setAttribute('aria-pressed',active)
 }
 const pane=$('allowedCountries');pane.hidden=!smart;pane.replaceChildren();
 const available=[...new Set(data.Nodes.filter(n=>allowed(n.ID)).map(n=>cc(n.ID)))];
 const list=[...new Set([here,...plan.Countries,...available])].sort((a,b)=>a===b?0:a===here?-1:b===here?1:lang.compare(regions.of(a),regions.of(b)));
 const count=()=>data.Nodes.filter(n=>allowed(n.ID)&&(smart?plan.Countries.includes(cc(n.ID)):cc(n.ID)===here)).length;
 const summary=()=>{
  $('autoHelp').textContent=(smart?'Отметь разрешённые страны. Текущая страна включена.':country(anchor)+' · смена только внутри страны.')+(count()<2?' Пока нет запасного сервера.':' Доступно серверов — '+count()+'.')
 };
 if(smart)for(const c of list){
  const l=el('label'),input=el('input');
  input.type='checkbox';input.checked=plan.Countries.includes(c);input.disabled=c===here;
  l.append(el('span',country('LOC_'+c)+(c===here?' · текущая':!available.includes(c)?' · временно нет':'')),input);
  input.onchange=()=>{plan.Countries=input.checked?[...plan.Countries,c]:plan.Countries.filter(x=>x!==c);summary()};pane.append(l)
 }
 summary()
}
$('autoOn').onchange=renderPlan;
$('sameCountry').onclick=()=>{plan.Mode='country';renderPlan()};
$('smartCountry').onclick=()=>{plan.Mode='smart';renderPlan()};
$('autoCancel').onclick=()=>$('autoBox').close();
$('autoDone').onclick=()=>{
 if($('autoOn').checked){
  if(plan.Mode==='country')plan.Countries=[cc(anchor)];
  draft.Auto=plan;draft.Choice=anchor
 }else delete draft.Auto;
 $('autoBox').close();updateFooter();paintCountries()
};
function qualityBar(){
 const q=data.Quality;
 const line=!q||q.State==='offline'?'Мониторинг недоступен':q.State!=='ready'?'Подготовка проверки…':q.Limited?'Лимит мобильных проверок':q.DeepNode?'Глубокая проверка…':q.Pending?.length?'Осталось проверить — '+q.Pending.length:q.Metered?'Экономия трафика':'Адаптивная проверка';
 $('qualityLine').textContent=line;
 $('checkList').disabled=q?.State!=='ready'||!!q?.Limited||!!q?.DeepNode||!!q?.Pending?.length||!!sending
}
let inspecting='',sending=false;
function details(n){
 inspecting=n;
 const q=data.Quality,g=q?.Grades?.[n],pane=$('qualityDetails');
 $('qualityTitle').textContent=shortName(n);
 pane.replaceChildren();
 if(g){
  for(const [k,v,cl] of [['Качество',states[g.State],g.State],['Короткий замер',fmtRate(g.Rate)],...(g.Deep?[[('1 МиБ · '+timeLabel(g.Deep.At)),g.Deep.OK?fmtRate(g.Deep.Rate):'Сбой',g.Deep.OK?'':'bad']]:[]),['Соединение TLS',g.TLS?g.TLS+' мс':'—'],['Первый байт',g.First?g.First+' мс':'—'],['Ошибки',g.Failures+' из '+g.Count+' · '+Math.round(100*g.Failures/g.Count)+' %'],['Последняя проверка',timeLabel(g.At)]]){
   const row=el('div','','metric');row.append(el('span',k),el('b',v,'grade '+(cl||'')));pane.append(row)
  }
 }else pane.append(el('p','За последние 15 минут замеров нет.'));
 if(q?.Metered){
  const used=((q.MobileBytes||0)/1048576).toLocaleString('ru',{maximumFractionDigits:2});
  pane.append(el('p','Бюджет проверок за сегодня · '+used+' из 16 МиБ','infoText'))
 }
 const btn=$('qualityRun');
 btn.disabled=!!sending||!!q?.DeepNode||!!q?.Pending?.length||q?.State!=='ready'||!!q?.Limited;
 btn.textContent=q?.DeepNode?'Глубокая проверка…':pending(n)?'Проверяю…':q?.Limited?'Лимит проверок исчерпан':q?.Pending?.length?'Идёт проверка списка':'Проверить сейчас'
}
function qualityButton(n,title){
 const g=grade(n?.ID),text=(pending(n?.ID)||(n&&n.ID===data.Quality?.DeepNode))?'…':g?(g.Rate?fmtRate(g.Rate):'Сбой'):'—';
 const b=el('button','','speed '+(g?.State||''));
 if(g)b.append(el('span'));
 b.append(document.createTextNode(text));
 b.disabled=!n;
 b.title=(g?states[g.State]+' · '+timeLabel(g.At):'Нет замеров')+' · Открыть качество';
 b.setAttribute('aria-label',title+' · '+b.title);
 b.onclick=()=>{details(n.ID);$('qualityBox').showModal()};return b
}
$('qualityClose').onclick=()=>$('qualityBox').close();
async function queue(batch){
 if(sending||!batch.length)return;
 const view=data;sending=true;
 try{
  await api('measure',{Batch:batch});
  if(data===view){data.Quality.Pending=batch;paintCountries()}
 }catch(e){$('qualityBox').close();msg(human(e),true)}
 finally{sending=false;qualityBar();if($('qualityBox').open)details(inspecting)}
}
$('qualityRun').onclick=()=>queue([inspecting]);
$('checkList').onclick=()=>{
 const ids=[...new Set([...$('locations').querySelectorAll('[data-node]')].map(b=>b.dataset.node))];
 if(!ids.length)return;
 const size=Math.ceil(ids.length*(data.Quality.Metered?48:128)/1024);
 if(confirm('Проверить серверы в списке ('+ids.length+')? Примерно '+size+' МиБ плюс служебный трафик. Проверка продолжится в фоне.'))queue(ids)
};
let polling=false;
async function tick(){if(data?.Setup)return;
 if(!session||!data||busy||polling||document.hidden)return;
 polling=true;
 try{
  const cur=data,q=await api('quality');
  if(data!==cur||busy)return;
  const moved=Object.entries(q.Moves||{}).some(([m,v])=>v.At>(cur.Quality?.Moves?.[m]?.At||0));
  cur.Quality=q;
  if(moved&&!changed()&&!$('autoBox').open&&!$('renameBox').open){await load();msg('Сервер устройства обновлён');return}
  if(moved)msg('Сервер изменился. Обнови страницу перед сохранением.',true);
  if(!commonView&&tab!=='policy'&&!draft.Direct){
   if(!measuring&&(!document.activeElement?.closest('#locations')||$('qualityBox').open||document.activeElement?.matches('.speed')))paintCountries();else {
    qualityBar();for(const r of $('locations').querySelectorAll('[data-node]'))r.querySelector('.speed').replaceWith(qualityButton(node(r.dataset.node),shortName(r.dataset.node)))
   }
  }
  if($('qualityBox').open)details(inspecting)
 }catch{}finally{polling=false}
}
setInterval(()=>{if(data?.Quality?.Pending?.length||data?.Quality?.DeepNode||$('qualityBox').open)tick()},2500);setInterval(tick,10000);


function comparePing(a,b){
 const da=node(a)?.Delay||0,db=node(b)?.Delay||0;
 if(!da||!db)return Number(!da)-Number(!db);
 return $('sort').value==='reverse'?db-da:da-db
}
function paintCountries(){
 if(!data)return;
 qualityBar();
 const q=$('search').value.trim().toLowerCase(),box=$('locations'),ns=data.Nodes,scroll=box.scrollTop;
 const keys=mode==='areas'?['SelectedVPN',...sortedCountries()]:ns.filter(x=>data.Choices.includes(x.ID)).sort((a,b)=>a.Rank-b.Rank).map(n=>n.ID);
 if(['quality','speed'].includes($('sort').value)){
  const rank=k=>{const g=grade(k);return !g?-1:$('sort').value==='quality'?g.Score:g.Rate};
  keys.sort((a,b)=>rank(b)-rank(a))
 }
 if(['delay','reverse'].includes($('sort').value))keys.sort(comparePing);
 if($('sort').value==='name')keys.sort((a,b)=>lang.compare(shortName(a).replace(/^\p{Regional_Indicator}+\s*/u,''),shortName(b).replace(/^\p{Regional_Indicator}+\s*/u,'')));
 const frag=document.createDocumentFragment();
 for(const k of keys){
  const n=node(k),first=k==='SelectedVPN'||k==='AUTO';
  const title=first?(k==='AUTO'?'Резерв Mihomo':'Основной сервер'):mode==='nodes'?shortName(k).replace(/^\p{Regional_Indicator}+\s*/u,''):regions.of(cc(k));
  if(q&&!(title+' '+k+' '+shortName(k)).toLowerCase().includes(q))continue;
  const chosen=k===draft.Choice||(mode==='nodes'&&n?.ID===data.Active[draft.Choice])||(mode==='areas'&&node(draft.Choice)&&draft.Choice.includes('_N_')&&k==='LOC_'+cc(draft.Choice));
  const row=el('div','','server'+(chosen?' selected':'')),b=el('button','','location');b.setAttribute('aria-pressed',!!chosen);
  b.append(el('span',first?(k==='AUTO'?'◎':'◈'):flag('LOC_'+cc(k)),'flag'),el('span',title,'truncate'));
  if(chosen)b.append(el('span','✓','tick'));
  b.onclick=()=>selectLocation(k);if(n)row.dataset.node=n.ID;
  const p=n?.Delay||0,waiting=measuringIds.has(n?.ID),failed=!p&&n?.Measured;
  const delay=el('button',waiting?'…':p?p+' мс':failed?'⚠':'—','ping '+(waiting?'':p?(p<=500?'fast':p<=1000?'mid':'slow'):failed?'fail':''));
  delay.title=(failed?'Нет ответа. ':'')+'Измерить ещё раз';delay.setAttribute('aria-label',title+' · '+delay.title);
  delay.disabled=measuring||!n;delay.onclick=()=>measure([n.ID]);row.append(b,qualityButton(n,title),delay);frag.append(row)
 }
 box.replaceChildren(frag);if(!box.children.length)box.append(el('p','Ничего не найдено'));box.scrollTop=scroll
}
async function measure(ids){
 if(measuring||!ids.length)return;
 measuring=true;const stamp=data,btn=$('measure');btn.disabled=true;btn.classList.add('running');
 try{
  for(let i=0;i<ids.length;i+=5){
   const Batch=ids.slice(i,i+5);measuringIds=new Set(Batch);
   btn.querySelector('span').textContent=ids.length>1?i+'/'+ids.length:'…';paintCountries();
   const r=await api('ping',{Batch});if(data!==stamp)break;
   Batch.forEach((id,j)=>{const n=node(id);if(n){n.Delay=r.Delays[j];n.Measured=new Date().toISOString()}})
  }
 }catch(err){msg(human(err),true)}
 finally{measuringIds.clear();measuring=false;btn.disabled=false;btn.classList.remove('running');btn.querySelector('span').textContent='Пинг';paintCountries()}
}
$('sort').value=localStorage.getItem('routesSort')||'order';
$('sort').onchange=()=>{localStorage.setItem('routesSort',$('sort').value);$('locations').scrollTop=0;paintCountries()};
$('measure').onclick=()=>measure(data.Nodes.map(n=>n.ID));
for(const id of ['byRules','vpn','direct'])$(id).onclick=()=>{
 draft.Direct=id==='direct';if(draft.Direct)delete draft.Auto;draft.Categories=id==='byRules';updateFooter();if(tab!=='policy')switchTab(tab)
};
$('more').onclick=()=>$('about').showModal();$('closeAbout').onclick=()=>$('about').close();
$('groupsButton').onclick=()=>{subsection='groups';switchTab('policy')};
$('sitesButton').onclick=()=>{subsection='sites';switchTab('policy')};

function choices(value,withDefault,fn){
 const sel=el('select');if(withDefault)sel.add(new Option('По правилу · '+shortName(withDefault),''));
 for(const k of options)sel.add(new Option(shortName(k),k));
 sel.value=value;sel.onchange=()=>{fn(sel.value);updateFooter()};return sel
}
function resetSelector(id,label){
 const sel=choices('DEVICE','',()=>{});sel.id=id;sel.setAttribute('aria-label',label);$(id).replaceWith(sel)
}
function paintRules(){
 const q=$('filter').value.toLowerCase().trim(),pane=$('categories'),plan=editing().Overrides;
 pane.replaceChildren();
 $('filter').hidden=!commonView;
 $('newGroup').hidden=commonView;
 if(!commonView){
  const free=data.Categories.filter(c=>!plan[c.ID]);
  $('newGroup').hidden=!free.length;
  $('pickGroup').replaceChildren(new Option('Выбери группу',''),...free.map(c=>new Option(c.Title,c.ID)));
  resetSelector('pickVia','Маршрут группы')
 }
 for(const c of data.Categories){
  if(commonView?!c.Title.toLowerCase().includes(q):!plan[c.ID])continue;
  const row=el('div','','rule'),t=el('div');
  const hint=commonView?(plan[c.ID]?'Изначально · '+shortName(c.Via):''):'Общее · '+shortName(shared.Overrides[c.ID]||c.Via);
  t.append(el('b',c.Title),el('small',hint));
  const sel=choices(plan[c.ID]||'',commonView?c.Via:'',v=>{
   if(v)plan[c.ID]=v;else delete plan[c.ID];
   if(commonView)t.lastChild.textContent=v?'Изначально · '+shortName(c.Via):''
  });
  sel.setAttribute('aria-label',c.Title);row.append(t);
  if(commonView)row.append(sel);
  else{
   const buttons=el('div','','row'),remove=el('button','Убрать','remove');
   remove.title='Вернуть общее правило';remove.setAttribute('aria-label','Убрать личное правило для '+c.Title);
   remove.onclick=()=>{delete plan[c.ID];paintRules();updateFooter()};
   buttons.append(sel,remove);row.append(buttons)
  }
  pane.append(row)
 }
 if(!pane.children.length)pane.append(el('p',commonView?'Ничего не найдено':'Личных правил для групп пока нет.'))
}
$('newGroup').onsubmit=e=>{
 e.preventDefault();
 const id=$('pickGroup').value;
 if(commonView||!id||draft.Personal.Overrides[id])return;
 draft.Personal.Overrides[id]=$('pickVia').value;paintRules();updateFooter()
};
function paintSites(){
 const pane=$('rules');pane.replaceChildren();
 const selector=choices('DEVICE','',()=>{});selector.id='action';selector.setAttribute('aria-label','Маршрут нового сайта');$('action').replaceWith(selector);
 editing().Sites.forEach((rule,i)=>{
  const row=el('div','','rule custom'),buttons=el('div','','row');
  row.append(el('b',(i+1)+'. '+rule.Match.replace(/^\+\./,'')));
  const sel=choices(rule.Via,'',v=>rule.Via=v);sel.setAttribute('aria-label',rule.Match);buttons.append(sel);
  for(const [name,step] of [['↑',-1],['↓',1],['Удалить',0]]){
   const b=el('button',name,step?'':'remove');b.type='button';b.disabled=i+step<0||i+step>=editing().Sites.length;
   b.onclick=()=>{editing().Sites.splice(i,1);if(step)editing().Sites.splice(i+step,0,rule);paintSites();updateFooter()};buttons.append(b)
  }
  row.append(buttons);pane.append(row)
 });
 if(!editing().Sites.length)pane.append(el('p',commonView?'Общих сайтов пока нет.':'Личных сайтов пока нет.'))
}
$('newRule').onsubmit=e=>{
 e.preventDefault();let h=$('site').value.trim().toLowerCase().replace(/\.$/,'');
 if(!h||/[\s:/?#@,\\]/.test(h))return msg('Введи только домен, например example.com',true);
 try{h=new URL('https://'+h).hostname}catch{return msg('Проверь домен',true)}
 if(!h.includes('.')||/^[\d.]+$/.test(h)||h.split('.').some(s=>!/^[a-z0-9][a-z0-9-]{0,62}$/.test(s)||s.endsWith('-')))return msg('Введи доменное имя сайта',true);
 if(editing().Sites.some(r=>r.Match==='+.'+h))return msg('Этот сайт уже есть в списке',true);
 editing().Sites.push({Match:'+.'+h,Via:$('action').value});$('site').value='';paintSites();updateFooter()
};
$('filter').oninput=paintRules;$('search').oninput=paintCountries;
for(const b of $('tabs').children)b.onclick=()=>{$('search').value='';$('locations').scrollTop=0;switchTab(b.dataset.page)};
$('save').onclick=async()=>{
 if(!changed()||busy||data.Busy)return;
 const common=rulesChanged(),individual=deviceChanged(),body={Version:data.Version},warnings=[];
 if(individual===common||common!==commonView)return msg('Обнови страницу и повтори изменение.',true);
 if(individual)body.Device=draft;
 if(common){
  body.Shared=shared;
  warnings.push('Изменить общие правила для всех устройств в режиме «По правилам»? Некоторые сайты могут открываться без VPN.')
 }
 if(draft.Direct&&!original.Direct)warnings.push('Отключить VPN для «'+(draft.Name||draft.IP)+'»? Трафик и DNS пойдут напрямую.');
 if(individual&&draft.Categories&&(!original.Categories||personalChanged()))warnings.push('Применить правила к «'+(draft.Name||draft.IP)+'»? Некоторые сайты могут открываться без VPN.');
 if(warnings.length&&!confirm(warnings.join('\n\n')))return;
 body.Confirm=warnings.length>0;
 busy=true;$('panel').inert=true;updateFooter();
 try{const answer=await api('apply',body);prepare(answer);msg(common?'Общие правила сохранены':'Настройки сохранены для '+(original.Name||original.IP))}
 catch(e){msg(human(e),true)}finally{busy=false;$('panel').inert=false;updateFooter()}
};
$('cancel').onclick=()=>choose(target);
$('rename').onclick=()=>{$('renameError').hidden=true;$('nickname').value=draft.Name||pretty(client(target));$('renameBox').showModal();$('nickname').select()};
$('closeName').onclick=()=>$('renameBox').close();
$('renameBox').oncancel=e=>{if(busy)e.preventDefault()};
$('renameForm').onsubmit=async e=>{
 e.preventDefault();if(busy)return;
 const error=$('renameError'),Name=$('nickname').value.trim(),Device={Mac:target,IP:draft.IP,Name};
 busy=true;error.hidden=true;$('renameForm').inert=true;
 try{
  if(!Name)throw Error('invalid');
  const saved=await api('rename',{Device,Version:data.Version});
  if(!saved.Version)throw Error('stale');
  data.Version=saved.Version;
  if(!data.Devices[target]){data.Names??={};data.Names[target]=Device}
  original.Name=draft.Name=Name;
  $('renameBox').close();display();msg('Имя сохранено на роутере')
 }catch(err){error.textContent=human(err);error.hidden=false}
 finally{busy=false;$('renameForm').inert=false;updateFooter()}
};
$('refreshShared').onclick=$('refresh').onclick=()=>{if(mayLeave())load()};
$('sign').onsubmit=async e=>{
 e.preventDefault();$('loginError').textContent='';const button=$('sign').querySelector('button');button.disabled=true;
 try{const r=await call('/cgi-bin/supacudy-login',{password:$('password').value});if(!r.ubus_rpc_session)throw Error('auth');session=r.ubus_rpc_session;sessionStorage.setItem(sessionKey,session);await load()}
 catch(err){$('loginError').textContent=err.message==='auth'?'Проверь пароль администратора.':human(err)}
 finally{$('password').value='';button.disabled=false}
};
$('out').onclick=async()=>{if(!mayLeave())return;try{await call('/ubus',{jsonrpc:'2.0',id:1,method:'call',params:[session,'session','destroy',{}]})}finally{draft=null;login();location.reload()}};
window.addEventListener('beforeunload',e=>{if(changed()||busy){e.preventDefault();e.returnValue=''}});
Object.assign(errors,{
 setup:'Не удалось завершить установку. Проверь состояние Nikki и журнал установки.', provider:'Профиль недоступен. Обнови страницу.',title:'Введи другое короткое название. Можно хранить до 8 профилей.',
 link:'Нужна личная HTTPS-ссылка на подписку. Запроси у провайдера ссылку для Clash/Mihomo.',
 download:'Не удалось загрузить подписку. Проверь ссылку, срок действия, лимит устройств и доступ к серверу.',
 feedsize:'Список пуст или слишком большой. Допустимо до 1 МиБ и 250 поддерживаемых серверов.',
 unsupported:'Подходящих серверов нет. Запроси список Clash/Mihomo с VLESS, Trojan или Shadowsocks.',
 expired:'Предпросмотр устарел. Повтори проверку.',badfeed:'Mihomo не смог прочитать список серверов. Проверь формат подписки.',
 missingnode:'Нет нужного сервера. Проверь страны и замены.',checkvpn:'Основной сервер не прошёл проверку HTTPS. Текущий профиль сохранён.',
 qr:'Не удалось прочитать QR-код. Попробуй чёткий снимок без бликов или вставь ссылку.'
});
let pendingProfile=null,editingId='';
const providers=()=>data.Providers;
const activeProfile=()=>providers().Entries.find(x=>x.ID===providers().Active);
function notice(t='',bad=false){const n=$('providerNotice');n.hidden=!t;n.textContent=t;n.classList.toggle('bad',bad)}
function pane(id){
 for(const k of ['profileList','profileAdd','profileReview'])$(k).hidden=k!==id;
 $('profiles').scrollTop=0;notice()
}
function clearInput(){for(const id of ['profileName','profileLink','qrCamera','qrUpload'])$(id).value=''}
function discardPending(){
 const v=pendingProfile;pendingProfile=null;
 if(v&&session)api('discard',{Provider:{Token:v.Token},Version:data.Version}).catch(()=>{})
}
async function profileWork(label,fn){
 if(busy)return;
 busy=true;$('profileBody').inert=true;$('profileClose').disabled=true;notice(label);
 try{await fn()}catch(e){notice(human(e),true)}
 finally{busy=false;$('profileBody').inert=false;$('profileClose').disabled=false;if(data&&!data.Setup)updateFooter()}
}
function manage(action,Provider,Confirm=false){return api(action,{Provider,Version:data.Version,Confirm})}
function profileRows(){
 clearInput();pane('profileList');editingId='';
 const rows=$('profileRows');rows.replaceChildren();
 const {Active,Entries}=providers();
 const sorted=[...Entries].sort((a,b)=>Number(b.ID===Active)-Number(a.ID===Active));
 $('newProfile').disabled=Entries.length>=8;
 for(const entry of sorted){
  const active=entry.ID===Active,row=el('div','',active?'source selected':'source'),desc=el('div','','sourceDesc');
  desc.append(el('b',entry.Title),el('small',active?'Активен · '+$('subscription').textContent:'Сохранён на Cudy'));
  row.append(desc);
  const controls=el('div','','row');
  {
   const open=el('button',active?'Обновить':'Открыть');
   open.onclick=()=>active?addProfile(entry):preview({ID:entry.ID});
   controls.append(open)
  }
  if(!active){
   const del=el('button','Удалить','remove');
   del.onclick=()=>{if(confirm('Удалить «'+entry.Title+'» с его ссылкой и правилами?'))profileWork('Удаляю профиль…',async()=>{
    prepare(await manage('forget',{ID:entry.ID},true));profileRows();notice('Профиль удалён')
   })};controls.append(del)
  }
  if(controls.children.length)row.append(controls);
  rows.append(row)
 }
}
$('profilePage').onclick=()=>{
 if(busy)return;
 if(changed())return msg('Сначала сохрани или отмени изменения.',true);
 $('toast').hidden=true;profileRows();$('profiles').showModal()
};
$('profileClose').onclick=()=>$('profiles').close();
$('profiles').oncancel=e=>{if(busy||data?.Setup)e.preventDefault()};
$('profiles').onclose=()=>{clearInput();discardPending()};
$('profileBack').onclick=()=>{discardPending();if(data.Setup)addProfile();else profileRows()};
$('newProfile').onclick=()=>addProfile();
$('addBack').onclick=profileRows;
function addProfile(entry){
 clearInput();editingId=entry?.ID||'';pane('profileAdd');
 $('profileNameRow').hidden=!!entry;$('profileName').required=!entry;$('profileLink').required=!entry;
 $('profileLink').placeholder=entry?'Пусто — обновить по сохранённой ссылке':'https://…';
 $('importHint').textContent=entry?'Для обновления «'+entry.Title+'» оставь поле пустым. Новая ссылка заменит прежнюю только после подтверждения.':'Нужна личная HTTPS-ссылка для Clash/Mihomo или списка серверов. QR-код читается в браузере. При проверке Cudy запросит список у провайдера.';
 $(entry?'profileLink':'profileName').focus()
}
$('profileAdd').onsubmit=e=>{
 e.preventDefault();const Link=$('profileLink').value.trim();
 if((!Link&&!editingId)||Link&&!/^https:\/\/[^\s]+$/i.test(Link))return notice(errors.link,true);
 preview({ID:editingId,Title:$('profileName').value.trim(),Link,Mode:'clean'})
};
function preview(input){
 return profileWork('Проверяю список серверов…',async()=>{
  const v=await manage('preview',input);
  clearInput();pendingProfile=v;renderPreview(v)
 })
}
function nodeMenu(select,v,value,blank=false){
 select.replaceChildren();
 if(blank)select.add(new Option('Выбери замену',''));
 for(const n of v.Nodes)select.add(new Option((cc(n.ID)==='XX'?'':flag('LOC_'+cc(n.ID))+' ')+(n.Label||country(n.ID)).replace(/^\p{Regional_Indicator}+\s*/u,''),n.ID));
 select.value=value
}
function renderPreview(v){
 pane('profileReview');
 const fresh=!data.Setup&&['clean','copy'].includes(v.Mode);
 $('reviewName').textContent=v.Entry.Title;
 $('reviewStats').textContent=v.Format+' · серверов '+v.Nodes.length+' · стран '+new Set(v.Nodes.map(n=>cc(n.ID)).filter(x=>x!=='XX')).size+(v.Skipped?' · пропущено '+v.Skipped:'');
 $('profileModeRow').hidden=!fresh;
 if(fresh)$('profileMode').value=v.Mode;
 $('profileHint').textContent={
  clean:'Все устройства начнут работать по базовым правилам через основной сервер. Личные правила, автосмена и прямой режим устройств останутся в старом профиле.',
  copy:'Правила и режимы копируются отдельно. Для закреплённых серверов Cudy подберёт узел той же страны, если он есть.',
  update:'Обновится текущий профиль. Для отсутствующих серверов будет выбран узел той же страны, если он есть.',
  restore:'Вернутся сохранённые правила, серверы и автосмена. Новые устройства получат настройки по умолчанию.'
 }[v.Mode];
 nodeMenu($('profileMain'),v,v.Main);$('profileMain').disabled=v.Mode==='restore';
 const missing=$('profileMissing');missing.replaceChildren();
 for(const [region,places] of Object.entries(v.Missing||{})){
  const l=el('label','Нет страны «'+country('LOC_'+region)+'»');
  const d=el('select');d.dataset.region=region;nodeMenu(d,v,'',true);
  l.append(el('small',[...new Set(places.map(x=>x.trim().replace(/^·\s*/,'')||'По умолчанию'))].join(', ')),d);missing.append(l)
 }
 if(missing.children.length)missing.append(el('small','Замена действует только здесь. Её страна станет доступна для автосмены затронутых устройств.'));
 $('reviewAccess').textContent='Автосмена · '+v.Auto+'  /  '+(v.Direct?.length?'Без VPN — '+v.Direct.join(', '):'Нет устройств полностью без VPN');
 $('reviewNotes').textContent='Группы сайтов хранятся на Cudy. Чужие правила и DNS не импортируются.'+' При включении Cudy проверит основной сервер. Возможен краткий перерыв связи.';
 $('remember').hidden=!fresh;$('activate').className=fresh?'':'primary right';
 $('activate').textContent=v.Mode==='update'?'Применить':'Включить';
 checkReplacements()
}
function checkReplacements(){
 const incomplete=[...$('profileMissing').querySelectorAll('select')].some(x=>!x.value);
 $('activate').disabled=$('remember').disabled=incomplete
}
$('profileMissing').onchange=checkReplacements;
$('profileMode').onchange=async()=>{
 const mode=$('profileMode').value;$('profileMode').value=pendingProfile.Mode;
 await preview({Token:pendingProfile.Token,Mode:mode,Main:$('profileMain').value})
};
for(const action of ['remember','activate'])$(action).onclick=()=>{
 const now=action==='activate';
 if(now&&!confirm((data.Setup?'Cudy закрепит адрес этого устройства и включит Nikki и защиту сети. Соединения могут прерваться.\n':'')+'Применить профиль «'+pendingProfile.Entry.Title+'» для всей сети?'+(pendingProfile.Direct?.length?'\nБез VPN — '+pendingProfile.Direct.join(', '):'')+'\nВозможен короткий перерыв связи.'))return;
 const Replace={};for(const d of $('profileMissing').querySelectorAll('select'))Replace[d.dataset.region]=d.value;
 const Provider={Token:pendingProfile.Token,Mode:pendingProfile.Mode,Main:$('profileMain').value,Replace};
 profileWork(now?'Проверяю VPN и применяю настройки…':'Сохраняю на Cudy…',async()=>{
  const s=await manage(action,Provider,true);
  pendingProfile=null;if(s.Installed){location.reload();return}prepare(s);profileRows();notice(now?'Активный профиль — '+activeProfile().Title:'Сохранено. Активный профиль не изменился.')
 })
};
let qrDecoder;
function getDecoder(){
 if(!qrDecoder)qrDecoder=new Promise((resolve,reject)=>{
  const script=document.createElement('script');script.src='jsQR.js?v=1.4.0';
  script.onload=()=>resolve(window.jsQR);script.onerror=()=>{qrDecoder=null;reject(Error('qr'))};document.head.append(script)
 });
 return qrDecoder
}
async function readQr(file){
 if(!file||file.size>16*1024*1024)throw Error('qr');
 const src=URL.createObjectURL(file);
 try{
  const img=new Image();img.src=src;await img.decode();
  const scale=Math.min(1,1800/Math.max(img.naturalWidth,img.naturalHeight));
  const canvas=el('canvas');canvas.width=img.naturalWidth*scale;canvas.height=img.naturalHeight*scale;
  const ctx=canvas.getContext('2d');ctx.drawImage(img,0,0,canvas.width,canvas.height);
  const rgb=ctx.getImageData(0,0,canvas.width,canvas.height);
  const decode=await getDecoder(),qr=decode(rgb.data,rgb.width,rgb.height);
  if(!qr?.data)throw Error('qr');return qr.data.trim()
 }catch{throw Error('qr')}finally{URL.revokeObjectURL(src)}
}
for(const [btn,file] of [['pickQr','qrUpload'],['takeQr','qrCamera']]){
 $(btn).onclick=()=>$(file).click();
 $(file).onchange=()=>{const f=$(file).files[0];if(!f)return;
  $('profileLink').value='';$(file).value='';
  profileWork('Читаю QR-код…',async()=>{
   const value=await readQr(f);
   if(!/^https:\/\/[^\s]+$/i.test(value)||value.length>4096)throw Error('link');
   let u;try{u=new URL(value)}catch{throw Error('link')}
   if(u.username||u.password)throw Error('link');
   $('profileLink').value=value;notice('Адрес из QR — '+u.hostname+'. Нажми «Проверить», если доверяешь источнику.')
  })
 }
}

if(session)load();else login();
})();
