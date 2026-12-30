'use strict'

// The editor handles declared keys only. Identity, project membership and
// model restrictions are resolved by the server, including during preview.
const dataOperators={
  eq:'等于',ne:'不等于',gt:'大于',gte:'大于等于',lt:'小于',lte:'小于等于',
  contains:'包含',intersects:'有交集',and:'全部成立',or:'任一成立',not:'取反'
}
const dataTypes=['string','integer','boolean','number','timestamp','enum']
const subjectFields=[
  {key:'subject.company_id'}, {key:'subject.employee_id'},
  {key:'subject.department_ids',many:true},{key:'subject.disciplines',many:true},{key:'subject.project_ids',many:true}
].map(c=>({valueType:'string',...c}))
const v2Actions={createFields:'新建',updateFields:'更新',exportFields:'导出',statFields:'统计'}
const dataActions={read:'读取',mask:'脱敏',hide:'隐藏',filterFields:'筛选',sortFields:'排序',...v2Actions}
const dataMappings=[['unitable.columns.v1','只读 v1'],['unitable.columns.v2','受控读写 v2']]
function fieldAvailable(c,op) {
  if (c.many && ['filterFields','sortFields','statFields'].includes(op)) return false
  if (['createFields','updateFields'].includes(op) && ['id','revision','company_id','status','reviewer_id'].includes(c.key)) return false
  return op!=='updateFields' || !['project_id','applicable_disciplines','model_allowed','department_id'].includes(c.key)
}
function newDraft() {
  return {
    domain, mapping:dataMappings[1][0],
    columns:['id','company_id','project_id','applicable_disciplines','model_allowed'].map(key=>({
      key,valueType:key==='model_allowed'?'boolean':'string',many:key==='applicable_disciplines'
    })),
    rules:[{read:['id'],when:{op:'intersects',left:{key:'subject.disciplines'},right:{key:'applicable_disciplines'}}}]
  }
}
function readJSON(text) {
  try { return JSON.parse(text) }
  catch { throw Error('JSON 格式有误，请检查括号、双引号和逗号。') }
}
function onlyKeys(value,keys) {
  if (!value || typeof value!=='object' || Array.isArray(value) ||
      Object.keys(value).some(k=>!keys.includes(k) || value[k]===null)) {
    throw Error('数据包含未登记的字段、空值或不支持的结构。')
  }
}
function validateExpression(expr,fields,depth=1) {
  onlyKeys(expr,['op','args','left','right'])
  if (depth>12 || typeof expr.op!=='string' || !Object.hasOwn(dataOperators,expr.op)) throw Error('条件嵌套过深或运算符未登记。')
  if (['and','or','not'].includes(expr.op)) {
    if (expr.left || expr.right || !Array.isArray(expr.args) ||
        (expr.op==='not'?expr.args.length!==1:expr.args.length<2)) throw Error('逻辑组合的子条件数量不正确。')
    expr.args.forEach(arg=>validateExpression(arg,fields,depth+1))
    return
  }
  if (expr.args) throw Error('比对条件应使用左右操作数。')
  function typeOf(operand) {
    onlyKeys(operand,['key','constant'])
    if (Object.hasOwn(operand,'key')===Object.hasOwn(operand,'constant')) throw Error('请选择属性或常量其中一项。')
    if (operand.constant) {
      const c=operand.constant
      onlyKeys(c,['valueType','many','values'])
      if (!dataTypes.includes(c.valueType) || (c.many!==undefined && typeof c.many!=='boolean') ||
          !Array.isArray(c.values) || !c.values.every(v=>typeof v==='string') ||
          (!c.many && c.values.length!==1)) throw Error('常量需指定类型和规范字符串值。')
      return c
    }
    const key=fields.find(f=>f.key===operand.key)
    if (!key) throw Error('条件引用了未登记的属性。')
    return key
  }
  const a=typeOf(expr.left), b=typeOf(expr.right)
  if (a.valueType!==b.valueType || (expr.op==='contains'?!a.many:expr.op==='intersects'?!a.many||!b.many:a.many||b.many)) {
    throw Error('操作数类型或多值性不匹配。包含要求左侧为集合，有交集要求两侧均为集合。')
  }
}
// Reject an invalid import before populating controls. Otherwise a dropped or
// renamed operator could silently turn a conditional rule into an unconditional one.
function validateDraft(draft) {
  onlyKeys(draft,['policyId','domain','application','environment','resource','revision','columns','rules','mapping','queries'])
  if (draft.domain!==domain || !dataMappings.some(([v])=>draft.mapping===v)) throw Error('身份域或列映射版本不匹配。')
  if (typeof draft.policyId!=='string' || !draft.policyId.trim() || typeof draft.resource!=='string' || !draft.resource.trim()) {
    throw Error('请核对策略编号和受控表资源。')
  }
  if (!Array.isArray(draft.columns) || !draft.columns.length || !Array.isArray(draft.rules) || !draft.rules.length) {
    throw Error('草稿需登记列并至少包含一条规则。')
  }
  if (draft.columns.length>128 || draft.rules.length>96) throw Error('草稿最多可含 128 个字段和 96 条规则。')
  const keys=new Set()
  for (const c of draft.columns) {
    onlyKeys(c,['key','valueType','many','attributeId','attributeRevision'])
    if (typeof c.key!=='string' || !c.key || keys.has(c.key) || c.key.includes('.') ||
        !dataTypes.includes(c.valueType) || (c.many!==undefined && typeof c.many!=='boolean')) {
      throw Error('列名重复、列类型无效或多值设置不正确。')
    }
    keys.add(c.key)
  }
  const v2=draft.mapping===dataMappings[1][0]
  if (draft.queries!==undefined && (!Array.isArray(draft.queries) || draft.queries.length>32 || !v2 && draft.queries.length)) throw Error('受控查询需要 v2 映射，最多可登记 32 项。')
  const names=new Set()
  for (const q of draft.queries||[]) {
    onlyKeys(q,['name','fields','parameter','relationKey','relatedTable','relatedFields','definitionDigest'])
    if (typeof q.name!=='string' || !q.name || names.has(q.name) || !Array.isArray(q.fields) || !q.fields.length ||
        !q.fields.every(k=>keys.has(k)) || q.parameter && !keys.has(q.parameter) ||
        typeof q.definitionDigest!=='string' || !/^[0-9a-f]{64}$/.test(q.definitionDigest)) throw Error('请核对查询名、已登记的字段和生效定义摘要。')
    names.add(q.name)
    if ((q.relatedTable || q.relationKey || q.relatedFields?.length) && (!q.fields.includes(q.relationKey) ||
        !q.relatedTable || !Array.isArray(q.relatedFields) || !q.relatedFields.length)) throw Error('请同时填写关联键、目标表和结果字段。')
  }
  for (const r of draft.rules) {
    onlyKeys(r,['policyId','deny','when','deleteRows',...Object.keys(dataActions)])
    if (r.policyId!==undefined && typeof r.policyId!=='string' || !r.deny && !r.policyId?.trim() || r.deny!==undefined && typeof r.deny!=='boolean') throw Error('请填写动作策略编号并核对规则类型。')
    if (r.deleteRows!==undefined && typeof r.deleteRows!=='boolean') throw Error('删除整行应为布尔值。')
    if (r.deleteRows && (!v2 || !draft.columns.some(c=>c.key==='revision' && c.valueType==='integer' && !c.many))) {
      throw Error('删除整行需要 v2 映射和单值整数列 revision。')
    }
    if (!r.deny && !r.deleteRows && !Object.keys(dataActions).some(k=>r[k]?.length)) throw Error('允许规则需要选择字段权限或删除整行。')
    if (r.when) validateExpression(r.when,[...subjectFields,...draft.columns])
    for (const k of Object.keys(dataActions)) {
      if (!v2 && Object.hasOwn(v2Actions,k) && r[k]?.length) throw Error('新建、更新、导出和统计权限需要 v2 映射。')
      if (['createFields','updateFields'].includes(k) && r[k]?.length && !keys.has('revision')) throw Error('写入策略必须登记 revision 整数列。')
      if (Array.isArray(r[k]) && draft.columns.some(c=>!fieldAvailable(c,k) && r[k].includes(c.key))) throw Error('请检查受保护列和多值列的权限。')
      if (r[k]!==undefined && (!Array.isArray(r[k]) || !r[k].every(key=>keys.has(key)))) throw Error('字段权限引用了未登记的列。')
    }
  }
}
function operandEditor(parent,side,operand,fields) {
  const area=node('div',undefined,'operand')
  const selector=choice(side,side,[...fields.map(c=>[c.key,c.key+(c.many?' [ ]':'')]),['','自定义常量']],operand?.constant?'':operand?.key)
  const extra=node('div',undefined,'constant'), select=selector.lastChild
  const value=operand?.constant||{valueType:'string',values:['']}
  const type=choice('值类型','valueType',dataTypes.map(t=>[t,t]),value.valueType)
  const many=choice('基数','many',[['one','单值'],['many','集合']],value.many?'many':'one')
  const values=field('值（字符串数组）','values','text',JSON.stringify(value.values||[]))
  extra.append(type,many,values)
  select.onchange=()=>{extra.hidden=!!select.value}
  select.onchange()
  area.append(selector,extra)
  parent.append(area)
  return ()=>select.value?{key:select.value}:{constant:{
    valueType:type.lastChild.value,many:many.lastChild.value==='many',values:readJSON(values.lastChild.value)
  }}
}
function expressionEditor(parent,expr,fields,dirty,depth=0) {
  const checkbox=choice(depth?'子条件':'行条件','operator',[
    ...(depth?[]:[['','不附加行条件']]),
    ...Object.entries(dataOperators).map(([op,text])=>[op,text+' · '+op])
  ],expr?.op)
  const select=checkbox.lastChild
  const body=node('div',undefined,'condition-body')
  parent.append(checkbox,body)
  let read
  function update(initial) {
    body.replaceChildren()
    const op=select.value
    if (!op) { read=()=>undefined; return }
    if (!['and','or','not'].includes(op)) {
      const pair=node('div',undefined,'operand-pair')
      body.append(pair)
      const left=operandEditor(pair,'左侧',initial?.left,fields)
      const right=operandEditor(pair,'右侧',initial?.right,fields)
      read=()=>({op,left:left(),right:right()})
      return
    }
    const children=new Map(), group=node('div')
    body.append(group)
    function add(item) {
      const child=node('div',undefined,'condition-child')
      group.append(child)
      children.set(child,expressionEditor(child,item,fields,dirty,depth+1))
      if (op!=='not') child.append(action('移除此条件',()=>{
        if (children.size<=2) throw Error('此组合最少需要两个子条件。')
        child.remove(); children.delete(child); dirty()
      }))
    }
    for (const item of initial?.args || (op==='not'?[null]:[null,null])) add(item)
    if (op!=='not') body.append(action('添加子条件',()=>{add();dirty()}))
    read=()=>({op,args:Array.from(children.values(),get=>get())})
  }
  select.onchange=()=>update()
  update(expr)
  return ()=>read()
}
function ruleEditor(parent,rule,columns,remove,dirty) {
  const source=field('引用的动作策略编号','rulePolicyId','text',rule.policyId||'',{placeholder:'须有 row.read 权限'})
  const effect=choice('规则类型','effect',[['allow','允许'],['deny','明确拒绝']],rule.deny?'deny':'allow')
  const deletion=choice('删除整行','deleteRows',[['no','不涉及删除'],['yes','对匹配行应用本规则']],rule.deleteRows?'yes':'no')
  parent.append(controls(source,effect,deletion,action('移除规则',remove,'warn')))
  const condition=node('div',undefined,'condition')
  parent.append(condition)
  const readWhen=expressionEditor(condition,rule.when,[...subjectFields,...columns],dirty)
  const wrapper=node('div',undefined,'field-grid'), flags=[]
  table(wrapper,['列名',...Object.values(dataActions)],columns.map(column=>[
    column.key,...Object.entries(dataActions).map(([op,label])=>{
      const check=node('input')
      check.type='checkbox'
      check.setAttribute('aria-label',column.key+' '+label)
      check.checked=rule[op]?.includes(column.key)||false
      if (!fieldAvailable(column,op)) check.disabled=true
      flags.push({key:column.key,op,check})
      return [check]
    })
  ]))
  parent.append(wrapper)
  return ()=>{
    const value={policyId:source.lastChild.value.trim(),deny:effect.lastChild.value==='deny',when:readWhen()}
    if (deletion.lastChild.value==='yes') value.deleteRows=true
    for (const {key,op,check} of flags) if (check.checked) (value[op]??=[]).push(key)
    return value
  }
}

