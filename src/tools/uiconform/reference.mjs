import {spawn} from 'node:child_process';
import * as fs from 'node:fs/promises';
import path from 'node:path';
import os from 'node:os';
import http from 'node:http';
import {createHash} from 'node:crypto';
import {pathToFileURL} from 'node:url';
import {CDP,allowedURL} from './browser.mjs';

const delay=ms=>new Promise(r=>setTimeout(r,ms));
const sha=b=>createHash('sha256').update(b).digest('hex');
export async function serveLocal(root){
 root=await fs.realpath(root);const requests=[],errors=[];
 const server=http.createServer(async(req,res)=>{try{
  const u=new URL(req.url,'http://localhost');const name=decodeURIComponent(u.pathname);
  const target=path.resolve(root,'.'+name);const actual=await fs.realpath(target);
  const rel=path.relative(root,actual);if(rel.startsWith('..')||path.isAbsolute(rel))throw new Error('path outside source root');
  const data=await fs.readFile(actual);requests.push(name);const ext=path.extname(actual);const mime={'.html':'text/html; charset=utf-8','.css':'text/css; charset=utf-8','.ttf':'font/ttf','.png':'image/png','.js':'text/javascript','.mjs':'text/javascript','.json':'application/json'}[ext]||'application/octet-stream';
  const policy="default-src 'self' data:; style-src 'self' 'unsafe-inline'; font-src 'self'; img-src 'self' data:; script-src 'none'; connect-src 'none'";
  res.writeHead(200,{'Content-Type':mime,'Cache-Control':'no-store','Content-Security-Policy':policy});res.end(data);
 }catch(e){if(req.url!='/favicon.ico')errors.push(`${req.url}: ${e.message}`);res.writeHead(404);res.end('Not found');}});
 await new Promise(r=>server.listen(0,'127.0.0.1',r));return {server,origin:`http://127.0.0.1:${server.address().port}`,requests,errors};
}
async function evaluate(c,expression){const r=await c.call('Runtime.evaluate',{expression,awaitPromise:true,returnByValue:true});if(r.exceptionDetails)throw new Error(JSON.stringify(r.exceptionDetails));return r.result.value;}
async function tick(c){await evaluate(c,'new Promise(r=>requestAnimationFrame(()=>requestAnimationFrame(r)))');}
async function applyAction(c,a,dpr){
 const target=a.target==='viewport' && ['scroll','hover','down','up','click'].includes(a.op)?'window':`document.getElementById(${JSON.stringify(a.target)})`;
 if(a.target&&!await evaluate(c,`!!${target}`))throw new Error(`missing action target ${a.target}`);
 if (a.op === 'assert-checked') {
  const checked = await evaluate(c, `${target}.checked`);
  if (checked !== a.value) throw new Error(`expected ${a.target}.checked to be ${a.value}, got ${checked}`);
  return;
 }
 if(['hover','down','up','click'].includes(a.op)){
  const p=a.target==='viewport'?{x:a.x??0,y:a.y??0}:await evaluate(c,`(()=>{const r=${target}.getBoundingClientRect();return {x:r.x+r.width/2,y:r.y+r.height/2}})()`);
  await c.call('Input.dispatchMouseEvent',{type:'mouseMoved',...p});
  if(a.op==='down'||a.op==='click')await c.call('Input.dispatchMouseEvent',{type:'mousePressed',button:'left',clickCount:1,...p});
  if(a.op==='up'||a.op==='click')await c.call('Input.dispatchMouseEvent',{type:'mouseReleased',button:'left',clickCount:1,...p});
 }else if(a.op==='key'){
  const code={Tab:9,Space:32,Enter:13,Escape:27,ArrowDown:40}[a.key];if(!code)throw new Error(`unsupported key ${a.key}`);
  const key = a.key === 'Space' ? ' ' : a.key;
  const event = {key, code:a.key, windowsVirtualKeyCode:code};
  // Enter and Space produce character events as well as physical key events.
  // Chromium activates controls such as <summary> on that character event.
  const text = a.key === 'Enter' ? '\r' : a.key === 'Space' ? ' ' : '';
  await c.call('Input.dispatchKeyEvent', {type:'keyDown', ...event, text});
  await c.call('Input.dispatchKeyEvent', {type:'keyUp', ...event});
 }else if(a.op==='resize'){await c.call('Emulation.setDeviceMetricsOverride',{width:a.width,height:a.height,deviceScaleFactor:dpr,mobile:false});}
 else {
  const val=JSON.stringify(a.value??null);let expr;
  switch(a.op){case 'focus':expr=`${target}.focus()`;break;case 'blur':expr=`${target}.blur()`;break;case 'class-add':expr=`${target}.classList.add(${val})`;break;case 'class-remove':expr=`${target}.classList.remove(${val})`;break;
   case 'set-value':expr=`${target}.value=${val}`;break;case 'set-checked':expr=`${target}.checked=${val}`;break;case 'dialog-open':expr=`${target}.${a.value==='modal'?'showModal':'show'}()`;break;case 'dialog-close':expr=`${target}.close()`;break;case 'scroll':expr=`${target}.scrollTo(${a.x||0},${a.y||0})`;break;default:throw new Error(`unsupported action ${a.op}`);}
  await evaluate(c,expr);
 }await tick(c);
}
export async function captureReference(options){
 const textRasterization=options['text-rasterization']??'system';
 if(!['system','grayscale'].includes(textRasterization))throw new Error('unknown browser text rasterization');
 const root=process.cwd(),out=path.resolve(options.out);await fs.mkdir(out,{recursive:true});
 for(const name of ['reference.png','reference.json'])await fs.rm(path.join(out,name),{force:true});
 const m=JSON.parse(await fs.readFile(options.suite,'utf8')),v=m.cases.find(c=>c.id===options.case);if(!v)throw new Error('case missing');
 const hashes={};for(const p of [options.suite,m.stylesheet,m.font.source,m.font.license,...m.cases.map(c=>c.html)].filter(Boolean))hashes[p]=sha(await fs.readFile(path.resolve(root,p)));
 if(hashes[m.stylesheet]!==m.stylesheetSHA256||m.font.sha256&&hashes[m.font.source]!==m.font.sha256||m.font.licenseSHA256&&hashes[m.font.license]!==m.font.licenseSHA256)throw new Error('input hash mismatch');
 const local=await serveLocal(root);const profile=await fs.mkdtemp(path.join(os.tmpdir(),'kaiju-uiconform-'));let browser,cdp;let stderr='';const blocked=[];
 try{
  const textFlags=textRasterization==='grayscale'?['--disable-lcd-text']:[];
  browser=spawn(options.browser,['--headless=new','--remote-debugging-port=0',`--user-data-dir=${profile}`,'--no-first-run','--no-default-browser-check','--disable-background-networking',...textFlags,'about:blank'],{stdio:['ignore','pipe','pipe'],windowsHide:true});
  let spawnError;browser.on('error',e=>spawnError=e);browser.stderr.on('data',b=>stderr+=b.toString());browser.stdout.on('data',()=>{});
  let version,port;for(let i=0;i<200;i++){if(spawnError)throw spawnError;if(browser.exitCode!==null&&browser.exitCode!==0)throw new Error(`Browser exited ${browser.exitCode}: ${stderr}`);try{port=(await fs.readFile(path.join(profile,'DevToolsActivePort'),'utf8')).split('\n')[0];version=await(await fetch(`http://127.0.0.1:${port}/json/version`)).json();break;}catch{await delay(50);}}
  if(!version)throw new Error('Browser DevTools endpoint did not become ready');
  const pages=await(await fetch(`http://127.0.0.1:${port}/json/list`)).json();const page=pages.find(p=>p.type==='page');if(!page)throw new Error('no browser page target');cdp=await CDP.connect(page.webSocketDebuggerUrl);
  await cdp.call('Page.enable');await cdp.call('Runtime.enable');await cdp.call('Network.enable');await cdp.call('Fetch.enable',{patterns:[{urlPattern:'*'}]});
  await cdp.call('Emulation.setFocusEmulationEnabled',{enabled:true});
  cdp.on('Fetch.requestPaused',async p=>{try{if(allowedURL(p.request.url,local.origin))await cdp.call('Fetch.continueRequest',{requestId:p.requestId});else{blocked.push(p.request.url);await cdp.call('Fetch.failRequest',{requestId:p.requestId,errorReason:'BlockedByClient'});}}catch(e){blocked.push(e.message);}});
  const finalSize=v.actions.filter(a=>a.op==='resize').at(-1)??v;
  await cdp.call('Emulation.setDeviceMetricsOverride',{width:v.width,height:v.height,deviceScaleFactor:v.dpr,mobile:false});await cdp.call('Emulation.setEmulatedMedia',{media:'screen'});
  const url=local.origin+'/'+v.html;await cdp.call('Page.navigate',{url});
  for(let i=0;i<200;i++){if(await evaluate(cdp,`location.href===${JSON.stringify(url)}&&document.readyState==='complete'`))break;if(i===199)throw new Error('document readiness timeout');await delay(25);}
  if(m.capabilities==='kaiju-nes-chromium-v1'){
   await evaluate(cdp,`(async()=>{const f=new FontFace(${JSON.stringify(m.font.family)},'url('+${JSON.stringify(local.origin+'/'+m.font.source)}+')');await f.load();document.fonts.add(f);return true})()`);
  }
  const fontSpec = '16px ' + JSON.stringify(m.font.family);
  await evaluate(cdp,`(async()=>{await document.fonts.load(${JSON.stringify(fontSpec)});await document.fonts.ready;await Promise.all([...document.images].map(i=>i.decode()));return true})()`);
  const scriptedClock=v.actions.some(a=>a.op==='seek');
  let clock=0;
  // New CSS effects start at the logical time of the action that created them.
  const sample=async now=>evaluate(cdp,`(()=>{
    const starts=globalThis.__fixtureEffectStarts??=new WeakMap();
    document.documentElement.getBoundingClientRect();
    for(const effect of document.getAnimations()){
      if(!starts.has(effect)){starts.set(effect,${clock});effect.pause();}
      effect.currentTime=${now}-starts.get(effect);
    }
    return true;
  })()`);
  if(scriptedClock)await sample(0);
  for(const a of v.actions){
    if(a.op==='seek'){await sample(a.value);clock=a.value;await tick(cdp);}
    else {await applyAction(cdp,a,v.dpr);if(scriptedClock)await sample(clock);}
  }
  if(!await evaluate(cdp,"document.hasFocus() && (!document.activeElement?.id || document.activeElement.matches(':focus'))"))throw new Error('Browser focus and CSS :focus disagree');
  if(scriptedClock)await sample(v.clockMs);
  else await evaluate(cdp,`(()=>{for(const a of document.getAnimations({subtree:true})){a.pause();a.currentTime=${v.clockMs}}return true})()`);
  await tick(cdp);
  const metrics=await evaluate(cdp,`(()=>{const metrics={};for(const id of ${JSON.stringify(v.measure)}){const e=document.getElementById(id);if(!e)throw new Error('missing metric '+id);const r=e.getBoundingClientRect(),s=getComputedStyle(e);const styles={};for(const p of ['display','position','color','background-color','font-family','font-size','line-height','opacity','border-image-source','border-image-width','box-shadow','transform'])styles[p]=s.getPropertyValue(p);metrics[id]={rect:{x:r.x,y:r.y,width:r.width,height:r.height},styles,before:{content:getComputedStyle(e,'::before').content},after:{content:getComputedStyle(e,'::after').content},checked:e.checked,disabled:e.disabled,value:e.value,open:e.open}}return {metrics,viewport:{width:innerWidth,height:innerHeight,dpr:devicePixelRatio},supports:{mozMeter:CSS.supports('-moz-appearance','meterbar'),webkitAppearance:CSS.supports('-webkit-appearance','none')},focus:document.activeElement?.id}})()`);
  if(metrics.viewport.width!==finalSize.width||metrics.viewport.height!==finalSize.height||metrics.viewport.dpr!==v.dpr)throw new Error('viewport/DPR mismatch');
  if(blocked.length||local.errors.length)throw new Error(`nonlocal or failed asset requests: ${[...blocked,...local.errors].join('; ')}`);
  const screenshot=await cdp.call('Page.captureScreenshot',{format:'png',fromSurface:true,captureBeyondViewport:false});const bytes=Buffer.from(screenshot.data,'base64');await fs.writeFile(path.join(out,'reference.png'),bytes);
  await fs.writeFile(path.join(out,'reference.json'),JSON.stringify({kind:'browser-reference',backend:version.Browser.startsWith('Edg/')?'edge':'chromium',platform:process.platform,status:'CANDIDATE',approved:false,caseID:v.id,browser:version.Browser,browserProtocol:version['Protocol-Version'],textRasterization,pngSHA256:sha(bytes),inputHashes:hashes,actions:v.actions,clockMs:v.clockMs,localRequests:local.requests,blockedRequests:blocked,...metrics},null,2));console.log(v.id,version.Browser,'candidate',path.join(out,'reference.png'));
 }finally{
  if(cdp){try{await cdp.call('Browser.close',{},2000);}catch{}cdp.socket.close();}
  if(browser&&browser.exitCode===null){await Promise.race([new Promise(r=>browser.once('exit',r)),new Promise(r=>setTimeout(r,2000).unref())]);if(browser.exitCode===null)browser.kill();}
  await fs.writeFile(path.join(out,'browser-stderr.log'),stderr);await new Promise(r=>local.server.close(r));
  await fs.rm(profile,{recursive:true,force:true,maxRetries:6,retryDelay:150}).catch(e=>console.warn('Temporary browser profile cleanup:',e.message));
 }
}
if(process.argv[1]&&import.meta.url===pathToFileURL(path.resolve(process.argv[1])).href){const options={};for(let i=2;i<process.argv.length;i+=2)options[process.argv[i].replace(/^--/,'')]=process.argv[i+1];captureReference(options).catch(e=>{console.error(e);process.exitCode=1;});}
