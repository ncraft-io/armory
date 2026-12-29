'use strict'
const byId = id => document.getElementById(id)
const page = byId('page'), nav = byId('navigation'), account = byId('account')
let token = '', me, domain, snapshot, tab, generation = 0, delegations = []
const enc = encodeURIComponent
function node(tag, text, cls) {
  const el = document.createElement(tag)
  if (text !== undefined) el.textContent = text
  if (cls) el.className = cls
  return el
}
function message(text = '', error = false) {
  const el = byId('message')
  el.textContent = text
  el.className = error ? 'error' : ''
}
async function run(fn, button) {
  message()
  button.disabled = true
  const current=generation
  try { await fn() } catch (err) {
    if (err.name==='AbortError' || (current!==generation && !button.isConnected && err.status!==401)) return
    const dialog=page.querySelector('dialog')
    if (!dialog) message(err.message,true)
    else {
      let notice=dialog.querySelector('.dialog-error')
      if (!notice) {
        notice=node('p','','form-error dialog-error')
        notice.setAttribute('role','alert')
        dialog.append(notice)
      }
      notice.textContent=err.message
      notice.scrollIntoView({block:'nearest'})
    }
  }
  finally { button.disabled = false }
}
function action(label, fn, cls) {
  const b = node('button', label, cls)
  b.type = 'button'
  b.onclick = () => run(fn, b)
  return b
}
function section(title, parent = page) {
  const box = node('section')
  if (title) box.append(node('h2', title))
  parent.append(box)
  return box
}
async function api(path, data, method = data === undefined ? 'GET' : 'POST', bearer = token) {
  const headers = {}
  if (bearer) headers.Authorization = 'Bearer ' + bearer
  const signal = identity.signal
  if (data !== undefined) headers['Content-Type'] = 'application/json'
  const res = await fetch('/armory/auth/v1/' + path, {signal,method, headers, body: JSON.stringify(data), redirect:'error', credentials:'omit'})
  const result = (await res.json().catch(() => null)) ?? {}
  signal.throwIfAborted()
  if (!res.ok) {
    if (path!=='agents:probe' && res.status===401 && applicationSession?.token===bearer && !path.endsWith(':switch_company')) {
      applicationSession=undefined
      if (me) await show('员工工作台')
    }
    if (path!=='agents:probe' && res.status === 401 && token && bearer===token && !['directory/applications:enter','authentication:verify_step_up'].includes(path)) login()
    const description = {400:'请核对必填项、所属范围与版本。',401:'身份验证失败或会话已过期',403:'当前身份没有此项权限',404:'未找到当前范围内的记录',409:'记录状态或版本已变化，请重新读取',428:'请重新进行追加验证',429:'请求过于频繁，请稍后重试',503:'认证或授权服务暂不可用'}
    throw Object.assign(Error(description[res.status] || '请核对输入和权限'),{status:res.status})
  }
  const dataBody = result.data ?? result
  if (Array.isArray(dataBody)) {
    const link = res.headers.get('Link')?.match(/<([^>]+)>/)
    const next = link && new URL(link[1],location.origin).searchParams.get('next-page-token')
    return {[path.split('?')[0]]:dataBody, nextPageToken:result.nextPageToken || next}
  }
  return dataBody
}
const labels = {
  device:'设备名称', title:'工作项标题', itemId:'工作项编号', conclusion:'提交结论', id:'稳定 ID', name:'名称', domain:'身份域', user:'登录标识', type:'登录类型', password:'密码', otp:'动态验证码',
  nickName:'姓名', phoneNumber:'手机', emailAddress:'邮箱', description:'个人简介',
  oldPassword:'当前密码', newPassword:'新密码', resetPassword:'设置个人密码', passcode:'动态验证码',
  kind:'类别', companyId:'公司 ID', parentId:'上级 ID', departmentId:'部门 ID', positionId:'岗位 ID',
  userId:'用户 ID', externalCode:'外部员工编号', employeeId:'员工 ID', assignmentId:'任职 ID',
  sortOrder:'排序', isPrimary:'主岗', duties:'职责', startTime:'起始时间', endTime:'终止时间', disabled:'停用',
  allowEmail:'允许已验证邮箱登录', allowPhone:'允许已验证手机登录', ownerId:'负责人用户 ID',
  application:'应用 ID', environment:'环境', audience:'受众', service:'目标服务全名', subjectType:'主体类型',
  subjectId:'主体 ID', roleIds:'可分配角色 ID（逗号分隔）', roleId:'角色 ID', resource:'资源 ID', delegationId:'委派 ID',
  objectType:'对象', fieldKey:'字段键', valueType:'值类型', multi:'多值', allowedValues:'取值范围（逗号分隔）',
  department:'主管部门', includeDescendants:'包含下级部门', reason:'办理原因', authority:'权威来源', revision:'版本', missing:'缺失处理'
}
const selectOptions = {
  type:{'':'自动识别',name:'登录名',id:'用户 ID',email:'邮箱',phone:'手机'},
  unit:{company:'公司',department:'部门'}, kind:{organization:'组织维护',application:'应用授权',simulate:'权限试算',audit_read:'审计查询',audit_export:'审计导出',audit_purge:'审计清理',risk:'风险处置'},
  subjectType:{company:'公司',department:'部门',user:'个人',group:'用户组'}, grant:{user:'个人',employee:'员工',group:'用户组',department:'部门',position:'岗位',company:'公司'},
  valueType:{string:'文本',integer:'整数',number:'数字',boolean:'布尔',timestamp:'时间',enum:'枚举'},
  missing:{deny:'拒绝'}, bool:{false:'否',true:'是'}
}
function form(parent, spec, initial, submit, fn) {
  const f = node('form'), fields = []
  for (const entry of spec.split(' ')) {
    const [key, type] = entry.split('/')
    const label = node('label', labels[key]), opts = selectOptions[type]
    const el = node(opts ? 'select' : 'input')
    if (opts) for (const [value, text] of Object.entries(opts)) el.add(new Option(text, value))
    else el.type = ({time:'datetime-local',number:'number',password:'password',email:'email'})[type] || 'text'
    el.name = key
    if (initial[key] != null) {
      let value = initial[key]
      if (type === 'time') {
        const date = new Date(value)
        value = new Date(date - date.getTimezoneOffset() * 60000).toISOString().slice(0, 19)
        el.step = '1'
      }
      el.value = value
    }
    if (key==='id' && initial.id) el.readOnly=true
    if (type==='password') {el.required=true;el.autocomplete=key==='newPassword' || key==='resetPassword'?'new-password':'current-password'}
    label.append(el)
    f.append(label)
    fields.push([key, el, type])
  }
  const b = node('button', submit, 'primary')
  f.append(b)
  f.onsubmit = event => {
    event.preventDefault()
    run(() => {
      const obj = {}
      for (const [k, el, type] of fields) {
        if (el.disabled) continue
        const v = el.value
        if (type==='password') el.value=''
        if (!v) continue
        obj[k] = type === 'bool' ? v === 'true' : type === 'time' ? new Date(v).toISOString()
          : type === 'number' ? Number(v) : type === 'list' ? v.split(',').map(x => x.trim()).filter(Boolean) : v
      }
      return fn(obj)
    }, b)
  }
  parent.append(f)
  return f
}
function table(box, headers, rows) {
  if (!rows.length) { box.append(node('p', '暂无记录')); return }
  const t = node('table'), h = t.createTHead().insertRow(), body = t.createTBody()
  for (const name of headers) h.append(node('th', name))
  for (const row of rows) {
    const tr = body.insertRow()
    for (const item of row) {
      const td = tr.insertCell()
      if (Array.isArray(item)) td.append(...item)
      else td.textContent = item===undefined || item===null || item==='' ? '—' : item
    }
  }
  box.append(t)
}
const channel = typeof BroadcastChannel === 'function' ? new BroadcastChannel('armory-identity') : null
let identity = new AbortController(), applicationSession
function clearIdentity() {
  closePanel()
  identity.abort()
  identity = new AbortController()
  ++generation
  applicationSession = me = domain = snapshot = undefined
  delegations=[]
  deviceProof=undefined
  token = ''
  page.replaceChildren(); nav.replaceChildren(); account.replaceChildren()
  message()
}
if (channel) channel.onmessage = () => {
  login()
  message('其他标签页已切换身份或退出，请重新登录。')
}
window.addEventListener('pagehide', clearIdentity)
window.addEventListener('pageshow', event => { if (event.persisted) login() })
function notifyLogout() {
  channel?.postMessage('logout')
  login()
}
const flowAPI = (operation, data) => api('authentication:' + operation, data, 'POST', '')
function login() {
  clearIdentity()
  const box = section('')
  box.className = 'signin'
  box.append(node('h1','登录 Armory'),node('p','输入所属身份域和账号，按提示完成验证。'))
  form(box,'domain user type/type password/password device',{device:'浏览器'},'登录',async ({password,...input}) => {
    await authenticate(box,input,password,async result=>{
      if (!result.token) { login(); message('密码已重设，请重新登录。'); return }
      clearIdentity()
      token = result.token
      deviceProof = result.deviceToken
      channel?.postMessage('login')
      await start(result.user)
    },login)
  })
  box.append(action('找回账号',()=>accountRecovery(box)))
}
async function closeApplication() {
  if (!applicationSession) return
  const sessionId = applicationSession.session.sessionId
  applicationSession = undefined
  try { await api('me/sessions:revoke',{sessionId}) }
  catch (err) { if (err.status!==403) throw err }
}
async function devices(version) {
  const data = await api('me/sessions')
  if (version !== generation) return
  const box = section('登录设备')
  const date = value => new Date(value).toLocaleString('zh-CN',{hour12:false})
  table(box,['设备','范围','验证方式','认证时间','建立时间','最近使用','到期时间','操作'],(data.sessions||[]).map(s=>[
    (s.device||'未命名')+(s.current?' · 当前':''),s.application?[s.companyId,s.application,s.environment].join(' / '):'个人',
    strengthName(s.strength),date(s.authenticationTime),date(s.createTime),date(s.lastUseTime),date(s.expireTime),
    [action('退出设备',async()=>{
      await api('me/sessions:revoke',{sessionId:s.sessionId})
      if (s.current) { notifyLogout(); return }
      if (s.sessionId===applicationSession?.session.sessionId) applicationSession=undefined
      await show('登录设备')
    })]
  ]))
  const bar = node('div',undefined,'bar')
  bar.append(action('刷新当前会话',async()=>{
    const result=await api('sessions:refresh',undefined,'POST')
    token=result.token
    await show('登录设备')
    message('当前会话已刷新，旧凭据已失效。')
  }),action('退出所有设备',async()=>{
    if (!confirm('终止本人所有设备和应用会话？已独立签发的 Agent 凭据将继续有效。')) return
    await api('me/sessions:revoke',{all:true})
    notifyLogout()
  },'warn'))
  box.append(bar, revokeEverythingButton())
}
async function workbench(version) {
  const data=await api('me/directory')
  if (version!==generation) return
  const chooser=section('选择公司与应用')
  const choices=node('div',undefined,'bar')
  chooser.append(choices)
  const current=applicationSession?.session
  for (const admission of data.admissions||[]) {
    const employee=data.employees.find(e=>e.companyId===admission.companyId)
    const app=data.applications.find(a=>a.id===admission.application)
    if (!employee || !app) continue
    const company=data.units.find(u=>u.id===employee.companyId)
    const same=app.id===current?.application
    const selected=same && current.companyId===employee.companyId
    const entry={employeeId:employee.id,application:app.id,environment:app.environment}
    const control=action([company?.name||employee.companyId,app.name,app.environment].join(' · '),async()=>{
      if (selected) return
      const container=section('验证应用身份')
      page.replaceChildren(container)
      try {
        if (same) applicationSession=await api('sessions:switch_company',entry,'POST',applicationSession.token)
        else {
          await closeApplication()
          applicationSession=await api('directory/applications:enter',entry)
        }
        return show('员工工作台')
      } catch (err) {
        if (![401,403].includes(err.status)||!me) throw err
        container.append(node('p','请为所选公司与应用重新验证。'))
        async function verifyApplication(password,method) {
          await authenticate(container,{domain:me.domain,user:me.id,type:'id',device:'浏览器',purpose:'login',...entry,method},password,async result=>{
            await closeApplication()
            applicationSession=result
            await show('员工工作台')
          },()=>show('员工工作台'))
        }
        form(container,'password/password',{},'开始验证',fields=>verifyApplication(fields.password))
        container.append(controls(action('按应用策略使用短信',()=>verifyApplication(undefined,'sms')),action('返回',()=>show('员工工作台'))))
      }
    },selected?'primary':'')
    control.disabled=selected
    choices.append(control)
  }
  if (!choices.children.length) chooser.append(node('p','当前没有可进入的应用。'))
  if (!current) return
  const selected=data.applications?.find(app=>app.id===current.application)
  chooser.append(node('p','员工 '+current.employeeId+'　公司 '+current.companyId+'　'+current.environment))
  if (selected?.service===knowledgeService) return knowledgeDesk(version)
  if (selected?.service!=='armory.auth.v1.Authing') {
    chooser.append(node('p','已确认应用准入。请在对应业务应用中办理任务。'))
    return
  }
  const access = {}
  const session=applicationSession.token
  await Promise.all(['open','get','claim','release','submit'].map(async op=>{
    const result=await api('access:check?resource=system%3Aworkbench&action='+op,undefined,'POST',session)
    access[op]=!!result.allowed
  }))
  if (version!==generation || applicationSession?.token!==session) return
  if (!access.get && !access.open) {
    chooser.append(node('p','当前员工未获查询或发放工作项的权限。'))
    return
  }
  const box=section('工作项')
  const send=(op,input)=>api('work_items:'+op,input,'POST',session)
  function render(item) {
    box.replaceChildren(node('h2',item.title),node('p','编号 '+item.id+'　修订 '+item.revision+'　'+({open:'待领取',claimed:'已领取',submitted:'已提交'})[item.state]))
    const input={itemId:item.id,revision:item.revision}
    if (item.state==='open' && access.claim) box.append(action('领取',async()=>render(await send('claim',input)),'primary'))
    if (item.state==='claimed') {
      box.append(node('p','领取人 '+item.employeeId))
      if (item.employeeId===current.employeeId && access.submit) form(box,'conclusion',{},'提交并署名',async fields=>render(await send('submit',{...input,...fields})))
      if (access.release) box.append(action('交回工作项',async()=>render(await send('release',input))))
    }
    if (item.state==='submitted') box.append(node('p',item.conclusion),node('p','署名 '+item.signature+'　员工 '+item.employeeId))
    if (access.get) box.append(action('重新读取',async()=>render(await send('get',{itemId:item.id}))))
  }
  if (access.get) form(box,'itemId',{},'查找工作项',async fields=>render(await send('get',fields)))
  if (access.open) form(section('发放工作项'),'itemId title',{},'发放',async fields=>render(await send('open',fields)))
}
function start(user) {
  me = user; domain = me.domain || ''
  account.replaceChildren(node('span',(me.nickName || me.name) + ' · ' + domain),action('退出',async () => {
    try { try { await closeApplication() } finally { await api('users:logout',undefined,'POST') } } finally { notifyLogout() }
  }))
  return show('个人中心')
}
async function show(name,initial) {
  closePanel()
  message()
  const version = ++generation
  tab = name
  nav.replaceChildren(); page.replaceChildren(node('h1',name))
  try {
    await renderPage(name,version,initial)
  } catch(err) {
    if (version===generation && err.name!=='AbortError') {
      page.append(node('p',err.message,'form-error'),action('重新加载页面',()=>show(name,initial)))
    }
    throw err
  }
}
async function renderPage(name,version,initial) {
  if (name==='个人中心') {
    const data=await api('me/directory')
    if (version!==generation) return
    delegations=(data.delegations||[]).filter(d=>!d.disabled)
    personal(data)
  }
  const links=consolePages()
  for (const item of links) {
    const link=action(item,()=>show(item),name===item?'active':'')
    if (name===item) link.setAttribute('aria-current','page')
    nav.append(link)
  }
  if (!links.includes(name)) return show('个人中心')
  if (name==='个人中心') return
  if (name==='我的 MCP') return myAgents(version)
  if (name==='登录设备') return devices(version)
  if (name==='员工工作台') return workbench(version)
  if (name==='安全通知') return securityInbox(version)
  if (name==='安全设置') return securitySettings()
  if (name==='权限试算') return simulateAccess()
  if (name==='安全审计') return auditConsole()
  if (name==='风险处置') return riskConsole(initial)
  if (me.isAdmin) {
    const bar=controls(), input=node('input')
    input.value=domain
    input.setAttribute('aria-label','管理身份域')
    bar.append('管理身份域',input,action('切换',()=>{domain=input.value.trim();return show(name)}))
    page.append(bar)
  } else {
    domain=me.domain
    page.append(node('p','当前身份域 '+domain+' · 仅显示受委派范围'))
  }
  const data=me.isAdmin?await api('directory?domain='+enc(domain)):await api('directory:managed',{domain})
  if (version!==generation) return
  snapshot=data
  if (name==='账号与导入') return users(version)
  if (name==='授权范围') return grants()
  if ((name==='MCP 授权' || name==='数据策略') && domain!==(me.domain||'')) {
    message('此操作只适用于本人所属身份域。请切换管理身份域后重试。',true)
    return
  }
  if (name==='MCP 授权') return manageAgents(version)
  if (name==='数据策略') return dataPolicies(version)
  if (name==='角色与策略') return catalog(version)
  if (name==='组织与任职') organization()
  else editor(['applications','admissions','attributes'])
}
function consolePages() {
  const entries=['个人中心','员工工作台','我的 MCP','登录设备','安全设置','安全通知']
  const can=kind=>delegations.some(d=>d.kind===kind)
  if (me.isAdmin || can('organization')) entries.push('组织与任职')
  if (me.isAdmin) entries.push('账号与导入','应用与准入','角色与策略')
  if (me.isAdmin || can('application')) entries.push('授权范围')
  if (me.isAdmin || can('application')) entries.push('MCP 授权')
  if (me.isAdmin) entries.push('数据策略')
  if (can('simulate')) entries.push('权限试算')
  if (can('audit_read') || can('audit_purge')) entries.push('安全审计')
  if (me.isAdmin || can('risk')) entries.push('风险处置')
  return entries
}
function personal(data) {
  const box = section('个人资料')
  const verified = (v,ok) => !v ? '未填写' : ok ? '已验证' : '待验证'
  box.append(node('p','用户 ID '+me.id+'　邮箱'+verified(me.emailAddress,me.emailVerified)+'　手机'+verified(me.phoneNumber,me.phoneVerified)))
  const profile=form(box,'nickName emailAddress/email phoneNumber description',me,'保存资料',async fields=>{
    await api((me.domain?'domains/'+enc(me.domain)+'/':'')+'users/'+enc(me.id),fields,'PUT')
    await start(await api('me')); message('资料已保存。变更的联系方式需重新核实。')
  })
  if (me.phoneVerified) {
    profile.elements.phoneNumber.readOnly=true
    box.append(node('p','手机号已验证。如需更换，请前往「安全设置」核实新号码。'))
  }
  const jobs = section('我的任职与应用')
  const lookup = (key,id) => data[key]?.find(o=>o.id===id)?.name || id
  table(jobs,['公司','部门','岗位','职责','员工 ID'],(data.assignments||[]).map(j=>[
    lookup('units',j.companyId),lookup('units',j.departmentId),lookup('positions',j.positionId)+(j.isPrimary?' · 主岗':' · 兼岗'),j.duties,j.employeeId]))
  for (const a of data.admissions||[]) jobs.append(node('p',lookup('units',a.companyId)+'　'+lookup('applications',a.application)+' · '+a.environment))
  const changes = section('更改密码')
  form(changes,'oldPassword/password newPassword/password',{},'改密并退出',async fields=>{
    await authenticate(changes,{domain:me.domain,user:me.id,type:'id',purpose:'sensitive'},fields.oldPassword,()=>{
      notifyLogout();message('密码已更新，请重新登录。')
    },()=>show('个人中心'),fields.newPassword)
  })
}
const schemas = {
  domains:['身份域','id name allowEmail/bool allowPhone/bool disabled/bool'],
  units:['组织节点','id name kind/unit companyId parentId sortOrder/number disabled/bool'],
  employees:['员工','id companyId userId externalCode'],
  positions:['岗位','id name companyId departmentId disabled/bool'],
  assignments:['任职','id companyId employeeId departmentId positionId isPrimary/bool duties startTime/time endTime/time'],
  applications:['应用部署','id name ownerId environment service audience disabled/bool'],
  admissions:['准入规则','id companyId application environment subjectType/subjectType subjectId startTime/time endTime/time disabled/bool'],
  delegations:['管理委派','id kind/kind employeeId companyId departmentId includeDescendants/bool application environment roleIds/list startTime/time endTime/time disabled/bool'],
  attributes:['受控属性','id application environment objectType fieldKey valueType/valueType multi/bool allowedValues/list authority revision/number missing/missing']
}
function editor(keys,parent=page) {
  const bar = node('div',undefined,'bar'), body = node('div')
  parent.append(bar,body)
  function edit(key,row={}) {
    const [title,spec] = schemas[key]
    bar.replaceChildren(...keys.map(k=>action(schemas[k][0],()=>edit(k),key===k?'primary':'')))
    body.replaceChildren()
    const box = section((row.id?'编辑':'登记')+title,body)
    if (key==='domains') box.append(node('p','登记后本域启用企业准入检查。请先准备资源与授权迁移方案。'))
    const fieldsForm=form(box,spec,key==='domains'?{id:domain,...row}:row,'保存',async data=>{
      if (key==='domains') {
        if (!confirm('确认保存身份域配置并启用企业准入检查？')) return
      } else data.domain=domain
      if (row.id && key==='units' && me.isAdmin && (row.parentId!==data.parentId || !!row.disabled!==!!data.disabled)) {
        return previewUnitChange(data)
      }
      if (key==='applications' && data.disabled && !row.disabled && !confirm('确认停用应用 '+data.id+'？该部署的应用会话和个人连接将停止使用。')) return
      await api('directory/'+key+':save',data)
      if(key==='domains') domain=data.id
      await show(tab); message(title+'已保存')
    })
    configureDirectoryEditor(fieldsForm,key,row,box)
    if (row.id) box.append(action('取消编辑',()=>edit(key)))
    const fields=spec.split(' ').slice(0,5).map(x=>x.split('/')[0])
    table(section(title+'列表',body),[...fields.map(k=>labels[k]),'状态','操作'],(snapshot[key]||[]).map(o=>{
      const actions=[action('编辑',()=>edit(key,o))]
      if (key==='employees' && !o.leftTime && (me.isAdmin || delegations.some(d=>d.kind==='organization' && d.companyId===o.companyId && !d.departmentId))) actions.push(action('离岗',()=>leaveEmployee(o),'warn'))
      if (me.isAdmin && !o.disabled && key==='units') actions.push(action('排序',()=>organizationChange('reorder',o)))
      if (me.isAdmin && !o.disabled && key==='units' && o.kind==='department') actions.push(action('合并',()=>organizationChange('merge',o)))
      if (me.isAdmin && key==='assignments' && (!o.endTime || Date.parse(o.endTime)>Date.now())) actions.push(action('调任',()=>organizationChange('transfer',o)))
      return [...fields.map(k=>o[k]),o.leftTime?'已离岗':o.disabled?'停用':'已登记',o.leftTime?[]:actions]
    }))
  }
  edit(keys[0])
  return edit
}
function organization() {
  const cols = node('div',undefined,'columns');page.append(cols)
  const tree=section('组织树',cols),right=node('div');cols.append(right)
  const companyScope=me.isAdmin || delegations.some(d=>d.kind==='organization' && !d.departmentId)
  const keys=companyScope?['units','employees','positions','assignments']:['assignments']
  if (me.isAdmin) keys.unshift('domains')
  if (me.isAdmin && snapshot.domains?.length) keys.push(keys.shift())
  const edit=editor(keys,right)
  function branch(parent,root) {
    const list=node('ul')
    for (const u of snapshot.units||[]) if ((u.parentId||'')===parent) {
      const li=node('li')
      const label=u.name+' · '+u.id+(u.disabled?'（停用）':'')
      li.append(companyScope?action(label,()=>edit('units',u)):node('span',label))
      branch(u.id,li);list.append(li)
    }
    if (list.children.length) root.append(list)
  }
  branch('',tree)
  for (const unit of snapshot.units||[]) if (unit.parentId && !snapshot.units.some(parent=>parent.id===unit.parentId)) {
    tree.append(companyScope?action(unit.name+' · '+unit.id,()=>edit('units',unit)):node('span',unit.name+' · '+unit.id))
    branch(unit.id,tree)
  }
  if (me.isAdmin) organizationTools(tree)
  if (!companyScope) tree.append(node('p','本部门可管理现有员工的任职，含授权范围内的兼岗。'))
  if (!snapshot.units?.length) tree.append(node('p','先登记身份域，再创建公司和下属部门。'))
}
function grants() {
  const result=node('div')
  const box=section('变更前范围预览')
  if (!me.isAdmin) box.hidden=true
  form(box,'companyId departmentId employeeId application environment',{},'查询当前范围',async data=>{
    const r=await api('directory/scope:preview',{domain,...data})
    result.replaceChildren(scopeImpact(r))
  })
  box.append(result)
  const bindForm=form(section('分配角色'),'subjectType/grant subjectId companyId employeeId assignmentId application environment resource roleId delegationId includeDescendants/bool startTime/time endTime/time reason',{},'创建绑定',async data=>{
    const version=generation, binding={domain,...data}
    const grant=async proof=>{
      await api('bindings',{...binding,proof})
      if (generation===version) message('已创建绑定')
    }
    try { await grant() }
    catch(err) {
      if (err.status!==428) throw err
      if (generation!==version) return
      const target=[data.roleId,data.subjectType,data.subjectId,data.companyId,data.resource].join('@')
      await stepUp({operation:'grant_role',application:data.application,target},
        '在 '+data.companyId+' 为 '+data.subjectId+' 分配角色 '+data.roleId+'，资源为 '+data.resource+'。',grant)
    }
  })
  configureBinding(bindForm)
  if (me.isAdmin) editor(['delegations'])
}
async function users(version) {
  const box=section('按批导入')
  box.append(node('p','每行一人，从表格粘贴制表符分隔的登录名、初始密码、姓名、邮箱、手机、公司 ID、外部员工编号。每批最多 100 人。'))
  const area=node('textarea'),result=node('div'),bar=node('div',undefined,'bar')
  area.setAttribute('aria-label','导入数据')
  let batch
  area.oninput=()=>{batch=null;submit.disabled=true;result.replaceChildren()}
  function report(r) {
    result.replaceChildren()
    if(r.conflicts?.length) table(result,['行','字段','问题'],r.conflicts.map(c=>[c.row,labels[c.field]||c.field,c.reason]))
    else result.append(node('p',r.batchId?'已提交批次 '+r.batchId:'预检通过，共 '+r.count+' 人'))
  }
  const submit=action('提交本批',async()=>{
    if (!batch) return
    const r=await api('directory/users:import',batch)
    if(r.batchId){area.value='';batch=null;await show(tab);message('已提交批次 '+r.batchId+'，激活通知已入队。')}
    else report(r)
  },'primary')
  submit.disabled=true
  bar.append(action('预检',async()=>{
    const rows=area.value.split(/\r?\n/).filter(Boolean).map(line=>{
      const [name,password,nickName,emailAddress,phoneNumber,companyId,externalCode]=line.split('\t')
      return {user:{name,password,nickName,emailAddress,phoneNumber},companyId,externalCode}
    })
    const original=area.value
    const r=await api('directory/users:preview',{domain,rows})
    if (original!==area.value) return
    report(r)
    if(!r.conflicts?.length){batch={domain,rows};submit.disabled=false}
  }),submit)
  box.append(area,bar,result)
  const list=section('账号状态')
  async function load(cursor=''){
    const res=await api('users?domain='+enc(domain)+'&page_size=50&page_token='+enc(cursor))
    if (generation!==version) return
    list.replaceChildren(node('h2','账号状态'))
    table(list,['登录名','用户 ID','姓名','状态','操作'],(res.users||[]).map(u=>{
      const change=async(disabled,locked)=>{
        await api('users/'+enc(u.id)+'/status?disabled='+!!disabled+'&locked='+!!locked,undefined,'PUT')
        await load(cursor)
      }
      return [u.name,u.id,u.nickName,u.disabled?'停用':u.locked?'锁定':u.active?'已激活':'待激活',u.isAdmin?[]:[
        action(u.disabled?'启用':'停用',()=>change(!u.disabled,u.locked)),
        action(u.locked?'解锁':'锁定',()=>change(u.disabled,!u.locked)),
        ...(u.domain===me.domain && u.active && !u.disabled && !u.locked ? [action('人工核验',()=>approveRecovery(u))] : []),
        action('归档',async()=>{if(confirm('归档 '+u.name+' 并终止所有公司任职？')){await api('users/'+enc(u.id),undefined,'DELETE');await load()}},'warn')]]
    }))
    if(cursor) list.append(action('首页',()=>load()))
    if(res.nextPageToken) list.append(action('下一页',()=>load(res.nextPageToken)))
  }
  await load()
}
login()
