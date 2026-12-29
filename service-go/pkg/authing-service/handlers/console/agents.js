'use strict'

// Sensitive operations stay in one native dialog. Replacing the page or
// switching identities drops the entire prompt, including one-time secrets.
function closePanel() {
  const active = page.querySelector('dialog')
  if (!active) return
  active.querySelectorAll('input,textarea').forEach(el => { el.value = '' })
  active.close()
  active.remove()
}
function panel(title, summary) {
  closePanel()
  const box = node('dialog')
  box.setAttribute('aria-label',title)
  box.oncancel = event => { event.preventDefault(); closePanel() }
  const header = node('div',undefined,'panel-heading')
  header.append(node('h2',title), action('关闭',closePanel))
  box.append(header)
  if (summary) box.append(node('p',summary))
  page.append(box)
  box.showModal()
  return box
}
function dateText(value) {
  return value ? new Date(value).toLocaleString('zh-CN',{hour12:false}) : '—'
}
function choice(label, name, entries, value) {
  const wrap = node('label',label), select = node('select')
  select.name = name
  for (const [id, text] of entries) select.add(new Option(text,id))
  if (value != null) select.value = value
  wrap.append(select)
  return wrap
}
function field(label, name, type='text', value='', options={}) {
  const wrap = node('label',label)
  const input = node(type==='textarea'?'textarea':'input')
  if (type!=='textarea') input.type=type
  Object.assign(input, {name, value}, options)
  wrap.append(input)
  return wrap
}
function controls(...children) {
  const wrap = node('div',undefined,'bar')
  wrap.append(...children)
  return wrap
}
// Show errors next to the form, including inside modal dialogs.
function submitForm(parent, inputs, label, submit) {
  const form = node('form'), button = node('button', label, 'primary')
  const error = node('p',undefined,'form-error')
  error.setAttribute('role','alert')
  form.append(...inputs,button)
  form.onsubmit = async event => {
    event.preventDefault()
    if (button.disabled) return
    const version = generation
    button.disabled=true
    error.textContent=''
    const values = Object.fromEntries(new FormData(form))
    form.querySelectorAll('input[type=password]').forEach(el=>{el.value=''})
    try { await submit(values,form) }
    catch (err) {
      if (version === generation && err.name!=='AbortError') {
        if (error.isConnected) error.textContent=err.message
        else message(err.message,true)
      }
    } finally { button.disabled=false }
  }
  parent.append(form,error)
  return form
}
// Never retry verification or a consuming action automatically. Both may
// have committed if the device lost the response.
async function stepUp(target, summary, commit) {
  const version = generation, caller=page.querySelector('dialog')
  const result = await api('authentication:begin_step_up',target)
  if (generation!==version || caller!==page.querySelector('dialog')) return
  const box = panel('追加验证',summary)
  box.append(node('small','本次验证只用于上述操作，有效至 '+dateText(result.expireTime)+'。'))
  const fields=[field('当前密码','password','password','',{required:true,autocomplete:'current-password'})]
  if (result.requireTotp) fields.push(field('动态验证码','otp','password','',{required:true,inputMode:'numeric',pattern:'[0-9]{6}',autocomplete:'one-time-code'}))
  const form=submitForm(box,fields,'验证并确认',async values=>{
    let proof
    try {
      const verified=await api('authentication:verify_step_up',{challenge:result.challenge,...values})
      proof=verified.proof
      if (!box.isConnected || generation!==version) return
      if (!proof) throw Error('未取得有效证明。')
    } catch(err) {
      if (!box.isConnected || generation!==version) return
      if (err.status===401 || err.status===403) throw Error('验证未通过。请核对输入，过期后请重新发起。')
      throw err
    }
    box.replaceChildren(node('p','验证通过，正在提交…'))
    box.oncancel=event=>event.preventDefault()
    try {
      await commit(proof)
      if (box.isConnected) closePanel()
    } catch(err) {
      if (!box.isConnected || generation!==version) return
      box.oncancel=closePanel
      box.replaceChildren(node('h2','请核对操作结果'),node('p',err.message),action('关闭',closePanel))
    }
  })
  form.elements.password.focus()
}
function revokeEverythingButton() {
  return action('退出所有设备并撤销个人凭据',async()=>{
    if (!confirm('此操作会退出所有设备和应用，并永久撤销本人在所有公司的全部 Agent 凭据。确定继续？')) return
    await api('me/credentials:revoke_all',undefined,'POST')
    notifyLogout()
  },'warn')
}

