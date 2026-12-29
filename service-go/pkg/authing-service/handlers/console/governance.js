'use strict'

function scopeImpact(data={}) {
  const out=node('dl',undefined,'metadata')
  for (const [key,label] of Object.entries({employeeIds:'员工',assignmentIds:'任职',applications:'应用',
    roleIds:'角色',connectionIds:'连接',workItemIds:'待交接工作项'})) {
    const values=data[key]||[]
    out.append(node('dt',label+' · '+values.length),node('dd',values.join('、')||'无'))
  }
  return out
}

function suggest(input,options) {
  if (!input || input.tagName!=='INPUT') return
  const list=node('datalist')
  list.id='choices-'+crypto.randomUUID()
  for (const [id,name] of options) list.append(new Option(name||id,id))
  input.setAttribute('list',list.id)
  input.parentNode.append(list)
}

function deploymentPicker(fields) {
  if (!fields.application || !fields.environment) return
  const apps=snapshot.applications||[]
  suggest(fields.application,apps.map(a=>[a.id,a.name+' · '+a.environment]))
  fields.application.addEventListener('change',()=>{
    fields.environment.value=apps.find(a=>a.id===fields.application.value)?.environment||''
  })
}

function scopeHints(form) {
  const fields=form.elements
  for (const [key,rows] of [
    ['companyId',(snapshot.units||[]).filter(u=>u.kind==='company')],
    ['parentId',snapshot.units],['departmentId',(snapshot.units||[]).filter(u=>u.kind==='department')],
    ['employeeId',snapshot.employees],['positionId',snapshot.positions],['assignmentId',snapshot.assignments]
  ]) suggest(fields[key],(rows||[]).map(item=>[item.id,item.name||item.userId||item.employeeId]))
  deploymentPicker(fields)
}

function configureDirectoryEditor(form,key,row,box) {
  const inputs=form.elements
  scopeHints(form)
  if (key==='applications' && row.id) {
    for (const key of ['environment','audience','service']) inputs[key].readOnly=true
    box.append(node('p','目标服务、环境和受众固定。变更这些设置时请另行登记部署。'))
  }
  if (key==='attributes') {
    inputs.revision.min=1
    inputs.revision.value=Number(row.revision||0)+1
    box.append(node('p','发布新版本时，需保留属性的对象、类型与字段键。'))
  }
  if (key==='delegations') {
    box.append(node('p','审计查询、导出、清理与权限试算分别委派。应用管理员只能在获准角色上限内分配权限。'))
    const adjust=()=>{
      const kind=inputs.kind.value
      const department=['organization','application'].includes(kind)
      const applicable={
        departmentId:department,includeDescendants:department&&!!inputs.departmentId.value,
        roleIds:kind==='application',application:kind!=='organization',environment:kind!=='organization'
      }
      for (const [name,use] of Object.entries(applicable)) {
        const input=inputs[name]
        input.disabled=!use
        input.parentElement.hidden=!use
      }
      for (const name of ['id','employeeId','companyId','roleIds']) inputs[name].required=true
      inputs.application.required=['application','simulate'].includes(kind)
    }
    form.addEventListener('input',adjust)
    adjust()
  }
  if (key==='units' && !me.isAdmin) {
    inputs.kind.value='department'
    inputs.kind.querySelector('option[value=company]').disabled=true
  }
}

function configureBinding(form) {
  scopeHints(form)
  const fields=form.elements
  const options=delegations.filter(d=>d.kind==='application')
  suggest(fields.delegationId,options.map(d=>[d.id,[d.companyId,d.application,...(d.roleIds||[])].join(' · ')]))
  const syncScope=()=>{
    const selected=options.find(d=>d.id===fields.delegationId.value)
    if (!selected) return
    for (const key of ['companyId','application','environment']) fields[key].value=selected[key]
    fields.roleId.placeholder=(selected.roleIds||[]).join('、')
  }
  if (!me.isAdmin) {
    fields.delegationId.required=true
    fields.delegationId.value=options[0]?.id||''
    syncScope()
    table(form.parentElement,['委派 ID','公司','部门','应用','环境','可分配角色'],options.map(d=>[
      d.id,d.companyId,d.departmentId,d.application,d.environment,d.roleIds?.join('、')
    ]))
  }
  fields.delegationId.onchange=syncScope
  const adjust=()=>{
    for (const name of ['employeeId','assignmentId','includeDescendants']) {
      const enabled=name==='includeDescendants'?fields.subjectType.value==='department':fields.subjectType.value==='user'
      fields[name].disabled=!enabled
      fields[name].parentElement.hidden=!enabled
    }
  }
  fields.subjectType.onchange=adjust
  adjust()
}

async function previewUnitChange(input) {
  const version=generation
  const companyId=input.companyId||input.id
  const result=await api('directory/scope:preview',{domain,companyId,departmentId:input.kind==='department'?input.id:undefined})
  if (version!==generation) return
  const box=panel('确认组织调整','请核对当前范围。变更后将按新的组织关系重新判定权限。')
  box.append(scopeImpact(result),action('确认保存',async()=>{
    await api('directory/units:save',input)
    if (version===generation) await show(tab)
  },'warn'))
}

async function leaveEmployee(employee) {
  const version=generation
  const impact=me.isAdmin?await api('directory/scope:preview',{domain,companyId:employee.companyId,employeeId:employee.id}):null
  if (version!==generation) return
  const box=panel('确认离岗','终止 '+employee.id+' 在 '+employee.companyId+' 的任职、应用会话和连接。历史署名保留，待办由原应用办理交接。')
  if (impact) box.append(scopeImpact(impact))
  box.append(action('确认离岗',async()=>{
    await api('directory/employees:leave',{employeeId:employee.id})
    if (version!==generation) return
    await show(tab)
    message('已离岗，交接通知已入队。')
  },'warn'))
}

