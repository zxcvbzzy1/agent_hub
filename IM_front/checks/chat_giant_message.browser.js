// Separate fresh browser session; open a local production preview first.
async (page) => {
  const origin = new URL(page.url()).origin;
  const code = Array.from({length:2000}, (_, i) => `function task${i}(input) { return input.map(x => ({value: x + ${i}, valid: true})); }`).join('\n');
  const text = '# 巨大正文边界测试\n\n```\n'+code+'\n```';
  const conversation = {conversation_id:'giant',agent_id:'perf-agent',title:'巨大正文边界',metadata:{}};
  const message = {message_id:'giant-message',conversation_id:'giant',sender_type:'agent',sender_id:'perf-agent',status:'sent',created_at:1700000000,content_parts:[{type:'text',text}],metadata:{}};
  await page.route('**/api/**', async route=>{
    const path=new URL(route.request().url()).pathname;
    if(path.endsWith('/events'))return;
    let payload={items:[]};
    if(path==='/api/im/agents')payload={items:[{agent_id:'perf-agent',name:'性能测试 Agent',agent_type:'executor'}]};
    else if(path==='/api/im/agents/perf-agent/conversations')payload={items:[conversation]};
    else if(path==='/api/im/conversations/giant')payload={item:conversation};
    else if(path==='/api/im/conversations/giant/messages')payload={items:[message],has_more:false};
    await route.fulfill({contentType:'application/json',body:JSON.stringify(payload)});
  });
  await page.addInitScript(()=>{
    localStorage.setItem('agent-im-auth',JSON.stringify({token:'fixture-only',user:{user_id:'perf-user',username:'性能验证'}}));
    window.__perf={longTasks:[],events:[]};
    new PerformanceObserver(list=>{for(const e of list.getEntries())window.__perf.longTasks.push({start:e.startTime,duration:e.duration});}).observe({type:'longtask',buffered:true});
    new PerformanceObserver(list=>{for(const e of list.getEntries())if(e.interactionId)window.__perf.events.push({duration:e.duration,inputDelay:e.processingStart-e.startTime});}).observe({type:'event',buffered:true,durationThreshold:16});
  });
  await page.goto(origin+'/chat');
  await page.locator('.markdown-original').waitFor();
  const rawContainsTail=await page.locator('.markdown-original').evaluate(el=>el.textContent.includes('task1999'));
  await page.locator('.composer textarea').pressSequentially('typing while rendering',{delay:30});
  await page.locator('[data-render-state="ready"]').waitFor({timeout:35000});
  const result=await page.evaluate(()=>({
    longTasks:window.__perf.longTasks,events:window.__perf.events,
    nodes:document.querySelectorAll('.md-body *').length,
    hasTail:document.querySelector('.md-body').textContent.includes('task1999'),
    highlighted:document.querySelectorAll('.hljs span').length,
  }));
  if(!rawContainsTail || !result.hasTail || !result.highlighted)throw new Error('Large message was truncated or lost full automatic highlighting');
  return {characters:text.length,codeLines:2000,rawContainsTail,...result};
}
