'use strict'

// Bindings are granted through the scoped form. Edits to action policies
// always use the review endpoint and carry both independent revisions.
const catalogTypes={
  policies:{title:'动作策略',kind:'policy',headers:['名称','修订','状态','动作'],
    values:x=>[x.name,x.revision,x.disabled?'停用':'生效',x.permissions?.map(p=>p.resource+' / '+p.action).join('、')]},
  roles:{title:'角色',kind:'role',headers:['名称','引用策略'],values:x=>[x.name,x.policyIds?.join('、')]},
  resources:{title:'资源',kind:'resource',headers:['名称','应用','环境','动作'],values:x=>[x.name,x.application,x.environment,x.actions?.join('、')]},
  groups:{title:'用户组',kind:'group',headers:['名称','成员数'],values:x=>[x.name,x.userIds?.length||0]},
  bindings:{title:'角色绑定',kind:'binding',headers:['主体','公司','应用','角色','资源','来源','截止时间'],
    values:x=>[(selectOptions.grant[x.subjectType]||x.subjectType)+' · '+x.subjectId,x.companyId,x.application,x.roleId,x.resource,x.source,dateText(x.endTime)]}
}

const catalogCodes=value=>[...new Set(value.split(/[，,\s]+/).filter(Boolean))]
const deploymentName=app=>app.name+' · '+app.environment+' · '+app.id
const impactNote=impact=>'引用对象　'+(impact.references?.join('、')||'暂无')

async function catalog(version) {
  const tabs=controls()
  const body=node('div')
  page.append(tabs,body)
  let round=0
  async function load(kind='policies',cursor='') {
    const ticket=++round
    const current=()=>version===generation && ticket===round
    const def=catalogTypes[kind]
    const inspect=(id,pair={})=>api('policies:inspect',{domain,id,kind:def.kind,...pair})
    const refresh=()=>load(kind,cursor)
    tabs.replaceChildren(...Object.entries(catalogTypes).map(([key,item])=>
      action(item.title,()=>load(key),kind===key?'primary':'')))
    body.replaceChildren()
    const box=section(def.title,body)
    const bar=controls()
    box.append(bar)
    async function workspace(id) {
      const impact=await inspect(id)
      if (current()) policyWorkspace(id,impact,inspect,refresh,workspace)
    }
    if (kind==='policies') {
      box.append(node('p','列表展示已发布的策略。新建草稿后，可输入策略 ID 继续编辑或发布。'))
      const draftId=field('策略 ID','policyId','text','',{required:true,maxLength:191})
      submitForm(box,[draftId],'打开草稿及版本',async({policyId})=>workspace(policyId.trim()))
      bar.append(action('新建策略草稿',()=>policyEditor({}, {}, workspace),'primary'))
    } else if (kind==='bindings') {
      bar.append(action('分配角色',()=>show('授权范围'),'primary'))
    } else bar.append(action('登记'+def.title,()=>catalogEditor(kind,{},refresh),'primary'))
    bar.append(action('刷新',refresh))
    const list=await api(kind+'?domain='+enc(domain)+'&page_size=50&page_token='+enc(cursor))
    if (!current()) return
    table(box,['ID',...def.headers,'操作'],(list[kind]||[]).map(row=>{
      const buttons=[]
      if (kind==='policies') buttons.push(action('编辑与版本',()=>workspace(row.id)))
      else if (kind!=='bindings') buttons.push(action('编辑',()=>catalogEditor(kind,row,refresh)))
      buttons.push(action(kind==='bindings'?'撤销':'引用与删除',async()=>{
        const refs=kind==='bindings'?null:await inspect(row.id)
        if (!current()) return
        const prompt=panel(def.title+' · '+row.id,refs?impactNote(refs):'撤销 '+row.subjectId+' 在 '+row.companyId+' · '+row.application+' 的 '+row.roleId+' 绑定。')
        if (refs?.references?.length) {
          prompt.append(node('p','请先处理关联的引用。','attention'))
          return
        }
        prompt.append(action(kind==='bindings'?'确认撤销':'确认删除',async()=>{
          await api(kind+'/'+enc(row.id),undefined,'DELETE')
          if (current()) {closePanel(); await refresh()}
        },'warn'))
      },kind==='bindings'?'warn':''))
      return [row.id,...def.values(row),buttons]
    }))
    if (cursor) box.append(action('首页',()=>load(kind)))
    if (list.nextPageToken) box.append(action('下一页',()=>load(kind,list.nextPageToken)))
  }
  return load()
}

