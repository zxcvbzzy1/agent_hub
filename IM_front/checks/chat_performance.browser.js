// Playwright CLI: run-code --filename IM_front/checks/chat_performance.browser.js
// Open a local production preview first. All API requests use synthetic fixtures.
async (page) => {
  const origin = new URL(page.url()).origin;
  const conversation = { conversation_id: 'perf-long', agent_id: 'perf-agent', title: '性能回归：长历史会话', metadata: {} };
  const code = Array.from({length: 35}, (_, i) => `function task${i}(input) { return input.map(x => ({ value: x + ${i}, valid: true })); }`).join('\n');
  const messages = Array.from({ length: 660 }, (_, i) => ({
    message_id: `m${i}`, conversation_id: conversation.conversation_id, sender_type: i % 2 ? 'agent' : 'user',
    sender_id: i % 2 ? 'perf-agent' : 'perf-user', sender_name: i % 2 ? '性能测试 Agent' : '测试用户',
    status: 'sent', created_at: 1700000000 + i, content_parts: [{ type: 'text', text: `## 历史消息 ${i}\n\n这是完整正文，包含 **Markdown** 和 [安全链接](https://example.test)。\n\n` + (i % 3 === 0 ? '```\n' + code + '\n```' : '正文段落。'.repeat(12)) }], metadata: {},
  }));
  messages[657].content_parts = [{type:'artifact', metadata: {artifact: { type:'document', title:'保留编辑草稿', content:'# 原始文档\n\n可编辑的正文', format:'md', file_path:'draft.md', editable:true, metadata:{agent_id:'perf-agent', file_path:'draft.md',base_sha:'fixture-sha'} }}}];
  messages[658].metadata = {source:'human_question', owner_user_id:'perf-user', question:{confirmation_id:'q1', status:'pending', questions:[{id:'q-text', type:'text', question:'填写后滚出再返回', options:[]}]}};
  messages[659].content_parts[0].text += '\n\n<script>window.__xss=1</script>\n\n[xss](javascript:window.__xss=2)\n\n<img src=x onerror="window.__xss=3">';
  messages[655].content_parts = [{type:'artifact',metadata:{artifact:{type:'web',title:'活跃网页',url:origin+'/fixture-frame?web'}}}];
  messages[656].content_parts = [{type:'artifact',metadata:{artifact:{type:'deploy',title:'部署预览',deployment_id:'fixture-deploy',status:'running',url:origin+'/fixture-frame?deploy'}}}];
  messages[652].content_parts.push({type:'image',url:origin+'/fixture-image',name:'延迟图片'});
  messages[640].content_parts = [{type:'artifact',metadata:{artifact:{type:'deploy',title:'未进入视口的部署',deployment_id:'unseen-deploy',status:'running',url:origin+'/fixture-frame?unseen'}}}];
  const otherConversation = {...conversation, conversation_id:'perf-other',title:'另一个会话'};
  let olderRequests = 0, frameLoads = 0, touches = 0;
  const touched = new Set();
  await page.route('**/fixture-frame?*', async route => {
    frameLoads++;
    await route.fulfill({contentType:'text/html',body:'<!doctype html><title>Stable frame</title><p>网页预览</p>'});
  });
  let releaseImage;
  const imageGate = new Promise(resolve => {releaseImage=resolve;});
  await page.route('**/fixture-image', async route => {
    await imageGate;
    await route.fulfill({contentType:'image/svg+xml',body:'<svg xmlns="http://www.w3.org/2000/svg" width="400" height="220"><rect width="400" height="220" fill="#cde"/></svg>'});
  });
  const errors = [];
  page.on('pageerror', error => errors.push(String(error)));
  await page.route('**/api/**', async route => {
    const url = new URL(route.request().url());
    const path = url.pathname;
    let payload = {items:[]};
    if (path.endsWith('/events') && !url.searchParams.has('view')) return;
    if (path === '/api/im/agents') payload = {items:[{agent_id:'perf-agent', name:'性能测试 Agent', agent_type:'executor'}]};
    else if (path === '/api/im/auth/me') payload = {item:{user_id:'perf-user',username:'perf-user',display_name:'性能验证'}};
    else if (path === '/api/im/agents/perf-agent/conversations') payload = {items:[conversation,otherConversation]};
    else if (path === '/api/im/conversations/perf-long') payload = {item:conversation};
    else if (path === '/api/im/conversations/perf-other') payload = {item:otherConversation};
    else if (path === '/api/im/conversations/perf-other/messages') payload = {items:[{...messages[659],message_id:'other-message',conversation_id:'perf-other',content_parts:[{type:'text',text:'# 新会话内容'}]}],has_more:false};
    else if (path === '/api/im/deployments') payload = {items:[{deployment_id:'fixture-deploy',status:'running',url:origin+'/fixture-frame?deploy'},{deployment_id:'unseen-deploy',status:'running',url:origin+'/fixture-frame?unseen'}]};
    else if (path.endsWith('/touch')) { touches++;touched.add(path.split('/').at(-2)); }
    else if (path === '/api/im/conversations/perf-long/messages') {
      const before = url.searchParams.get('before_id');
      const end = before ? Number(before.slice(1)) : messages.length;
      const start = Math.max(0, end - Number(url.searchParams.get('limit') || 30));
      if (before) olderRequests++;
      await new Promise(resolve => setTimeout(resolve, before ? 200 : 80));
      payload = {items: messages.slice(start,end),has_more:start>0};
    }
    await route.fulfill({status:200, contentType:'application/json',body:JSON.stringify(payload)});
  });
  await page.addInitScript(() => {
    localStorage.setItem('agent-im-auth', JSON.stringify({token:'fixture-only',user:{user_id:'perf-user', username:'perf-user', display_name:'性能验证'}}));
    // Deterministic SSE fixture: exercise the real event consumer without reconnects.
    window.EventSource = class extends EventTarget {
      constructor(url) {
        super(); this.url=String(url); this.readyState=0;
        setTimeout(()=>{
          if(this.readyState===2)return;
          this.readyState=1;this.onopen?.(new Event('open'));
          if(this.url.includes('/conversations/perf-long/events')) {
            const item={event_id:'fixture-scope-event',name:'agent.execution.finished',version:2,category:'scope',
              scope_id:'fixture-scope',conversation_id:'perf-long',run_id:'fixture-run',execution_id:'fixture-execution',
              agent_id:'perf-agent',trace:{},created_at:1700000659.5,payload:{content:'轨迹详情'}};
            this.dispatchEvent(new MessageEvent(item.name,{data:JSON.stringify(item),lastEventId:'fixture/1-0'}));
          }
          this.dispatchEvent(new MessageEvent('stream.ready',{data:'{}',lastEventId:'fixture/2-0'}));
        },100);
      }
      close(){this.readyState=2;}
    };
    window.__perf = {longTasks:[], events:[],workerJobs:0,rawSeen:false};
    const NativeWorker = window.Worker;
    window.Worker = class extends NativeWorker {
      postMessage(...args) { window.__perf.workerJobs++; return super.postMessage(...args); }
    };
    const timers = window.__leaseTimers = new Map();
    const interval = window.setInterval.bind(window), clear = window.clearInterval.bind(window);
    window.setInterval = (fn, ms, ...args) => {const id=interval(fn,ms,...args);if(ms===60000)timers.set(id,()=>fn(...args));return id;};
    window.clearInterval = id => {timers.delete(id);clear(id);};
    new MutationObserver(() => {if(document.querySelector('.markdown-original'))window.__perf.rawSeen=true;}).observe(document,{childList:true,subtree:true});
    new PerformanceObserver(list => { for (const e of list.getEntries()) window.__perf.longTasks.push({start:e.startTime,duration:e.duration}); }).observe({type:'longtask',buffered:true});
    new PerformanceObserver(list => { for (const e of list.getEntries()) if(e.interactionId) window.__perf.events.push({name:e.name,duration:e.duration,inputDelay:e.processingStart-e.startTime,id:e.interactionId}); }).observe({type:'event',buffered:true,durationThreshold:16});
  });
  await page.goto(origin+'/chat');
  await page.locator('.message-row').first().waitFor();
  await page.waitForTimeout(500);
  const assert = (condition, message) => { if (!condition) throw new Error(message); };
  const list = page.locator('.message-list');
  const composer = page.locator('.composer textarea');
  const virtual = await page.locator('.chat-timeline').count() > 0;
  const samples = [];
  for (let i=0; i<10; i++) {
    const previous = olderRequests;
    await list.evaluate(el => {el.scrollTop=0;el.dispatchEvent(new Event('scroll'));el.dispatchEvent(new WheelEvent('wheel',{deltaY:-100}));});
    for(let attempt=0; attempt<50 && olderRequests===previous; attempt++) await page.waitForTimeout(100);
    assert(olderRequests>previous, 'History pagination stalled');
    await page.waitForTimeout(20);
    const anchorBefore = virtual ? await list.evaluate(el => {
      const top=el.getBoundingClientRect().top;
      const row=[...el.querySelectorAll('[data-entry-key]')].find(row=>row.getBoundingClientRect().bottom>top);
      return row ? {key:row.dataset.entryKey,offset:row.getBoundingClientRect().top-top} : null;
    }) : null;
    await page.waitForTimeout(400);
    if(anchorBefore) {
      const offset=await list.evaluate((el,key)=>{
        const row=[...el.querySelectorAll('[data-entry-key]')].find(row=>row.dataset.entryKey===key);
        return row ? row.getBoundingClientRect().top-el.getBoundingClientRect().top : null;
      },anchorBefore.key);
      assert(offset!==null && Math.abs(offset-anchorBefore.offset)<=2,'History prepend moved the reading anchor '+JSON.stringify({anchorBefore,offset,iteration:i}));
    }
    samples.push(await list.evaluate(el => ({top:el.scrollTop,mounted:el.querySelectorAll('.message-row').length,original:el.querySelectorAll('.markdown-original').length})));
  }
  assert(olderRequests>=10,'Fewer than ten pages loaded');
  if (virtual) assert(Math.max(...samples.map(s=>s.mounted))<25,'Mounted rows grew with history');
  await page.waitForFunction(()=>!document.querySelector('[data-render-state="pending"]'),null,{timeout:15000});
  await page.waitForTimeout(200);
  const jobsBefore = await page.evaluate(()=>window.__perf.workerJobs);
  await composer.fill('输入性能测试');
  await composer.pressSequentially('typing response',{delay:30});
  await page.waitForTimeout(300);
  const jobsAfter = await page.evaluate(()=>window.__perf.workerJobs);
  if (virtual) assert(jobsBefore===jobsAfter,'Typing re-parsed historical Markdown '+JSON.stringify({jobsBefore,jobsAfter}));
  const performance = await page.evaluate(()=>({
    workerJobs:window.__perf.workerJobs,rawSeen:window.__perf.rawSeen,
    longTasks:window.__perf.longTasks,events:window.__perf.events,
  }));
  const state = {};
  if (virtual) {
    await list.evaluate(el=>{el.scrollTop=el.scrollHeight});
    await page.waitForTimeout(500);
    const framesBefore = frameLoads;
    const trace = page.locator('.trace-card').filter({has:page.locator('.trace-summary')}).first();
    await trace.locator('.trace-summary').click();
    await page.waitForTimeout(150);
    assert(await trace.locator('.trace-summary').getAttribute('aria-expanded')==='true','Trace did not expand');
    const doc=page.locator('.artifact-document');
    await doc.getByRole('button',{name:/编辑$/}).click();
    await doc.locator('textarea').fill('这是未保存草稿');
    await page.getByPlaceholder('填写回答',{exact:true}).fill('这是未提交回答');
    await composer.focus();
    await list.evaluate(el=>{el.scrollTop=el.scrollHeight/2});
    await page.waitForTimeout(300);
    assert(await trace.count()===1,'Expanded trace was unmounted');
    assert(await doc.count()===1,'Editing document was unmounted');
    assert(await page.getByPlaceholder('填写回答',{exact:true}).count()===1,'Active answer was unmounted');
    assert(await page.locator('.artifact-web iframe').count()===1,'Active web frame was unmounted');
    await page.evaluate(()=>{for(const tick of window.__leaseTimers.values())tick();});
    await page.waitForTimeout(100);
    assert(touches>0,'Page deployment heartbeat stopped');
    assert(touched.has('unseen-deploy'),'An unmounted deployment lost its page-level heartbeat');
    await list.evaluate(el=>{el.scrollTop=el.scrollHeight});
    await page.waitForTimeout(300);
    assert(await doc.locator('textarea').inputValue()==='这是未保存草稿','Document draft was lost');
    assert(await page.getByPlaceholder('填写回答',{exact:true}).inputValue()==='这是未提交回答','Question draft was lost');
    assert(frameLoads===framesBefore,'Frame reloaded on ordinary scrolling');
    await trace.locator('.trace-summary').click();
    await doc.getByRole('button',{name:/预览$/}).click();
    await page.getByPlaceholder('填写回答',{exact:true}).fill('');
    await composer.focus();
    await list.evaluate(el=>{el.scrollTop=el.scrollHeight/2});
    await page.waitForTimeout(300);
    assert(await doc.count()===0,'Inactive document did not recycle');
    await list.evaluate(el=>{el.scrollTop=el.scrollHeight});
    await page.waitForTimeout(300);
    assert((await doc.textContent()).includes('这是未保存草稿'),'Recycled document did not restore its draft');
    state.draftsFramesAndTraces = true;
    await list.evaluate(el=>{el.scrollTop=el.scrollHeight-4000});
    const image=page.locator('img.image-part');
    await image.waitFor();
    await image.scrollIntoViewIfNeeded();
    await page.waitForTimeout(100);
    const imageAnchor=await list.evaluate(el=>{
      const top=el.getBoundingClientRect().top;
      const row=[...el.querySelectorAll('[data-entry-key]')].find(row=>row.getBoundingClientRect().bottom>top);
      return {key:row.dataset.entryKey,offset:row.getBoundingClientRect().top-top};
    });
    releaseImage();
    await image.evaluate(el=>el.complete || new Promise(resolve=>el.onload=resolve));
    await page.waitForTimeout(150);
    const imageOffset=await list.evaluate((el,key)=>{
      const row=[...el.querySelectorAll('[data-entry-key]')].find(row=>row.dataset.entryKey===key);
      return row ? row.getBoundingClientRect().top-el.getBoundingClientRect().top : null;
    },imageAnchor.key);
    assert(imageOffset!==null && Math.abs(imageOffset-imageAnchor.offset)<=2,'Image loading moved the reading anchor');
    state.imageResize = true;
    await page.getByRole('button',{name:/另一个会话.*暂无内容/}).click();
    await page.waitForTimeout(400);
    assert((await list.textContent()).includes('新会话内容'),'Conversation switch did not display new data');
    assert(!(await list.textContent()).includes('这是未保存草稿'),'Old results leaked into another conversation');
    await page.getByRole('button',{name:/性能回归：长历史会话.*暂无内容/}).click();
    await page.waitForTimeout(500);
    assert((await doc.textContent()).includes('这是未保存草稿'),'Conversation-scoped draft was lost');
    state.conversationIsolation = true;
  }
  assert(await page.evaluate(()=>!window.__xss),'Raw or rendered HTML executed script');
  const unsafe=await page.locator('.md-body').evaluateAll(els=>els.some(el=>el.querySelector('script,[onerror],a[href^="javascript:"]')));
  assert(!unsafe,'Unsafe DOM survived sanitization');
  assert(errors.length===0,errors.join('\n'));
  state.historyRetry = await (async () => {
  let failed=false,retried=false;
  await page.route('**/api/im/conversations/perf-long/messages?*', async route=>{
    const url=new URL(route.request().url());
    if(url.searchParams.has('before_id')) {
      if(!failed){failed=true;return route.fulfill({status:503,contentType:'application/json',body:'{"detail":"fixture retry"}'});}
      retried=true;
    }
    return route.fallback();
  });
  await page.locator('.message-list').evaluate(el=>{el.scrollTop=0;el.dispatchEvent(new Event('scroll'));el.dispatchEvent(new WheelEvent('wheel',{deltaY:-100}));});
  await page.locator('.timeline-history button').waitFor();
  await page.locator('.timeline-history button').click();
  await page.waitForTimeout(400);
  if(!failed || !retried || await page.locator('.timeline-history button').count())throw new Error('History retry did not recover');
  return {failed,retried,recovered:true};

  })();
  state.workerSafety = await (async () => {
  await page.addInitScript(() => {
    window.__fakeWorkerFails = true;
    window.Worker = class {
      constructor() { if(window.__fakeWorkerFails)throw new Error('Fixture: Worker unavailable'); }
      terminate() { this.closed=true; }
      postMessage({id}) {setTimeout(()=>{
        if(!this.closed)this.onmessage?.({data:{id,html:'<p>已安全排版</p><img src="x" onerror="window.__xss=99"><a href="javascript:window.__xss=100">bad</a><script>window.__xss=101</script>'}});
      },80);}
    };
  });
  await page.reload();
  await page.locator('.markdown-retry').last().waitFor();
  const rawSafe=await page.evaluate(()=>!window.__xss && document.querySelector('.markdown-original')?.textContent.length>0);
  if(!rawSafe)throw new Error('Worker failure did not preserve safe raw text');
  await page.evaluate(()=>{window.__fakeWorkerFails=false;});
  const content=page.locator('[data-entry-key="message-m659"] .markdown-content');
  await content.locator('.markdown-retry').click();
  await content.locator('.markdown-original').evaluate(el=>{
    const range=document.createRange();range.setStart(el.firstChild,0);range.setEnd(el.firstChild,12);
    const selection=window.getSelection();selection.removeAllRanges();selection.addRange(range);
  });
  await page.waitForTimeout(180);
  const selectedPreserved=await content.locator('.markdown-original').count()===1
    && await page.evaluate(()=>window.getSelection().toString().length===12);
  if(!selectedPreserved)throw new Error('Async Markdown replaced a live selection');
  await page.evaluate(()=>window.getSelection().removeAllRanges());
  await page.waitForTimeout(100);
  const result=await page.evaluate(()=>({
    rawSafe:true,ready:document.querySelectorAll('[data-render-state="ready"]').length,
    xss:window.__xss||0,unsafe:[...document.querySelectorAll('.md-body')].some(el=>el.querySelector('script,[onerror],a[href^="javascript:"]')),
  }));
  if(result.ready<1 || result.xss || result.unsafe)throw new Error('Worker result was not sanitized or retry failed');
  return {...result,selectedPreserved};

  })();
  return {virtual,olderRequests,samples,jobsBefore,jobsAfter,state,performance,frameLoads,touches,errors};
}
