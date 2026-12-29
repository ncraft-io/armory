'use strict'

// Device recognition is optional and tab-local. It never substitutes for a
// credential, or persists across identity changes, page reloads or logout.
let deviceProof

function strengthName(method) {
  return ({password:'密码',password_totp:'密码与动态码',password_sms:'密码与短信',sms:'短信',sms_totp:'短信与动态码'})[method] || method || '—'
}

async function authenticate(box,input,password,done,cancel,newPassword) {
  const begin=await flowAPI('begin',{...input,deviceToken:deviceProof})
  if (!box.isConnected) return
  return continueAuthentication(box,begin,done,cancel,{password,newPassword})
}

// The server selects each factor. All subsequent submissions belong to a
// single challenge. A consuming or sending request is never retried implicitly.
async function continueAuthentication(box,begin,done,cancel,secrets={}) {
  const {flowId}=begin
  const version=generation
  let stopped=false, working=false
  const live=()=>!stopped && version===generation && box.isConnected
  if (!flowId) throw Error('认证流程不可用。')
  async function request(op,fields={}) {
    if (working || !live()) throw new DOMException('流程已切换','AbortError')
    working=true
    try {
      const result=await flowAPI(op,{flowId,...fields})
      if (!live()) throw new DOMException('流程已切换','AbortError')
      return result
    } finally {working=false}
  }
  const stop=action('取消认证',async()=>{
    if (working || !live()) return
    stopped=true
    try { await flowAPI('cancel',{flowId}) } finally { if (version===generation) await cancel() }
  })
  async function complete(fields) {
    const result=await request('complete',{...fields,destination:secrets.destination})
    stopped=true
    await done(result)
  }
  async function next(state) {
    if (!live()) return
    const factor=state.nextFactor
    if (factor==='password' && secrets.password!==undefined) {
      const response=await request('verify',{factor,secret:secrets.password})
      delete secrets.password
      return next(response)
    }
    box.replaceChildren()
    if (factor==='complete') {
      if (state.purpose==='activation' || state.purpose==='recovery') {
        const reset=state.purpose==='recovery'
        box.append(node('h1',reset?'重设密码':'激活账号'))
        submitForm(box,[field('设置个人密码','resetPassword','password','',{required:true,autocomplete:'new-password'})],
          reset?'确认重设':'完成激活',async fields=>complete({newPassword:fields.resetPassword}))
        box.append(stop)
        return
      }
      box.append(node('p','正在确认本次操作…'))
      try { await complete({newPassword:secrets.newPassword}) }
      catch(err) {
        if (live()) box.append(node('p','未能确认结果，请返回并重新核对。'),stop)
        throw err
      }
      return
    }
    const names={totp:'动态验证码',sms:'短信验证码',email:'邮件验证码',manual:'人工核验凭证',recovery_code:'一次性恢复码'}
    if (!Object.hasOwn(names,factor)) {
      box.append(node('p','当前认证步骤不可用，请联系管理员。'),stop)
      return
    }
    const sent=['sms','email'].includes(factor)
    const code=field(names[factor],'passcode','password','',{required:true,autocomplete:'one-time-code',maxLength:256})
    if (sent || factor==='totp') code.lastChild.inputMode='numeric'
    box.append(node('h2',state.totp?.qrCode?'绑定验证器':names[factor]))
    if (state.totp?.qrCode) {
      const qr=node('img')
      qr.alt='验证器绑定二维码'
      qr.src='data:image/png;base64,'+state.totp.qrCode
      box.append(node('p','请扫描二维码，再输入 6 位动态码确认绑定。二维码仅在此步骤显示。'),qr)
      delete state.totp
    }
    if (sent) {
      const status=node('p','验证码仅用于这次操作。重发会使旧码失效，已累计的失败次数保留。')
      status.setAttribute('role','status')
      const send=action('发送验证码',async()=>{
        await request('send_code',{channel:factor,destination:secrets.destination})
        code.lastChild.value=''
        status.textContent='已申请发送，请使用最新收到的验证码。'
        send.textContent='重新发送'
        code.lastChild.focus()
      })
      box.append(status,send)
    }
    if (state.expireTime) box.append(node('p','流程有效至 '+dateText(state.expireTime)))
    submitForm(box,[code],factor==='totp'?'验证动态码':'提交验证',async({passcode})=>{
      await next(await request('verify',{factor,secret:passcode.trim()}))
    })
    if (sent && state.methods?.includes('totp')) box.append(action('改用验证器',()=>{
      if (!working) return next({...state,nextFactor:'totp'})
    }))
    box.append(stop)
    code.lastChild.focus()
  }
  return next(begin)
}

function accountRecovery(box) {
  const first=box.querySelector('form')
  const {domain,user,type}=Object.fromEntries(new FormData(first))
  box.replaceChildren(node('h1','找回账号'),node('p','仅可重设密码或重新绑定验证器。完成后需要重新登录。'))
  submitForm(box,[
    field('身份域','domain','text',domain),
    field('登录标识','user','text',user,{required:true}),
    choice('登录类型','type',Object.entries(selectOptions.type),type),
    choice('核验方式','method',[['recovery_code','使用一次性恢复码'],['manual','使用人工核验凭证']])
  ],'开始恢复',values=>authenticate(box,{...values,purpose:'recovery'},undefined,()=>{
    notifyLogout()
    message('已完成恢复，请使用新密码重新登录。')
  },login))
  box.append(action('返回登录',login))
}