function catalogEditor(kind,row,refresh) {
  const box=panel((row.id?'编辑':'登记')+catalogTypes[kind].title,'所属身份域　'+domain)
  const inputs=[
    field('稳定 ID','id','text',row.id,{required:true,readOnly:!!row.id,maxLength:191}),
    field('名称','name','text',row.name,{required:true}),
    field('说明','description','text',row.description)
  ]
  if (kind==='roles') inputs.push(field('引用策略 ID，逗号分隔','policyIds','text',row.policyIds?.join(', ')))
  if (kind==='groups') inputs.push(field('成员用户 ID，逗号分隔','userIds','textarea',row.userIds?.join(', ')))
  if (kind==='resources') {
    const apps=snapshot.applications||[]
    box.append(node('p','资源 ID 以资源种类和冒号开头，如 system:workbench。'))
    inputs.push(choice('资源种类','kind',Object.entries({system:'系统',database:'数据库',table:'表',query:'查询',page:'页面',form:'表单'}),row.kind),
      choice('应用部署','application',apps.map(a=>[a.id,deploymentName(a)]),row.application),
      field('动作，逗号分隔','actions','text',row.actions?.join(', '),{required:true}))
  }
  submitForm(box,inputs,'保存',async values=>{
    const input={...values,id:values.id.trim(),domain}
    for (const key of ['policyIds','userIds','actions']) {
      if (Object.hasOwn(values,key)) input[key]=catalogCodes(values[key])
    }
    if (kind==='resources') {
      if (!input.id.startsWith(input.kind+':')) throw Error('请核对资源 ID 前缀。')
      const app=snapshot.applications?.find(a=>a.id===input.application)
      if (!app) throw Error('请先登记应用部署。')
      input.environment=app.environment
    }
    await api(row.id?kind+'/'+enc(row.id):kind,input,row.id?'PUT':'POST')
    if (box.isConnected) {closePanel(); await refresh()}
  })
}

function describePolicy(policy) {
  const details=node('div',undefined,'policy-summary')
  const effect=policy.effect==='deny'?'拒绝':'允许'
  details.append(node('h3',effect+' · '+(policy.name||policy.id)+(policy.disabled?'（停用）':'')))
  if (policy.description) details.append(node('p',policy.description))
  for (const permission of policy.permissions||[]) details.append(node('p',permission.resource+' / '+permission.action))
  for (const sub of policy.subjects||[]) details.append(node('p','主体　'+sub.type+' · '+sub.id))
  for (const condition of policy.conditions||[]) details.append(node('p',condition.key+'　'+(condition.negated?'非 ':'')+condition.operator+'　'+condition.values.join('、')))
  return details
}

function policyWorkspace(id,impact,inspect,refresh,workspace) {
  const {revisions=[],draft}=impact
  const published=revisions.at(-1)
  const box=panel('策略版本 · '+id,impactNote(impact))
  box.classList.add('wide')
  const cards=node('div',undefined,'agent-grid')
  for (const [title,policy] of [['当前版本',published],['草稿',draft]]) {
    const card=node('div',undefined,'agent-card')
    card.append(node('strong',title+(policy?' · '+policy.revision:'')),policy?describePolicy(policy):node('p','暂无'))
    cards.append(card)
  }
  box.append(cards)
  const bar=controls(action('编辑草稿',()=>policyEditor(draft||published||{id},impact,workspace),'primary'))
  function change(operation,label,selected) {
    const dialog=panel(label+' · '+id,impactNote(impact))
    dialog.append(describePolicy(selected))
    submitForm(dialog,[field('办理原因','reason','text','',{required:true,maxLength:160})],'确认'+label,async({reason})=>{
      await api('policies:revise',{domain,id,operation,reason,revision:published?.revision||0,
        sourceRevision:operation==='rollback'?selected.revision:undefined,draftRevision:draft?.revision||0})
      if (!dialog.isConnected) return
      closePanel()
      await refresh()
      message('已'+label+'，请核对新的策略版本。')
    })
  }
  if (draft) bar.append(action('发布草稿',()=>change('publish','发布',draft),'primary'))
  if (published && !published.disabled) bar.append(action('停用策略',()=>change('disable','停用',published),'warn'))
  box.append(bar)
  if (revisions.length<2) return
  box.append(node('h3','比较已发布版本'))
  const versions=revisions.map(r=>[r.revision,'版本 '+r.revision])
  const result=node('div')
  const compare=submitForm(box,[choice('历史版本','left',versions,revisions.at(-2).revision),choice('比较版本','right',versions,published.revision)],
    '对比版本',async ({left,right})=>{
      if (left===right) throw Error('请选取不同版本。')
      const diff=await inspect(id,{revision:Number(left),compareRevision:Number(right)})
      if (!box.isConnected || compare.elements.left.value!==left || compare.elements.right.value!==right) return
      const first=revisions.find(p=>String(p.revision)===left)
      const second=revisions.find(p=>String(p.revision)===right)
      const pair=node('div',undefined,'agent-grid')
      pair.append(describePolicy(first),describePolicy(second))
      result.replaceChildren(node('p','变更字段　'+(diff.changedFields?.join('、')||'无')),pair)
      if (first!==published) result.append(action('回退到版本 '+left,()=>change('rollback','回退',first),'warn'))
    })
  compare.onchange=()=>result.replaceChildren()
  box.append(result)
}

