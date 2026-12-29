'use strict'

function auditScope(kind,extra=[]) {
  const grants=delegations.filter(d=>d.kind===kind)
  const company=choice('公司','companyId',[...new Set(grants.map(g=>g.companyId))].map(id=>[id,id]))
  const application=field('应用 ID','application')
  const sync=()=>{
    const allowed=grants.filter(d=>d.companyId===company.lastChild.value)
    const all=allowed.some(d=>!d.application)
    application.lastChild.value=all?'':allowed[0].application
    application.lastChild.required=!all
    application.lastChild.placeholder=all?'全部已授权应用':allowed.map(d=>d.application).join('、')
  }
  company.lastChild.onchange=sync
  sync()
  return [company,application,...extra]
}

const auditOutcomes={success:'成功',allowed:'允许',denied:'拒绝',failure:'失败'}
const auditFields={eventTime:'发生时间',id:'事件 ID',requestId:'请求号',actorId:'操作者',employeeId:'员工',
  companyId:'公司',application:'应用',environment:'环境',channel:'渠道',connectionId:'连接',generation:'凭据代次',
  operation:'操作',targetId:'对象',outcome:'结果',reason:'原因',elapsedMs:'耗时（毫秒）',
  policyVersion:'策略版本',quotaUsed:'已用额度',quotaLimit:'额度上限'}

function eventDetails(event) {
  const box=panel('事件详情')
  const data=node('dl',undefined,'metadata')
  for (const [key,title] of Object.entries(auditFields)) {
    const value=key==='eventTime'?dateText(event[key]):event[key]
    if (value!==undefined && value!=='') data.append(node('dt',title),node('dd',value))
  }
  box.append(data)
}

function auditConsole() {
  if (delegations.some(d=>d.kind==='audit_read')) auditSearch()
  if (delegations.some(d=>d.kind==='audit_purge')) auditCleanup()
}

function auditSearch() {
  const box=section('查询与统计')
  box.append(node('p','默认查询最近 30 天。截止时刻不计入结果，查询跨度最多 366 天。'))
  const result=node('div')
  const fields=auditScope('audit_read',[
    field('员工 ID','employeeId'),field('操作者 ID','actorId'),field('连接 ID','connectionId'),
    field('请求号','requestId'),field('操作','operation'),field('渠道','channel'),
    choice('结果','outcome',[['','全部结果'],...Object.entries(auditOutcomes)]),
    field('开始时间','startTime','datetime-local'),field('截止时间（不含）','endTime','datetime-local')
  ])
  let serial=0
  const form=submitForm(box,fields,'查询事件',values=>{
    const input={limit:25,offset:0}
    for (const [key,value] of Object.entries(values)) {
      if (value.trim()) input[key]=key.endsWith('Time')?new Date(value).toISOString():value.trim()
    }
    input.endTime??=new Date().toISOString()
    if (input.endTime && input.startTime && input.endTime<=input.startTime) throw Error('截止时间必须晚于开始时间。')
    return load(input)
  })
  box.append(result)
  form.oninput=()=>{serial++;result.replaceChildren()}
  async function load(query) {
    const current=++serial
    result.replaceChildren()
    const data=await api('audit:query_audit',query)
    if (!result.isConnected || current!==serial) return
    const {companyId,application='',offset,limit}=query
    const count=Number(data.count||0)
    const summary=controls(node('h3','共 '+count+' 条事件'))
    if (data.retentionDays) summary.append(node('small','保留 '+data.retentionDays+' 天'))
    if (count && delegations.some(d=>d.kind==='audit_export' && d.companyId===companyId && (!d.application||d.application===application))) {
      summary.append(action('导出本页记录',()=>stepUp({operation:'export_audit',application,target:companyId},
        '导出 '+companyId+' · '+(application||'获准应用')+' 当前页的审计记录。请按授权用途妥善保管文件。',async proof=>{
          const {exportData}=await api('audit:export_audit',{...query,proof})
          if (current!==serial || !result.isConnected) return
          if (!exportData) throw Error('没有可导出的审计记录。')
          const url=URL.createObjectURL(new Blob([exportData],{type:'application/x-ndjson'}))
          const link=node('a')
          link.href=url
          link.download='armory-audit-'+new Date().toISOString().slice(0,10)+'.jsonl'
          link.click()
          setTimeout(()=>URL.revokeObjectURL(url),1000)
        })))
    }
    result.append(summary)
    if (data.totals?.length) {
      table(result,['结果','原因','次数','最近发生','累计耗时（毫秒）'],data.totals.map(row=>[
        auditOutcomes[row.outcome]||row.outcome,row.reason,row.count,dateText(row.lastTime),row.elapsedMs||0]))
    }
    result.append(node('h3','事件明细'))
    table(result,['时间','应用','员工','操作','结果','原因','请求号','核对'],(data.entries||[]).map(e=>[
      dateText(e.eventTime),e.application,e.employeeId||e.actorId,e.operation,auditOutcomes[e.outcome]||e.outcome,
      e.reason,e.requestId,[action('详情',()=>eventDetails(e))]]))
    const bar=controls()
    if (offset>0) bar.append(action('上一页',()=>load({...query,offset:offset-limit})))
    if (offset+limit<count) bar.append(action('下一页',()=>load({...query,offset:offset+limit})))
    result.append(bar)
  }
}

