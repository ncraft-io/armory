'use strict'

const knowledgeService='arcknowledge.v1.Knowledge'

async function knowledgeRequest(path,body,session=applicationSession) {
  if (!session?.token) throw Error('请先进入相应的知识库应用。')
  const signal=identity.signal
  const res=await fetch('/arcknowledge/'+path,{method:'POST',signal,credentials:'omit',redirect:'error',
    headers:{Authorization:'Bearer '+session.token,'Content-Type':'application/json'},body:JSON.stringify(body)})
  const result=await res.json().catch(()=>null)
  signal.throwIfAborted()
  if (session!==applicationSession) throw new DOMException('已切换应用','AbortError')
  if (!res.ok || !result) {
    if (res.status===401) applicationSession=undefined
    throw Error(({400:'请核对参数或版次。',401:'应用会话已失效，请重新进入。',403:'当前授权不允许此操作，请核对范围或重新检索。',409:'授权或资料已变化，请重新检索。',404:'请从 ArcKnowledge 试点入口登录。'})[res.status]||'暂时无法核验授权或资料，请稍后再试。')
  }
  return result
}

async function confirmKnowledge(c,inspectOnly=false) {
  const version=generation
  const selected=applicationSession?.session
  if (selected?.employeeId!==c.employeeId || selected?.application!==c.application || selected?.environment!==c.environment) {
    await closeApplication()
    if (version!==generation) return
    const login=await api('directory/applications:enter',{employeeId:c.employeeId,application:c.application,environment:c.environment})
    if (version!==generation) return
    applicationSession=login
  }
  const result=await knowledgeRequest('connections',{connectionId:c.connectionId,generation:c.generation,inspectOnly})
  if (version!==generation) return
  if (!result.enabled) {
    panel('连接尚不可用',result.reason==='pending_confirmation'?'这代凭据还没有在知识库确认。':'此连接已在知识库停用。')
    return
  }
  const box=panel(inspectOnly?'当前可用范围':'连接已确认',connectionTitle(c))
  box.append(node('p',result.visibleFiles?'当前可查 '+result.visibleFiles+' 份已许可版次。':'当前没有可供模型处理的版次。'),
    node('p','工具　'+result.tools.join('、')),node('p','专业　'+result.disciplines.join('、')),node('p','项目　'+result.projects.join('、')),
    node('p','版次　'+(result.editions?.join('、')||'按当前权限及模型许可确定')))
  if (!inspectOnly) agentTemplate(box,c)
}

async function knowledgeDesk(version) {
  const session=applicationSession
  const send=(path,body)=>knowledgeRequest(path,body,session)
  const live=()=>version===generation && session===applicationSession
  const info=await send('workbench',{})
  if (!live()) return
  const tools=new Set(info.tools.map(t=>t.name))
  const search=section('ArcKnowledge · 规范查阅')
  search.append(node('p','专业　'+info.disciplines.join('、')+'　　项目　'+info.projects.join('、')))
  const options=[['search_standard','规范目录'],['search_basis','条文依据'],['search_table','表格']].filter(([name])=>tools.has(name))
  const results=section('查阅结果')
  results.append(node('p','输入规范编号、名称或关键词检索。'))
  const reference=(title,data)=>{
    if (!live()) return
    const box=panel(title,'仅供核对当前版次。项目采用和正式审查结论需另行确认。')
    for (const n of [data.node,data.left,data.right,...(data.candidates||[])].filter(Boolean)){
      box.append(node('h3',[n.standard.number,n.standard.title,n.label,n.title].join(' ')),node('p',n.text))
    }
    if (data.regions) {
      box.append(node('p','原件指纹　'+data.sha256))
      for (const r of data.regions) box.append(node('p','第 '+r.page+' 页　'+(r.pdf_box||r.box||[]).join('、')))
    }
    if (data.items) box.append(node('p','引用可读。语义支持和项目采用尚未核定。'))
    if (data.candidates && !data.candidates.length) box.append(node('p','没有可见的关联候选。'))
    box.append(node('small','请求号　'+data.requestId))
  }
  const call=(name,args)=>send('workbench',{name,arguments:args})
  if (options.length) submitForm(search,[choice('范围','scope',options),field('关键词','query','search','',{required:true,maxLength:512})],'检索',async input=>{
    results.replaceChildren()
    const data=await call(input.scope,{query:input.query})
    if (!live()) return
    results.append(node('h2','可见版次 '+data.visibleFiles+' 份 · '+(data.total??data.hits?.length??0)+' 条结果'))
    for (const entry of data.standards||[]) results.append(node('p',[entry.number,entry.title,entry.edition,entry.discipline].join('　')))
    const hits=data.hits||[]
    let first
    for (const item of hits) {
      const {citationId}=item
      const bar=controls()
      results.append(node('h3',[item.standard.number,item.standard.title,item.label,item.title].join('　')),node('p',item.text),bar)
      for (const [tool,label] of [['read_basis','阅读原文'],['trace_basis','关联依据'],['get_original_page','原页定位'],['verify_basis','核对引用']]) {
        if (!tools.has(tool)) continue
        bar.append(action(label,async()=>{
          const args=tool==='verify_basis'?{items:[{id:'check',claim:'引用可读性',citationIds:[citationId]}]}:{citationId}
          reference(label,await call(tool,args))
        }))
      }
      if (tools.has('compare_editions'))bar.append(action('对比版次',async()=>{
        if (!first){first=citationId;message('请选择另一版的同号依据。');return}
        const left=first
        first=undefined
        reference('版次对比',await call('compare_editions',{left,right:citationId}))
      }))
    }
    results.append(node('small','请求号　'+data.requestId))
  })
  if (info.canPublish&&tools.has('search_standard')) {
    const publish=section('正式发布清单')
    publish.append(node('p','预览仅列出可见项。正式发布将重新核对全部必要版次，缺项时整体停止。'))
    publish.append(action('预览清单',async()=>{
      const data=await send('preview',{})
      if (!live()) return
      const box=panel('发布预览','以下为当前可见的版次。')
      for (const e of data.standards) box.append(node('p',e.number+'　'+e.title))
      const requestId=crypto.randomUUID()
      box.append(action('确认正式发布',async()=>{
        const receipt=await send('publish',{requestId,preview:data.preview})
        if (!live()||!box.isConnected)return
        closePanel()
        message('已登记发布清单，回执 '+receipt.receiptId)
      },'primary'))
    }))
  }
}