const agentStatus={active:'有效',overlap:'换发重叠期',expired:'已到期',revoked:'已撤销'}
function connectionTitle(c) {
  return [c.name,'第 '+c.generation+' 代',agentStatus[c.status]||c.status].join(' · ')
}
function scopeTitle(a) {
  return [a.companyId,a.application,a.environment,a.employeeId].join(' · ')
}
function agentMetadata(parent,c) {
  const meta=node('dl',undefined,'metadata')
  for (const [key,value] of [
    ['连接编号',c.connectionId],['范围',scopeTitle(c)],['用途与工具',[c.purpose,...(c.tools||[])].join(' / ')],
    ['签发时间',dateText(c.createTime)],['最近使用',dateText(c.lastUseTime)],['到期时间',dateText(c.expireTime)]
  ]) meta.append(node('dt',key),node('dd',value))
  parent.append(meta)
}
function revokeAgent(c) {
  return action('撤销连接',async()=>{
    if (!confirm('立即撤销「'+c.name+'」的全部代次，包括重叠期凭据？其他连接不受影响。')) return
    await api('me/agents:revoke',{connectionId:c.connectionId})
    await show('我的 MCP')
    message('已撤销该连接的全部代次。')
  },'warn')
}
function agentTemplate(box,c) {
  box.append(node('h3','配置模板'),node('pre',c.template||'暂无配置模板'))
  box.append(node('p','请将凭据保存在 Agent 的私有环境变量或系统密钥库中。不要写入项目、共享配置、提示词或日志。'))
}
function probeForm(box,access,c) {
  box.append(node('h3','隔离试连'),node('p','仅验证这条连接的访问状态。不会读取业务资料。'))
  const result=node('p')
  result.setAttribute('role','status')
  submitForm(box,[field('个人访问令牌','pat','password','',{required:true,autocomplete:'off'})],'开始试连',async ({pat})=>{
    result.textContent='正在试连…'
    try {
      const {application,environment,audience,service}=access
      const response=await api('agents:probe',{application,environment,audience,service,purpose:'mcp_read',tool:'probe'},'POST',pat.trim())
      if (response.connectionId!==c.connectionId || String(response.generation)!==String(c.generation)) {
        result.textContent='该令牌不属于选定连接的这一代。'
      } else {
        result.textContent=response.status==='no_data'?'试连成功，隔离环境暂无可用资料。':'未识别的试连响应。'
      }
    } catch(err) {
      result.textContent=({401:'未认证。凭据无效、已到期或已撤销。',403:'没有试连权限，请核对应用授权。',429:'请求过于频繁，请稍后重试。',503:'授权服务暂不可用，请稍后重试。'})[err.status] || '无法完成试连，请检查网络和凭据。'
    }
  })
  box.append(result)
}
function issueAgent(access, existing) {
  const rotating=!!existing
  const box=panel(rotating?'换发凭据':'添加 Agent',scopeTitle(access))
  const max=access.maxDays||30
  const knowledge=access.service===knowledgeService
  box.append(node('p',knowledge?'请填写允许的只读工具。领取后用本人应用会话确认连接。换发保留原有上限。':'用途为 MCP 只读，当前工具仅支持隔离试连。每个 Agent 应使用独立连接。'))
  const inputs=[
    field('Agent 名称','name','text',existing?.name||'',{required:true,readOnly:rotating,maxLength:96}),
    field('有效天数（上限 '+max+' 天）','days','number',Math.min(max,30),{required:true,min:1,max})
  ]
  if (knowledge && !rotating) {
    inputs.push(field('允许的工具，逗号分隔','tools','textarea',(access.tools||[]).join(', '),{required:true}),
      field('限定项目编号，留空使用当前范围','projects'),
      field('限定版次编号，留空按授权筛选','editions'))
  }
  if (rotating) {
    inputs.push(field('旧凭据保留秒数','overlapSeconds','number',0,{required:true,min:0,max:86400}))
    box.append(node('p','默认立即停止旧凭据，最长保留 24 小时。若有泄露风险，请直接撤销整个连接。'))
  }
  submitForm(box,inputs,'继续验证',async values=>{
    if (!values.name.trim()) throw Error('请填写可辨认的名称。')
    if (new TextEncoder().encode(values.name.trim()).length>96) throw Error('名称最多 96 字节，约 32 个汉字。')
    const {application,environment,employeeId}=access
    const requestId=Array.from(crypto.getRandomValues(new Uint8Array(16)),v=>v.toString(16).padStart(2,'0')).join('')
    const request={application,environment,employeeId,requestId,name:values.name.trim(),days:Number(values.days),purpose:'mcp_read',tools:['probe']}
    if (knowledge) {
      const codes=s=>[...new Set((s||'').split(/[,，\s]+/).filter(Boolean))]
      request.tools=rotating?existing.tools:codes(values.tools)
      if (!request.tools?.length || request.tools.some(key=>!access.tools.includes(key))) throw Error('请核对工具清单。')
      if (!rotating) {request.projectIds=codes(values.projects);request.editionIds=codes(values.editions)}
    }
    if (rotating) Object.assign(request,{connectionId:existing.connectionId,generation:existing.generation,overlapSeconds:Number(values.overlapSeconds)})
    const op=rotating?'rotate':'issue'
    const target={application,employeeId,operation:op+'_agent',target:rotating?existing.connectionId:requestId}
    const summary=(rotating?'换发':'创建')+'「'+request.name+'」，有效 '+request.days+' 天。'+scopeTitle(access)+(rotating?'，旧凭据保留 '+request.overlapSeconds+' 秒。':'')
    const version=generation
    await stepUp(target,summary,async proof=>{
      let result
      try { result=await api('me/agents:'+op,{...request,proof}) }
      catch(err) {
        if (!err.status || err.status>=500) throw Error('签发结果未确认。请刷新连接列表核对，如已签发但未收到明文，请先撤销该连接再创建。')
        throw err
      }
      if (generation!==version) return
      if (result.replayed || !result.token) {
        await show('我的 MCP')
        message('该请求已处理，无法再次查看明文。遗失后请先撤销该连接再创建。',true)
        return
      }
      const issued=panel('仅本次显示个人凭据',connectionTitle(result.connection))
      const secret=field('个人访问令牌','issued','text',result.token,{readOnly:true,autocomplete:'off',spellcheck:false})
      secret.lastChild.onclick=()=>secret.lastChild.select()
      issued.append(secret,node('p','请立即保存。关闭后无法再次查看。'))
      agentTemplate(issued,result.connection)
      if (knowledge) issued.append(node('p','回到列表点击「确认连接」。每次换发均需确认，未确认时不能查阅。','attention'))
      const refresh=()=>show('我的 MCP')
      const dismiss=issued.querySelector('button')
      dismiss.onclick=()=>run(refresh,dismiss)
      issued.oncancel=event=>{event.preventDefault();dismiss.click()}
      issued.append(action('已保存，返回连接列表',refresh,'primary'))
    })
  })
}
async function myAgents(version) {
  const directory=await api('me/agents')
  if (generation!==version) return
  const access=directory.access||[], connections=directory.connections||[]
  const add=section('可用应用')
  add.append(node('p','为不同的 Agent 分别创建凭据。退出浏览器不会撤销已签发的个人凭据。'))
  if (!access.length) add.append(node('p','暂无可用应用。请联系管理员为对应公司和应用开通 MCP。'))
  for (const grant of access) {
    add.append(controls(node('strong',scopeTitle(grant)),node('small','最长 '+grant.maxDays+' 天'),action('添加 Agent',()=>issueAgent(grant),'primary')))
  }
  const list=section('我的连接')
  list.append(controls(node('span','共 '+new Set(connections.map(c=>c.connectionId)).size+' 个连接'),action('刷新列表',()=>show('我的 MCP'))))
  const cards=node('div',undefined,'agent-grid')
  list.append(cards)
  if (!connections.length) list.append(node('p','还没有个人凭据。'))
  for (const c of connections) {
    const card=node('div',undefined,'agent-card')
    cards.append(card)
    card.append(node('h3',connectionTitle(c)))
    if (c.expiresSoon) card.append(node('strong','即将到期，请及时换发。','attention'))
    agentMetadata(card,c)
    const current=access.find(a=>a.employeeId===c.employeeId && a.application===c.application && a.environment===c.environment)
    const bar=controls()
    if (current && ['active','overlap'].includes(c.status)) {
      if (current.service===knowledgeService) {
        card.append(node('p','签发上限　'+(c.projectIds||[]).join('、')+' · '+(c.editionIds?.join('、')||'按版次许可筛选')),
          node('small','凭据有效期与连接可用状态分别核对。每次换发后需重新确认。'))
        bar.append(action('查看可用范围',()=>confirmKnowledge(c,true)),action('确认连接',()=>confirmKnowledge(c)),action('配置模板',()=>agentTemplate(panel('配置模板',connectionTitle(c)),c)))
      } else bar.append(action('配置与试连',()=>{
        const box=panel('配置与试连',connectionTitle(c))
        agentTemplate(box,c)
        probeForm(box,current,c)
      }))
      if (c.status==='active') bar.append(action('换发',()=>issueAgent(current,c)))
    }
    if (['active','overlap'].includes(c.status)) {
      if (!current) card.append(node('p','当前没有可用的应用授权，请核对任职、MCP 使用权和专业范围。','attention'))
      bar.append(revokeAgent(c))
    }
    card.append(bar)
  }
  list.append(revokeEverythingButton())
}