function auditCleanup() {
  const box=section('清理过期审计')
  box.append(node('p','仅清理已投递且超过保留期的审计事件。确认操作后无法撤销。','attention'))
  const fields=auditScope('audit_purge',[field('清理时间上限（不含）','beforeTime','datetime-local','',{required:true})])
  const form=submitForm(box,fields,'预览清理',async values=>{
    const input={...values,beforeTime:new Date(values.beforeTime).toISOString()}
    const preview=await api('audit:purge_audit',{...input,preview:true})
    if (!form.isConnected) return
    const prompt=panel('清理影响',input.companyId+' · '+(input.application||'全部授权应用')+' · '+dateText(input.beforeTime)+' 之前符合条件的事件共 '+(preview.count||0)+' 条。')
    if (Number(preview.count)>0) prompt.append(action('继续验证',()=>stepUp({
      operation:'purge_audit',application:input.application,target:input.companyId
    },'永久清理 '+input.companyId+' 内符合以上条件的过期事件。',async proof=>{
      const data=await api('audit:purge_audit',{...input,preview:false,proof})
      await show('安全审计')
      message('已清理 '+(data.count||0)+' 条过期事件。')
    }),'warn'))
  })
}

function riskConsole(initial={}) {
  const box=section('批量停用连接')
  box.append(node('p','每行输入一个连接编号，每批最多 200 个。停用将撤销所列连接的全部代次，影响数量按凭据代次统计。'))
  const reasons={incident:'安全事件',rotation:'轮换',departure:'离岗',maintenance:'维护'}
  const scope=me.isAdmin?[field('公司 ID','companyId','text',initial.companyId,{required:true}),
    field('应用 ID','application','text',initial.application,{required:true})]:auditScope('risk')
  if (initial.companyId && !me.isAdmin) {
    scope[0].lastChild.value=initial.companyId
    scope[1].lastChild.value=initial.application
  }
  scope[1].lastChild.required=true
  const form=submitForm(box,[...scope,choice('停用原因','reason',Object.entries(reasons)),
    field('连接编号','connectionIds','textarea',initial.connectionIds?.join('\n')||'',{required:true,spellcheck:false})],
    '预览停用',async ({companyId,application,reason,connectionIds})=>{
      const ids=[...new Set(connectionIds.split(/[，,\s]+/).filter(Boolean))]
      if (!ids.length) throw Error('请填写连接编号。')
      if (ids.length>200) throw Error('每批最多 200 个连接，请分批办理。')
      const input={companyId,application,reason,connectionIds:ids}
      const preview=await api('agents:batch_revoke_agents',{...input,preview:true})
      if (!form.isConnected) return
      const dialog=panel('确认批量停用',companyId+' · '+application+' · '+reasons[reason]+'。将撤销下列连接及其全部代次。')
      dialog.append(node('pre',ids.join('\n')),node('p','影响数量 '+(preview.count||0)))
      if (Number(preview.count)>0) dialog.append(action('确认停用',async()=>{
        const done=await api('agents:batch_revoke_agents',{...input,preview:false})
        await show('风险处置')
        message('批量停用已完成，影响数量 '+(done.count||0)+'。')
      },'warn'))
    })
}