function policyEditor(data,impact,workspace) {
  const box=panel('动作策略草稿','保存仅更新草稿。发布前请核对引用和授权范围。')
  box.classList.add('wide')
  const id=field('策略 ID','id','text',data.id,{required:true,readOnly:!!data.id,maxLength:191})
  const fields=[id,field('名称','name','text',data.name,{required:true}),
    choice('效果','effect',[['allow','允许'],['deny','拒绝']],data.effect),
    field('说明','description','text',data.description)]
  const groups=[]
  function rows(key,title,create) {
    const area=node('div',undefined,'ruleset')
    const entries=new Map()
    function add(value={}) {
      const {controls:inputs,read}=create(value)
      const line=node('div',undefined,'rule-row')
      line.append(...inputs,action('移除',()=>{entries.delete(line);line.remove()},'warn'))
      area.append(line)
      entries.set(line,read)
    }
    for (const entry of data[key]||[]) add(entry)
    if (key==='permissions' && !entries.size) add()
    const holder=node('div',undefined,'rule-group')
    holder.append(node('h3',title),area,action('添加'+title,()=>add()))
    fields.push(holder)
    groups.push([key,()=>Array.from(entries.values(),read=>read())])
  }
  rows('permissions','资源动作',item=>{
    const resource=field('资源 ID','resource','text',item.resource,{required:true})
    const op=field('动作','action','text',item.action,{required:true})
    return {controls:[resource,op],read:()=>({resource:resource.lastChild.value.trim(),action:op.lastChild.value.trim()})}
  })
  rows('subjects','可选主体',sub=>{
    const type=choice('类型','subjectType',[['user','个人'],['group','用户组']],sub.type)
    const ref=field('主体 ID','subjectId','text',sub.id,{required:true})
    return {controls:[type,ref],read:()=>({type:type.lastChild.value,id:ref.lastChild.value.trim()})}
  })
  rows('conditions','附加条件',condition=>{
    const keys=['subject.id','subject.name','subject.domain','resource.id','resource.domain','resource.kind','resource.application']
    const key=choice('属性','key',keys.map(k=>[k,k]),condition.key)
    const op=choice('条件','operator',[['eq','等于'],['ne','不等于'],['contains','属于列表'],['exclude','不属于列表']],condition.negated?'exclude':condition.operator)
    const values=field('每行一个值','values','textarea',condition.values?.join('\n'),{required:true})
    return {controls:[key,op,values],read:()=>{
      const operator=op.lastChild.value
      const list=values.lastChild.value.split(/\r?\n/)
      if (list.includes('') || (['eq','ne'].includes(operator)&&list.length!==1)) throw Error('请核对条件值的数量和空行。')
      return {operator:operator==='exclude'?'contains':operator,key:key.lastChild.value,values:list,negated:operator==='exclude'}
    }}
  })
  fields.push(field('办理原因','reason','text','',{required:true,maxLength:160}))
  submitForm(box,fields,'保存草稿',async({id,name,description,effect,reason})=>{
    const policy={id:id.trim(),name,description,effect,domain}
    for (const [key,read] of groups) policy[key]=read()
    if (!policy.permissions.length) throw Error('请至少添加一个资源动作。')
    await api('policies:revise',{domain,id:policy.id,policy,reason,operation:'draft',
      revision:impact.revisions?.at(-1)?.revision||0,draftRevision:impact.draft?.revision||0})
    if (box.isConnected) await workspace(policy.id)
  }).classList.add('policy-editor')
}