function dataPolicies(version) {
  const lookup=section('查找或新建'), output=node('div')
  page.append(output)
  const apps=(snapshot.applications||[]).filter(a=>a.service==='armory.unitable.v1.Unitable')
  const apiPolicy=(name,payload)=>api('data_policies:'+name,payload)
  const json=value=>JSON.stringify(value,null,2)
  const current=()=>generation===version && output.isConnected
  const search=submitForm(lookup,[field('数据策略编号','lookupId','text','',{required:true})],'读取策略',async ({lookupId})=>{
    const state=await apiPolicy('get',{policyId:lookupId.trim()})
    if (!current()) return
    if (state.draft?.domain!==domain) throw Error('请先切换到此策略所在的身份域。')
    render(state)
  })
  search.append(action('新建策略',()=>render()))
  if (!apps.length) lookup.append(node('p','请先在当前域登记 Unitable 应用和表资源。'))
  render()

  function render(state, input) {
    output.replaceChildren()
    const stored=state?.draft, draft=input||stored||newDraft()
    const same=stored && draft.policyId===stored.policyId
    const revision=draft.revision||0
    const target={policyId:draft.policyId,revision}
    search.elements.lookupId.value=draft.policyId||''
    const base=section('数据范围草稿',output)
    const info=node('p',same?'草稿修订 '+revision+'　'+(state.version?'发布版本 '+state.version+(state.enabled?' · 生效中':' · 已停用'):'尚未发布'):'填写应用和资源，校验通过后可试算、发布。')
    base.append(info)
    if (!revision) base.append(node('p','首次保存就会将该表标记为受控，在发布前会拒绝读取。请先核对资源和影响范围。','attention'))
    const id=field('策略编号','policyId','text',draft.policyId||'',{readOnly:!!same})
    const deployment=choice('应用 · 环境','application',apps.map(a=>[a.id,a.name+' · '+a.id+' · '+a.environment]),draft.application)
    const resource=field('受控表资源','resource','text',draft.resource||'',{placeholder:'table:数据库.表名',readOnly:!!same})
    if (same) deployment.lastChild.disabled=true
    const line=node('div',undefined,'draft-fields')
    const mapping=choice('执行版本','mapping',dataMappings,draft.mapping)
    line.append(id,deployment,resource,mapping)
    base.append(line)
    const columns=node('details')
    columns.append(node('summary','列映射 · '+draft.columns.length+' 列'))
    table(columns,['字段键','类型','多值','扩展属性','属性版本'],draft.columns.map(c=>[c.key,c.valueType,c.many?'是':'否',c.attributeId,c.attributeRevision]))
    columns.append(node('p','可在草稿 JSON 的 columns 中编辑列。扩展列须填写已登记的 attributeId 和 attributeRevision。'))
    columns.append(node('p','写入要求可读的 revision 整数列。公司、审核人和草稿状态由服务端决定。导出还需读取权限，统计仅支持可读的单值明文字段。'))
    const queries=field('受控查询绑定 JSON','queries','textarea',json(draft.queries||[]),{spellcheck:false})
    columns.append(queries,node('p','填写名称 name、投影 fields 和生效定义摘要 definitionDigest。可选 parameter 与关联 relationKey、relatedTable、relatedFields。'))
    base.append(columns)
    const rules=section('行与字段规则',output)
    rules.append(node('p','允许规则需引用现有动作策略。字段权限只在行条件满足时生效。拒绝规则留空策略编号时适用于所有人，未选任何权限时拒绝整行。'))
    rules.append(node('p','删除整行默认关闭。允许删除时，引用的策略须同时授予 row.read 和 row.delete，且匹配行的 id 和 revision 必须可读且未脱敏。仅拒绝删除时，请选择删除整行并留空所有字段权限。'))
    const edit=node('div')
    rules.append(edit)
    const ruleInputs=new Map()
    const changes=section('校验与发布',output)
    const status=node('p'), actions=controls(), result=node('div')
    changes.append(status,actions,result)
    function dirty() {
      actions.replaceChildren(save)
      result.replaceChildren()
      status.textContent='尚未保存。请先校验草稿，再试算或发布。'
    }
    function appendRule(r) {
      const row=node('div',undefined,'data-rule')
      edit.append(row)
      ruleInputs.set(row,ruleEditor(row,r,draft.columns,()=>{
        row.remove()
        ruleInputs.delete(row)
        dirty()
      },dirty))
    }
    for (const r of draft.rules) appendRule(r)
    rules.append(action('添加规则',()=>{appendRule({});dirty()}))
    for (const box of [base,rules]) box.oninput=dirty
    function read() {
      const application=deployment.lastChild.value
      return {
        policyId:id.lastChild.value.trim(),domain,application,environment:apps.find(a=>a.id===application)?.environment,
        resource:resource.lastChild.value.trim(),revision,mapping:mapping.lastChild.value,queries:readJSON(queries.lastChild.value),
        columns:draft.columns,rules:Array.from(ruleInputs.values(),readRule=>readRule())
      }
    }
    function inspect(value,editable) {
      const box=panel(editable?'编辑或导入草稿':'已发布版本',
        editable?'粘贴完整的草稿 JSON。载入后会替换当前编辑内容，请核对并保存。':'最近一次发布的不可变快照。')
      box.classList.add('wide')
      const text=field('策略 JSON','draftJSON','textarea',json(value),{readOnly:!editable,spellcheck:false})
      if (!editable) {box.append(text);return}
      submitForm(box,[text],'载入编辑器',({draftJSON})=>{
        const imported=readJSON(draftJSON)
        validateDraft(imported)
        if (!apps.some(a=>a.id===imported.application && a.environment===imported.environment)) throw Error('应用或环境与当前域不符。')
        closePanel()
        render(state,imported)
      })
    }
    const tools=controls(action('编辑或导入 JSON',()=>inspect(read(),true)))
    if (same && state.published) tools.append(action('查看已发布版本',()=>inspect(state.published,false)))
    base.append(tools)
    const save=action('校验并保存草稿',async()=>{
      const data=read()
      validateDraft(data)
      if (!data.policyId || !data.application || !data.resource) throw Error('请填写策略编号、应用和资源。')
      if (!data.revision && !confirm('首次保存将使 '+data.resource+' 进入受控状态，发布前无法读取。确定继续？')) return
      const saved=await apiPolicy('save',data)
      if (current() && base.isConnected) { render(saved); message(data.revision?'草稿已更新，发布后生效。':'草稿已保存，受控表将在发布后按策略开放。') }
    },'primary')
    if (!same || input) { dirty(); return }
    status.textContent='试算仅检查目标员工对假设行的读取权限。发布将替换此表正在使用的数据范围。'
    actions.append(save,
      action('试算草稿',()=>preview(result,draft)),
      action('发布策略',()=>stepUp({
        operation:'publish_policy',target:draft.policyId+'@'+revision,application:draft.application
      },'发布 '+draft.policyId+' 的修订 '+revision+'，作用于 '+draft.application+' · '+draft.resource+'。',async proof=>{
        const next=await apiPolicy('publish',{...target,proof})
        if (current() && base.isConnected) { render(next);message('已发布版本 '+next.version+'。') }
      }),'primary'))
    if (state.enabled) actions.append(action('停用策略',async()=>{
      if (!confirm('停用后受控表将拒绝访问，直到重新发布。确认停用 '+draft.policyId+'？')) return
      const next=await apiPolicy('disable',target)
      if (current() && base.isConnected) { render(next); message('已停用，受控表仍受保护。') }
    },'warn'))
  }

  function preview(parent,draft) {
    parent.replaceChildren(node('h3','试算单行'))
    const employees=(snapshot.employees||[]).filter(e=>!e.leftTime)
    if (!employees.length) { parent.append(node('p','未找到有效员工。'));return }
    const entry=choice('目标员工','employeeId',employees.map(e=>[e.id,[e.id,e.companyId,e.userId].join(' · ')]))
    const mode=choice('身份','delegated',[['false','本人操作'],['true','模拟 Agent 委托']])
    const sample=field('假设行 JSON','sample','textarea','',{required:true,spellcheck:false})
    function example() {
      const company=employees.find(e=>e.id===entry.lastChild.value).companyId
      const defaults={id:'sample',company_id:company,revision:'1',status:'draft',reviewer_id:entry.lastChild.value,project_id:'p1',applicable_disciplines:['结构'],model_allowed:'true'}
      sample.lastChild.value=json(Object.fromEntries(draft.columns.map(c=>[c.key,defaults[c.key]??(c.many?[]:'')])))
    }
    example()
    parent.append(node('p','只使用虚构数据。单值写成规范字符串，如 "true"；集合写成字符串数组。'))
    const summary=node('p')
    summary.setAttribute('role','status')
    const form=submitForm(parent,[entry,mode,sample],'执行试算',async values=>{
      summary.textContent=''
      const data=readJSON(values.sample)
      onlyKeys(data,draft.columns.map(c=>c.key))
      const row=draft.columns.map(({key,valueType,many=false})=>{
        const values=many?data[key]:[data[key]]
        if (!Array.isArray(values) || !values.every(v=>typeof v==='string')) throw Error('请核对 '+key+' 的值和多值设置。')
        return {key,value:{valueType,many,values}}
      })
      const result=await apiPolicy('preview',{policyId:draft.policyId,revision:draft.revision,employeeId:values.employeeId,delegated:values.delegated==='true',row})
      if (form.elements.sample.value!==values.sample || form.elements.employeeId.value!==values.employeeId || form.elements.delegated.value!==values.delegated) return
      summary.textContent=(result.allowed?'允许':'拒绝')+'　可见字段 '+((result.visible||[]).join('、')||'无')+'　脱敏字段 '+((result.masked||[]).join('、')||'无')
    })
    form.className='preview'
    form.oninput=()=>{summary.textContent=''}
    parent.append(action('重置示例行',()=>{example();summary.textContent=''}),summary)
  }
}