function organizationChange(kind,row) {
  const label={merge:'合并部门',transfer:'调任',reorder:'调整排序'}[kind]
  const version=generation
  const box=panel(label,'公司 '+row.companyId+' · '+(row.name||row.employeeId)+' · '+row.id)
  const fields=[]
  if (kind==='reorder') fields.push(field('排序','sortOrder','number',row.sortOrder??0,{required:true}))
  else {
    const targets=kind==='merge'?(snapshot.units||[]).filter(u=>u.kind==='department' && u.id!==row.id)
      :(snapshot.positions||[]).filter(p=>p.id!==row.positionId)
    const available=targets.filter(t=>!t.disabled && (kind==='transfer'||t.companyId===row.companyId))
    if (!available.length) {
      box.append(node('p',kind==='merge'?'本公司没有其他可用部门。':'请先登记另一个有效岗位。'))
      return
    }
    fields.push(choice(kind==='merge'?'并入部门':'调入岗位','targetId',available.map(o=>[o.id,[o.companyId,o.name,o.id].join(' · ')])))
  }
  fields.push(field('办理原因','reason','text','',{required:true,maxLength:160}))
  submitForm(box,fields,'预览影响',async values=>{
    const input={domain,companyId:row.companyId,kind,reason:values.reason.trim(),
      targetId:kind==='reorder'?row.id:values.targetId}
    if (kind==='reorder') input.sortOrder=Number(values.sortOrder)
    if (kind==='merge') input.departmentId=row.id
    if (kind==='transfer') input.assignmentId=row.id
    const preview=await api('directory:preview_change',input)
    if (version!==generation || !box.isConnected) return
    if (!preview.version) throw Error('未取得有效预览，请重新核对。')
    const confirmBox=panel(label+' · 影响预览',row.id+' → '+(input.sortOrder??input.targetId)+'　'+input.reason)
    const destination=kind==='transfer' && snapshot.positions?.find(p=>p.id===input.targetId)?.companyId
    const cross=destination && destination!==row.companyId
    if (cross) confirmBox.append(node('p','调往 '+destination+' 将同时办理 '+row.companyId+' 离岗，原公司的授权和连接不保留，原任务需要交接。','attention'))
    confirmBox.append(scopeImpact(preview.impact),action(cross?'确认离岗并跨公司调任':'确认'+label,async()=>{
      const result=await api('directory:apply_change',{...input,version:preview.version})
      if (version!==generation) return
      await show(tab)
      message('变更已生效，变更编号 '+result.changeId)
    },'primary'))
  })
}

function organizationTools(tree) {
  tree.append(action('查看历史',()=>{
    const box=panel('组织历史','按本机时间选择要回查的时刻。历史快照仅供核对。')
    box.classList.add('wide')
    const output=node('div')
    const when=field('历史时刻','at','datetime-local','',{required:true,step:1})
    submitForm(box,[when],'查看快照',async values=>{
      output.replaceChildren()
      const at=new Date(values.at).toISOString()
      const history=await api('directory:history',{domain,at})
      if (!box.isConnected || when.lastChild.value!==values.at) return
      output.append(node('h3',dateText(at)))
      table(output,['组织','公司','上级','排序','状态'],(history.units||[]).map(u=>[u.name+' · '+u.id,u.companyId,u.parentId,u.sortOrder||0,u.disabled?'停用':'在用']))
      output.append(node('h3','任职记录'))
      table(output,['员工','部门','岗位','开始','终止'],(history.assignments||[]).map(a=>[a.employeeId,a.departmentId,a.positionId,dateText(a.startTime),dateText(a.endTime)]))
    })
    when.lastChild.oninput=()=>output.replaceChildren()
    box.append(output)
  }))
}

function simulateAccess() {
  const grants=delegations.filter(d=>d.kind==='simulate')
  const box=section('试算员工的动作权限')
  box.append(node('p','仅显示所选公司和应用的授权解释。不会进入该员工的会话或读取业务内容。'))
  const controls=[
    choice('获准公司与应用','grant',grants.map(d=>[d.id,[d.companyId,d.application,d.environment].join(' · ')])),
    field('员工 ID','employeeId','text','',{required:true}),field('资源 ID','resource','text','',{required:true}),
    field('动作','action','text','',{required:true}),field('可选草稿策略 ID','id'),field('草稿修订号','revision','number','',{min:1})
  ]
  const output=node('div')
  const form=submitForm(box,controls,'开始试算',async ({grant,id,revision,...input})=>{
    output.replaceChildren()
    if (!!id!==!!revision) throw Error('试算草稿时请同时填写策略 ID 和草稿修订号。')
    const {application,environment,companyId}=grants.find(g=>g.id===grant)
    const stamp=new URLSearchParams(new FormData(form)).toString()
    const result=await api('policies:simulate',{domain:me.domain,companyId,application,environment,...input,id,revision:Number(revision)})
    if (!form.isConnected || stamp!==new URLSearchParams(new FormData(form)).toString()) return
    const reason={default_deny:'没有匹配的允许策略',explicit_deny:'命中明确拒绝',policy_allow:'命中允许策略',data_scope_required:'需要进一步核对数据范围'}
    output.append(node('h3',result.allowed?'允许':'拒绝'),node('p',reason[result.reason]||result.reason),
      node('p','命中策略　'+(result.policyIds?.join('、')||'无')))
  })
  form.oninput=()=>output.replaceChildren()
  box.append(output)
}