function showCodes(result,manual=false) {
  if (!result.codes?.length) throw Error('未收到凭证，请核对操作结果。')
  const box=panel(manual?'人工核验凭证':'一次性恢复码',
    manual?'仅交给工单已核实的本人。本次操作不会解除账号锁定。':'请离线私密保存。每个恢复码仅能使用一次，所有旧码已失效。')
  box.append(node('pre',result.codes.join('\n'),'secrets'))
  if (result.expireTime) box.append(node('p','有效至 '+dateText(result.expireTime)))
  box.append(action('已保存，关闭',closePanel,'primary'))
}

function approveRecovery(user) {
  const box=panel('人工核验',user.name+' · '+user.id+'。请先按流程核实本人身份，并输入已核实工单的编号。')
  submitForm(box,[field('核验工单编号','caseId','text','',{required:true,pattern:'[a-zA-Z0-9_\\-]{8,96}',maxLength:96})],
    '继续验证',({caseId})=>stepUp({operation:'approve_recovery',target:user.id+'@'+caseId},
      '为 '+user.id+' 签发一次性人工核验凭证，关联工单 '+caseId+'。',async proof=>{
        showCodes(await api('recovery:approve',{userId:user.id,caseId,proof}),true)
      }))
}

function securitySettings() {
  const contacts=section('核实联系方式')
  contacts.append(node('p','手机号和邮箱可在个人中心修改。邮箱仅用于联系和地址核验。'))
  const begin=(factor,summary,destination)=>stepUp({operation:'security_factor',target:factor},summary,async proof=>{
    const initial=await api('me/security:begin',{factor,proof,destination})
    const box=panel('核实安全设置')
    box.oncancel=e=>e.preventDefault()
    await continueAuthentication(box,initial,async()=>{
      if (destination || ['replace_totp','remove_totp'].includes(factor)) {
        notifyLogout()
        message(destination?'手机号已更换，请重新登录。':'验证器已更新，请重新登录。')
      } else {
        me=await api('me')
        await show('安全设置')
        message('联系方式已验证。')
      }
    },()=>show('安全设置'),{destination})
  })
  for (const [label,factor,value,verified] of [
    ['手机','verify_phone',me.phoneNumber,me.phoneVerified],
    ['邮箱','verify_email',me.emailAddress,me.emailVerified]
  ]) {
    const bar=controls(node('strong',label),node('span',!value?'未填写':verified?'已验证':'待验证'))
    if (value && !verified) bar.append(action('验证'+label,()=>begin(factor,'核实当前账号的'+label+'。')))
    if (factor==='verify_phone' && verified) bar.append(action('更换手机',()=>{
      const box=panel('更换手机号','输入新号码并核实归属。办理完成前保留原号码，完成后需要重新登录。')
      const input=field('新手机号','destination','tel','',{required:true,autocomplete:'off',maxLength:16,pattern:'[+]?[0-9]{6,15}'})
      submitForm(box,[input],'继续验证',({destination})=>{
        if (destination===value) throw Error('请填写新号码。')
        return begin(factor,'请核实并更换为尾号 '+destination.slice(-4)+' 的手机号。',destination)
      })
    }))
    contacts.append(bar)
  }
  const totp=section('验证器')
  totp.append(node('p','更换设备时，请保留原验证器直至完成绑定。变更完成后需要重新登录。'),
    controls(action('绑定或更换验证器',()=>begin('replace_totp','确认新设备动态码后，原绑定失效。'),'primary'),
      action('解除绑定',()=>begin('remove_totp','仅在当前安全策略允许时解除绑定。'),'warn')))
  const codes=section('备用恢复方式')
  codes.append(node('p','验证设备丢失时，可在登录页使用一次性恢复码。重新生成后，此前保存的全部恢复码会立即失效。'),
    action('生成恢复码',()=>stepUp({operation:'issue_recovery_codes',target:me.id},'签发新的恢复码并作废全部旧码。',async proof=>{
      showCodes(await api('me/security:recovery_codes',{proof}))
    })))
}

async function securityInbox(version) {
  const data = await api('me/notices')
  if (version !== generation) return
  const box = section('未读安全通知')
  const names = {
    new_device:'新设备登录', login_locked:'连续登录失败，账号暂时锁定', login_risk:'异常登录尝试',
    recovery_started:'已开始找回账号', recovery_complete:'账号恢复已完成',
    rate_limited_account:'账号访问次数达到限制', rate_limited_application:'应用访问次数达到限制',
    rate_limited_connection:'MCP 连接访问次数达到限制',
    agent_expiry:'MCP 连接将在七天内到期，请前往「我的 MCP」核对。',
    recovery_codes_changed:'已生成新的恢复码', recovery_approved:'账号恢复申请已获批准',
    verify_phone:'手机号码已验证', verify_email:'邮箱已验证',
    replace_totp:'动态码已更新', remove_totp:'动态码已移除'
  }
  const rows = data.notices || []
  if (!rows.length) box.append(node('p','没有未读通知。'))
  else {
    box.append(node('p','如果不是本人操作，请立即检查登录设备并联系管理员。'))
    table(box,['时间','事件','操作'],rows.map(row=>[
      new Date(row.createTime).toLocaleString('zh-CN',{hour12:false}),names[row.kind]||'账号安全设置已变更',
      [action('标为已读',async()=>{
        await api('me/notices:read',{id:row.id})
        if (version===generation) await show('安全通知')
      })]
    ]))
    if (data.hasMore) box.append(node('p','当前显示最早的 50 条，标为已读后将显示后续通知。'))
  }
  box.append(action('刷新通知',()=>show('安全通知')))
}