function manageAgents(version) {
  const apps=snapshot.applications||[], employees=(snapshot.employees||[]).filter(e=>e.userId!==me.id)
  const box=section('应用成员')
  box.append(node('p','开通后，员工可以为自己的 Agent 领取只读凭据。资料访问权限由角色与数据策略另行控制。'))
  if (!apps.length || !employees.length) {
    box.append(node('p','请先在本域登记员工、任职和应用准入。'))
    return
  }
  const output=node('div')
  const inputs=[
    choice('员工 · 公司 · 用户','employeeId',employees.map(e=>[e.id,[e.id,e.companyId,e.userId].join(' · ')+(e.leftTime?'（已离岗）':'')])),
    choice('应用 · 环境','application',apps.map(a=>[a.id,a.name+' · '+a.environment+' · '+a.id+(a.disabled?'（已停用）':'')]))
  ]
  let previewNumber=0
  const form=submitForm(box,inputs,'预览使用权与连接',async ({employeeId,application})=>{
    const current=++previewNumber
    output.replaceChildren()
    const entry={employeeId,application,environment:apps.find(a=>a.id===application).environment}
    const directory=await api('directory/agent_access:preview',entry)
    if (generation!==version || current!==previewNumber) return
    render(entry,directory)
  })
  form.onchange=()=>{ ++previewNumber; output.replaceChildren() }
  page.append(output)

  function render(entry,directory) {
    const current=directory.access?.[0]
    if (!current) throw Error('未取得有效的成员范围，请重新预览。')
    const request={...entry,revision:current.revision||0}
    const connections=directory.connections||[]
    const affected=new Set(connections.filter(c=>['active','overlap'].includes(c.status)).map(c=>c.connectionId)).size
    const label=scopeTitle(current)
    output.replaceChildren()
    const details=section((current.enabled?'已开通':'未开通')+' · '+label,output)
    details.append(node('p','当前有效连接 '+affected+' 个。更新或收回使用权会立即撤销该范围的全部连接和代次。重新开通后需重新领取。'))
    async function change(input,notice) {
      const next=await api('directory/agent_access:set',{...request,...input})
      if (generation!==version || !details.isConnected) return
      const fresh=input.connectionId?await api('directory/agent_access:preview',entry):next
      if (generation!==version || !details.isConnected) return
      render(entry,fresh)
      message(notice)
    }
    const employee=employees.find(e=>e.id===entry.employeeId)
    if (employee.userId!==me.id && !employee.leftTime && !apps.find(a=>a.id===entry.application).disabled) {
      submitForm(details,[field('凭据最长有效天数','maxDays','number',current.maxDays||30,{min:1,max:30,required:true})],
        current.enabled?'更新使用权':'开通 MCP',async ({maxDays})=>{
          await stepUp({operation:'set_agent_access',target:entry.employeeId,application:entry.application},
            '为 '+label+' 开通 MCP，凭据最多有效 '+maxDays+' 天。'+(affected?'本次更新将同时撤销已有的 '+affected+' 个连接。':''),
            proof=>change({enabled:true,maxDays:Number(maxDays),proof},'已更新使用权。请由员工本人领取凭据。'))
        })
    } else if (employee.userId===me.id) details.append(node('p','不能为自己开通使用权。'))
    if (current.enabled) details.append(action('收回使用权',async()=>{
      if (!confirm('确认收回 '+label+' 的使用权并撤销全部 '+affected+' 个有效连接？')) return
      await change({enabled:false},'已收回使用权，该范围内的全部凭据已失效。')
    },'warn'))
    const list=section('连接与代次',output)
    const deadline=field('仅显示此时间前到期的凭据','deadline','datetime-local')
    const rows=node('div')
    const {companyId,application}=current
    const canStop=me.isAdmin || delegations.some(d=>d.kind==='risk' && d.companyId===companyId && (!d.application || d.application===application))
    function filter() {
      const value=deadline.lastChild.value
      rows.replaceChildren()
      const filtered=connections.filter(c=>!value || new Date(c.expireTime)<=new Date(value))
      const ids=[...new Set(filtered.filter(c=>['active','overlap'].includes(c.status)).map(c=>c.connectionId))]
      if (canStop && ids.length) rows.append(
        action('批量停用筛选结果',()=>show('风险处置',{companyId,application,connectionIds:ids}),'warn'),
        node('p','将带入筛选出的 '+ids.length+' 个有效连接。停用会同时撤销这些连接在筛选范围外的代次。'))
      table(rows,['连接名称','连接编号','代次','到期时间','状态','操作'],filtered
        .map(c=>[c.name,c.connectionId,c.generation,dateText(c.expireTime),agentStatus[c.status]||c.status,
          ['active','overlap'].includes(c.status)?[action('撤销连接',async()=>{
            if (!confirm('确认停用「'+c.name+'」的全部代次？')) return
            await change({connectionId:c.connectionId},'已撤销该连接。')
          },'warn')]:[]]))
    }
    deadline.onchange=filter
    list.append(controls(deadline,action('重置筛选',()=>{deadline.lastChild.value='';filter()})),rows)
    filter()
  }
}
