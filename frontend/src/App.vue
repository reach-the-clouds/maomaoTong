<script setup lang="ts">
import { computed, onMounted, ref, watch, nextTick } from 'vue'
import { api } from './api'
import type { Conversation, Device, FileOffer, Message, PairRequest, Settings, Transfer } from './types'
type Tab = 'chat' | 'transfers' | 'settings'
const tab = ref<Tab>('chat')
const settings = ref<Settings | null>(null)
const conversations = ref<Conversation[]>([])
const devices = ref<Device[]>([])
const transfers = ref<Transfer[]>([])
const activeId = ref('')
const messages = ref<Message[]>([])
const draft = ref('')
const search = ref('')
const msgBox = ref<HTMLElement | null>(null)
const toast = ref('')
const saving = ref(false)
const form = ref<Settings | null>(null)
const pairReq = ref<PairRequest | null>(null)
const fileOffer = ref<FileOffer | null>(null)
const pairInput = ref('')
const regName = ref('')
const regDept = ref('')
const regBusy = ref(false)
const needRegister = computed(() => !!settings.value && !settings.value.registered)
const activeConv = computed(() => conversations.value.find(c => c.deviceId === activeId.value))
const activeDevice = computed(() => devices.value.find(d => d.id === activeId.value))
const filteredConvs = computed(() => { const kw = search.value.trim(); return kw ? conversations.value.filter(c => c.nickname.includes(kw) || c.department.includes(kw)) : conversations.value })
const onlineCount = computed(() => devices.value.filter(d => d.online).length)
const unreadTotal = computed(() => conversations.value.reduce((s,c)=>s+c.unread,0))
function isPaired(id:string){ const c=conversations.value.find(x=>x.deviceId===id); if(c) return !!c.paired; return devices.value.some(d=>d.id===id && d.paired) }
function transferStatus(s:string){ return ({waiting:'等待对方接收',sending:'传输中',paused:'已暂停',done:'已完成',failed:'失败',rejected:'已拒绝',accepted:'已接收'} as Record<string,string>)[s]||s }
function peerName(id:string){ return conversations.value.find(c=>c.deviceId===id)?.nickname||devices.value.find(d=>d.id===id)?.nickname||'对方' }
function dirOf(p:string){ if(!p) return ''; const i=Math.max(p.lastIndexOf('\\'),p.lastIndexOf('/')); return i>0?p.slice(0,i):p }
function transferFolder(t:Transfer){ if(t.direction==='in'){ const d=dirOf(t.localPath||''); if(d) return d; const base=(settings.value?.receiveDir||'').replace(/[\\/]+$/,''); const sep=base.includes('\\')?'\\':'/'; return base?base+sep+peerName(t.deviceId):'' } return dirOf(t.localPath||'') }
function transferMeta(t:Transfer){ const who=t.direction==='out'?'发给 '+peerName(t.deviceId):'来自 '+peerName(t.deviceId); const folder=transferFolder(t); const folderText=t.direction==='in'?(folder?'保存到：'+folder:'保存到接收目录'):(folder?'源文件：'+folder+'':'本机文件'); return who+' · '+folderText }
const transferGroups = computed(()=>{ const map=new Map<string,{key:string;title:string;items:Transfer[]}>(); for(const t of transfers.value){ const title=(t.direction==='out'?'发给 ':'来自 ')+peerName(t.deviceId); const key=t.direction+'|'+title; if(!map.has(key)) map.set(key,{key,title,items:[]}); map.get(key)!.items.push(t) } return [...map.values()] })
async function doPause(id:number){ try{ await api.pauseTransfer(id); await refresh(); showToast('已暂停') }catch(e:any){ showToast(String(e?.message||e)) } }
async function doResume(id:number){ try{ await api.resumeTransfer(id); await refresh(); showToast('已继续传输') }catch(e:any){ showToast(String(e?.message||e)) } }
async function doCancel(id:number){ try{ await api.cancelTransfer(id); await refresh(); showToast('已取消') }catch(e:any){ showToast(String(e?.message||e)) } }
function showToast(t:string){ toast.value=t; setTimeout(()=>{ if(toast.value===t) toast.value='' },3000) }
function fmtTime(iso?:string){ if(!iso) return ''; const d=new Date(iso); const pad=(n:number)=>String(n).padStart(2,'0'); const now=new Date(); if(d.toDateString()===now.toDateString()) return `${pad(d.getHours())}:${pad(d.getMinutes())}`; const y=new Date(now); y.setDate(now.getDate()-1); if(d.toDateString()===y.toDateString()) return '昨天'; if(d.getFullYear()===now.getFullYear()) return `${pad(d.getMonth()+1)}-${pad(d.getDate())}`; return `${d.getFullYear()}-${pad(d.getMonth()+1)}-${pad(d.getDate())}` }
function fmtSize(n?:number){ if(!n) return '0 B'; const u=['B','KB','MB','GB','TB']; let i=0,v=n; while(v>=1024&&i<u.length-1){v/=1024;i++} return `${v.toFixed(i?1:0)} ${u[i]}` }
function pct(t:Transfer){ return t.fileSize?Math.min(100,Math.round(t.doneBytes*100/t.fileSize)):0 }
function trFor(m:Message){ if(m.tid) return transfers.value.find(t=>t.tid===m.tid); if(m.transferId) return transfers.value.find(t=>t.id===m.transferId); return undefined }
function statusText(m:Message){ if(m.type==='file'){ const t=trFor(m); if(t) return t.status==='done'?'已完成':t.status==='rejected'?'已拒绝':t.status==='failed'?'失败，可在传输中心重试':t.status==='waiting'?'等待对方上线/接收':`${pct(t)}%`; return m.status } if(m.direction==='in') return ''; return m.status==='delivered'?'已送达':'未送达' }
async function sendPath(path:string){ if(!activeId.value) return; if(!isPaired(activeId.value)){ showToast('请先配对后再发送文件'); return } try{ const t=await api.sendFile(activeId.value,path); upsert(t); showToast(`等待对方接收：${t.fileName}`); await scrollBottom() }catch(e:any){ showToast(String(e?.message||e)) } }
async function backupDb(){ try{ const p=await api.backupDatabase(); if(p) showToast(`已备份到 ${p}`) }catch(e:any){ showToast(String(e?.message||e)) } }
async function revealFile(path:string, fileName?:string){ try{ let p=path||''; if(!p&&fileName&&settings.value?.receiveDir){ const sep=settings.value.receiveDir.includes('\\')?'\\':'/'; p=settings.value.receiveDir.replace(/[\\/]+$/,'')+sep+fileName } await api.openFolder(p) }catch(e:any){ showToast(`打开文件所在位置失败：${String(e?.message||e)}`) } }
async function refresh(){ devices.value=await api.getDevices(); conversations.value=await api.getConversations(); transfers.value=await api.getTransfers() }
async function openChat(id:string){ activeId.value=id; tab.value='chat'; messages.value=await api.getMessages(id); const c=conversations.value.find(x=>x.deviceId===id); if(c)c.unread=0; await scrollBottom(); refresh() }
async function scrollBottom(){ await nextTick(); if(msgBox.value) msgBox.value.scrollTop=msgBox.value.scrollHeight }
async function send(){ const text=draft.value.trim(); if(!text||!activeId.value) return; if(!isPaired(activeId.value)){ showToast('请先配对后再发送'); return } draft.value=''; try{ const m=await api.sendText(activeId.value,text); messages.value.push(m); const c=conversations.value.find(x=>x.deviceId===activeId.value); if(c){c.lastMsg=text;c.lastTime=new Date().toISOString()} await scrollBottom() }catch(e:any){ showToast(String(e?.message||e)); draft.value=text } }
async function pickFile(){ if(!activeId.value) return; if(!isPaired(activeId.value)){ showToast('请先配对后再发送文件'); return } const path=await api.sendFileDialog(); if(!path) return; await sendPath(path) }
async function requestPair(id:string){ try{ const code=await api.requestPair(id); pairReq.value={deviceId:id,nickname:conversations.value.find(c=>c.deviceId===id)?.nickname||devices.value.find(d=>d.id===id)?.nickname||id,code,outgoing:true}; showToast(`配对码 ${code}`) }catch(e:any){ showToast(String(e?.message||e)) } }
async function confirmPair(){ if(!pairReq.value) return; if(!pairReq.value.outgoing&&pairInput.value&&pairInput.value!==pairReq.value.code){ showToast('配对码不一致'); return } try{ await api.confirmPair(pairReq.value.deviceId); pairReq.value=null; pairInput.value=''; showToast('配对成功'); await refresh() }catch(e:any){ showToast(String(e?.message||e)) } }
async function acceptOffer(){ if(!fileOffer.value) return; await api.acceptFile(fileOffer.value.tid); fileOffer.value=null; showToast('已接收，开始下载'); await refresh() }
async function rejectOffer(){ if(!fileOffer.value) return; await api.rejectFile(fileOffer.value.tid); fileOffer.value=null; await refresh() }
async function pickReceiveDir(){ const dir=await api.pickFolder(); if(dir&&form.value) form.value.receiveDir=dir }
async function doRegister(){ const name=regName.value.trim(); if(!name){ showToast('请输入用户名'); return } regBusy.value=true; try{ await api.register(name, regDept.value.trim()); settings.value=await api.getSettings(); form.value={...settings.value}; showToast(`注册成功，欢迎 ${name}`) }catch(e:any){ showToast(String(e?.message||e)) }finally{ regBusy.value=false } }
async function saveSettings(){ if(!form.value) return; saving.value=true; try{ form.value.username=form.value.nickname||form.value.username; form.value.registered=true; await api.saveSettings({...form.value}); settings.value={...form.value}; showToast('设置已保存') }finally{ saving.value=false } }
function onKeydown(e:KeyboardEvent){ if(e.key==='Enter'&&!e.shiftKey){ e.preventDefault(); send() } }
function upsert(t:Transfer){ const i=transfers.value.findIndex(x=>x.id===t.id); if(i>=0)transfers.value[i]=t; else transfers.value.unshift(t) }
onMounted(async()=>{
 settings.value=await api.getSettings(); form.value={...settings.value}; await refresh()
 if(conversations.value[0]){ activeId.value=conversations.value[0].deviceId; messages.value=await api.getMessages(activeId.value); const c=conversations.value.find(x=>x.deviceId===activeId.value); if(c)c.unread=0 }
 api.onEvent('device:found', async()=>{ await refresh() })
 api.onEvent('pair:request',(p:PairRequest)=>{ pairReq.value=p; pairInput.value='' })
 api.onEvent('pair:done', async()=>{ pairReq.value=null; showToast('配对成功'); await refresh() })
 api.onEvent('file:offer',(o:FileOffer)=>{ fileOffer.value=o; tab.value='chat'; if(o.deviceId) activeId.value=o.deviceId })
 api.onEvent('transfer:update',(t:Transfer)=>{ upsert(t) })
 api.onEvent('chat:new', async(m:Message)=>{ if(m.deviceId===activeId.value&&!messages.value.some(x=>x.id===m.id)){ messages.value.push(m); await scrollBottom() } else if(m.deviceId!==activeId.value){ const c=conversations.value.find(x=>x.deviceId===m.deviceId); if(c){c.unread++;c.lastMsg=m.type==='file'?`[文件] ${m.fileName||m.content}`:m.content;c.lastTime=m.createdAt} } refresh() })
 api.onEvent('chat:ack',(data:any)=>{ const m=messages.value.find(x=>x.id===data.msgId); if(m)m.status='delivered' })
 api.onFileDrop(async(paths:string[])=>{ if(!paths?.length) return; for(const p of paths){ await sendPath(p) } })
})
 watch(activeId,()=>{ draft.value='' })
</script>
<template>
<div v-if="needRegister" class="reg-page"><div class="reg-card"><h2>注册本机用户</h2><p class="muted">填一次用户名即可。对方看到的名称、发给你文件时存放的文件夹，都用这个用户名，不用服务器。</p><label>用户名<input v-model="regName" placeholder="例如 张三" @keyup.enter="doRegister"/></label><label>部门（可选）<input v-model="regDept" placeholder="例如 技术部" @keyup.enter="doRegister"/></label><button class="send" :disabled="regBusy||!regName.trim()" @click="doRegister">{{regBusy?'注册中…':'注册并进入'}}</button></div></div>
<div v-else-if="settings" class="app">
 <aside class="rail">
  <div class="rail-avatar">{{(settings?.nickname||'我').slice(0,1)}}</div>
  <button class="rail-btn" :class="{on:tab==='chat'}" @click="tab='chat'"><span class="ic">💬</span><span>聊天</span><i v-if="unreadTotal" class="badge">{{unreadTotal}}</i></button>
  <button class="rail-btn" :class="{on:tab==='transfers'}" @click="tab='transfers'"><span class="ic">⇅</span><span>传输</span></button>
  <div class="rail-spacer"></div>
  <button class="rail-btn" :class="{on:tab==='settings'}" @click="tab='settings'"><span class="ic">⚙️</span><span>设置</span></button>
 </aside>
 <section class="side" v-if="tab==='chat'">
  <div class="search-row"><input v-model="search" class="search" placeholder="搜索联系人" /></div>
  <div class="side-title">联系人 <span class="muted">{{onlineCount}} 人在线</span></div>
  <div class="list">
   <div v-for="c in filteredConvs" :key="c.deviceId" class="row" :class="{active:c.deviceId===activeId}" @click="openChat(c.deviceId)">
    <div class="avatar">{{(c.nickname||'?').slice(0,1)}}<i v-if="c.online" class="dot"></i></div>
    <div class="row-main"><div class="row-top"><b class="row-name">{{c.nickname}}</b><span v-if="c.paired" class="tag">已配对</span><span class="time">{{fmtTime(c.lastTime)}}</span></div><div class="row-sub"><span class="ellipsis">{{c.lastMsg||((c.online?'在线':'离线')+(c.department?' · '+c.department:''))}}</span></div></div>
    <button v-if="!c.paired&&c.online" class="mini" @click.stop="requestPair(c.deviceId)">配对</button>
    <span v-if="c.unread" class="unread">{{c.unread>99?'99+':c.unread}}</span>
   </div>
   <div v-if="!filteredConvs.length" class="empty">暂无联系人<br/><small>正在搜索局域网在线同事…<br/>若长时间无结果，请确认双方在同一网络/同一 Wi-Fi，且防火墙允许专用网络访问。</small></div>
  </div>
 </section>
 <main class="main" v-if="tab==='chat'">
  <header class="chat-head"><div><b>{{activeConv?.nickname||'选择一位同事'}}</b><span v-if="activeConv||activeDevice" class="head-sub">{{activeConv?.department}} · {{activeConv?.online?'在线':'离线'}}{{activeId&&!isPaired(activeId)?' · 未配对':''}}</span></div><button v-if="activeId&&!isPaired(activeId)" class="mini" @click="requestPair(activeId)">发起配对</button></header>
  <div v-if="pairReq" class="modal-mask"><div class="modal-card"><h3>{{pairReq.outgoing?'等待对方确认配对':pairReq.nickname+' 请求与你配对'}}</h3><p class="muted">{{pairReq.outgoing?'请让对方核对下方配对码一致后，在对方电脑上确认。':'请确认你和对方屏幕上的配对码一致，再输入配对码确认。'}}</p><div class="pair-code">{{pairReq.code}}</div><template v-if="!pairReq.outgoing"><input v-model="pairInput" class="pair-input" placeholder="请输入上方 6 位配对码" maxlength="6" @keyup.enter="confirmPair"/><div class="modal-actions"><button class="mini" @click="pairReq=null">拒绝</button><button class="mini green" @click="confirmPair">确认配对</button></div></template><template v-else><div class="modal-actions"><button class="mini" @click="pairReq=null">取消</button></div></template></div></div>
  <div v-if="fileOffer" class="banner file"><span>📎 <b>{{fileOffer.nickname}}</b> 发来 <b>{{fileOffer.fileName}}</b>（{{fmtSize(fileOffer.fileSize)}}）</span><span><button class="mini green" @click="acceptOffer">接收</button> <button class="mini" @click="rejectOffer">拒绝</button></span></div>
  <div ref="msgBox" class="msgs">
   <template v-if="activeId">
    <div v-for="m in messages" :key="m.id+'-'+(m.tid||'')" class="msg" :class="m.direction">
     <div v-if="m.direction==='in'" class="avatar sm">{{(activeConv?.nickname||'?').slice(0,1)}}</div>
     <div class="bubble-wrap">
      <div class="bubble" v-if="m.type!=='file'">{{m.content}}</div>
      <div class="bubble file-bubble" v-else><div>📄 {{m.fileName||m.content}}</div><div class="muted small">{{fmtSize(m.fileSize)}}</div><div v-if="trFor(m)" class="bar"><i :style="{width:pct(trFor(m)!)+'%'}"></i></div><div v-if="m.direction==='in'&&trFor(m)?.status==='done'" class="file-actions"><button class="mini" @click="revealFile(trFor(m)!.localPath, trFor(m)!.fileName||m.fileName)">打开文件所在位置</button></div></div>
      <div v-if="statusText(m)" class="status">{{statusText(m)}}</div>
     </div>
     <div v-if="m.direction==='out'" class="avatar sm self">{{(settings?.nickname||'我').slice(0,1)}}</div>
    </div>
    <div v-if="!messages.length" class="empty">还没有消息 👋</div>
   </template>
   <div v-else class="empty big">从左侧选择一位同事</div>
  </div>
  <footer class="composer"><div class="tools"><button class="tool" @click="pickFile">📎 文件</button><span class="hint">{{activeId&&!isPaired(activeId)?'未配对已锁定':'Enter 发送'}}</span></div><textarea v-model="draft" rows="3" :placeholder="activeId&&!isPaired(activeId)?'请先完成配对':'输入消息'" @keydown="onKeydown"></textarea><div class="send-row"><button class="send" :disabled="!draft.trim()||!activeId||!isPaired(activeId)" @click="send">发送(S)</button></div></footer>
 </main>
 <main class="main page" v-else-if="tab==='transfers'">
  <header class="chat-head"><div><b>传输中心</b><span class="head-sub">{{transfers.filter(t=>t.status==='sending').length}} 个传输中 · {{transfers.length}} 条记录</span></div></header>
  <div class="page-body"><div class="transfer-list">
   <template v-for="g in transferGroups" :key="g.key">
    <div class="transfer-group-title">{{g.title}} <span class="muted">{{g.items.length}} 个文件</span></div>
   <div v-for="t in g.items" :key="t.id" class="transfer-card">
    <div class="transfer-icon">{{t.direction==='out'?'⬆':'⬇'}}</div>
    <div class="transfer-main">
     <div class="transfer-head"><b class="transfer-name" :title="t.fileName">{{t.fileName}}</b><span class="transfer-badge" :class="t.status">{{transferStatus(t.status)}}</span></div>
     <div class="muted small transfer-meta" :title="transferMeta(t)">{{transferMeta(t)}} · {{fmtSize(t.doneBytes)}} / {{fmtSize(t.fileSize)}} · {{fmtTime(t.createdAt)}}</div>
     <div class="bar transfer-bar"><i :style="{width:pct(t)+'%'}"></i></div>
    </div>
    <div class="transfer-side"><span class="transfer-pct">{{pct(t)}}%</span><div class="transfer-actions">
     <button v-if="t.status==='sending'" class="mini" @click="doPause(t.id)">暂停</button>
     <button v-if="t.status==='paused'||t.status==='failed'||t.status==='waiting'" class="mini green" @click="doResume(t.id)">继续</button>
     <button v-if="['sending','paused','waiting'].includes(t.status)" class="mini danger-btn" @click="doCancel(t.id)">取消</button>
     <button v-if="t.status==='done'&&t.direction==='in'" class="mini" @click="revealFile(t.localPath||'', t.fileName)">打开位置</button>
    </div></div>
   </div>
   </template>
   <div v-if="!transfers.length" class="empty">暂无传输记录<br/><small>在聊天中发送文件后，会在这里显示进度。</small></div>
  </div></div>
 </main>
 <main class="main page" v-else>
  <header class="chat-head"><b>设置</b></header>
  <div class="page-body form" v-if="form">
   <label>用户名<input v-model="form.nickname"/></label><label>部门<input v-model="form.department"/></label>
   <label>默认接收目录<span class="inline"><input v-model="form.receiveDir"/><button @click="pickReceiveDir">选择</button></span></label>
   <p class="muted small">接收文件按对方注册用户名自动分文件夹：默认目录 / 对方用户名 / 文件名。聊天记录与接收文件默认保留 {{form.retainDays}} 天，过期启动时自动清理，不会越用越大；需要长期保存请先导出备份。</p>
   <label>保留天数<input type="number" v-model.number="form.retainDays"/></label>
   <label class="check"><input type="checkbox" v-model="form.notify"/> 通知</label>
   <label class="check"><input type="checkbox" v-model="form.autoStart"/> 开机启动</label>
   <details class="muted small"><summary>高级信息（设备识别）</summary><div>ID：{{form.deviceId}} · 端口：{{form.port}}</div><div v-if="form.fingerprint" class="fingerprint">指纹：{{form.fingerprint}}</div></details>
   <button class="send" :disabled="saving" @click="saveSettings">{{saving?'保存中…':'保存设置'}}</button>
   <button class="mini" @click="backupDb">备份导出数据库</button>
   <p class="muted small">聊天记录保留 {{form.retainDays}} 天，启动时自动清理过期记录；可一键导出 .db 备份文件。</p>
  </div>
 </main>
 <transition name="fade"><div v-if="toast" class="toast">{{toast}}</div></transition>
</div>
</template>
<style scoped>
.app{display:flex;height:100vh;background:#f5f5f5;position:relative}.rail{width:64px;background:#2e2e2e;color:#c9c9c9;display:flex;flex-direction:column;align-items:center;padding:14px 0;gap:6px;flex:none}.rail-avatar{width:40px;height:40px;border-radius:8px;background:#07c160;color:#fff;display:grid;place-items:center;font-size:17px;margin-bottom:14px}.rail-btn{position:relative;width:56px;padding:8px 0 6px;background:none;border:0;color:#c9c9c9;display:flex;flex-direction:column;align-items:center;gap:3px;font-size:11px;border-radius:8px}.rail-btn .ic{font-size:19px}.rail-btn:hover{color:#fff}.rail-btn.on{color:#07c160}.badge{position:absolute;top:2px;right:8px;background:#fa5151;color:#fff;font-style:normal;font-size:10px;min-width:16px;height:16px;line-height:16px;border-radius:8px;padding:0 4px}.rail-spacer{flex:1}.side{width:262px;background:#ededed;border-right:1px solid #d9d9d9;display:flex;flex-direction:column;flex:none}.search-row{padding:12px}.search{width:100%;height:30px;border:1px solid #d5d5d5;border-radius:5px;padding:0 10px;background:#e2e2e2;outline:none}.list{flex:1;overflow:auto}.side-title{padding:8px 14px;color:#888;font-size:12px}.row{display:flex;gap:10px;align-items:center;padding:10px 14px;cursor:pointer;position:relative}.row:hover{background:#e0e0e0}.row.active{background:#c6c6c6}.avatar{width:40px;height:40px;border-radius:6px;background:#07c160;color:#fff;display:grid;place-items:center;font-size:15px;position:relative;flex:none}.avatar.sm{width:34px;height:34px;font-size:13px}.avatar.self{background:#576b95}.dot{position:absolute;right:-2px;bottom:-2px;width:10px;height:10px;border-radius:50%;background:#07c160;border:2px solid #ededed}.row-main{flex:1;min-width:0}.row-top{display:flex;justify-content:space-between}.time{color:#9a9a9a;font-size:11px}.row-sub{display:flex;gap:6px;color:#8a8a8a;font-size:12px;margin-top:3px;overflow:hidden}.ellipsis{overflow:hidden;text-overflow:ellipsis}.muted{color:#9a9a9a}.tag{color:#07c160;border:1px solid #07c160;border-radius:3px;padding:0 4px;font-size:10px}.unread{position:absolute;right:12px;bottom:12px;background:#fa5151;color:#fff;font-size:10px;min-width:17px;height:17px;line-height:17px;text-align:center;border-radius:9px;padding:0 4px}.empty{text-align:center;color:#999;padding:38px 16px}.empty.big{margin:auto}.main{flex:1;display:flex;flex-direction:column;min-width:0;background:#f5f5f5}.chat-head{height:60px;flex:none;border-bottom:1px solid #d9d9d9;display:flex;align-items:center;justify-content:space-between;padding:0 20px}.head-sub{color:#888;font-size:12px;margin-left:10px}.banner{display:flex;align-items:center;gap:10px;padding:10px 20px;background:#fff8e1;border-bottom:1px solid #ffe082;font-size:13px;flex-wrap:wrap}.banner.file{background:#e8f5e9}.code{font-size:18px;letter-spacing:3px;color:#07c160}.pair-in{width:120px;height:26px;border:1px solid #ccc;border-radius:4px;padding:0 8px}.mini{background:#fff;border:1px solid #d5d5d5;border-radius:5px;padding:4px 10px;font-size:12px}.mini.green{background:#07c160;color:#fff;border-color:#07c160}.msgs{flex:1;overflow:auto;padding:18px 20px}.msg{display:flex;gap:10px;margin-bottom:16px}.msg.out{flex-direction:row-reverse}.bubble-wrap{max-width:62%}.msg.out .bubble-wrap{display:flex;flex-direction:column;align-items:flex-end}.bubble{background:#fff;border-radius:6px;padding:9px 12px;word-break:break-word}.msg.out .bubble{background:#95ec69}.file-bubble{min-width:200px}.bar{height:6px;background:#e0e0e0;border-radius:3px;overflow:hidden;margin:8px 0 4px}.bar.wide{width:140px}.bar i{display:block;height:100%;background:#07c160}.status{color:#b0b0b0;font-size:11px;margin-top:3px}.composer{flex:none;border-top:1px solid #d9d9d9;padding:8px 16px}.tools{display:flex;gap:12px;margin-bottom:4px}.tool{background:none;border:0;color:#555}.hint{color:#b5b5b5;font-size:12px}.composer textarea{width:100%;border:0;background:transparent;resize:none;outline:none}.send-row{display:flex;justify-content:flex-end}.send{background:#07c160;color:#fff;border:0;border-radius:5px;padding:7px 22px}.send:disabled{background:#a8d8bb}.page-body{flex:1;overflow:auto;padding:20px}.tbl{width:100%;border-collapse:collapse;background:#fff}.tbl th,.tbl td{padding:11px;text-align:left;border-bottom:1px solid #eee;font-size:13px}.link{background:none;border:0;color:#07c160}.link.danger{color:#fa5151}.ops{display:flex;gap:8px}.form{display:flex;flex-direction:column;gap:16px;max-width:560px}.form label{display:flex;flex-direction:column;gap:7px;color:#555}.form input:not([type]){height:36px;border:1px solid #d5d5d5;border-radius:6px;padding:0 10px}.form input[type=number]{height:36px;width:140px;border:1px solid #d5d5d5;border-radius:6px;padding:0 10px}.form .check{flex-direction:row;align-items:center}.inline{display:flex;gap:8px}.inline input{flex:1}.fingerprint{word-break:break-all}.toast{position:fixed;left:50%;bottom:34px;transform:translateX(-50%);background:rgba(0,0,0,.78);color:#fff;padding:10px 18px;border-radius:8px;z-index:9}.reg-mask{position:fixed;inset:0;background:rgba(0,0,0,.45);display:flex;align-items:center;justify-content:center;z-index:20}.reg-card{background:#fff;border-radius:10px;padding:28px;width:340px;display:flex;flex-direction:column;gap:14px}.reg-card h2{margin:0;font-size:20px}.reg-card label{display:flex;flex-direction:column;gap:6px;color:#555}.reg-card input{height:36px;border:1px solid #d5d5d5;border-radius:6px;padding:0 10px}.row-top{display:flex;align-items:center;gap:6px;min-width:0}.row-name{flex:1;min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}.row-sub{display:block!important;overflow:hidden;white-space:nowrap;text-overflow:ellipsis;margin-top:3px}.row-sub .ellipsis{display:block;overflow:hidden;white-space:nowrap;text-overflow:ellipsis}.tag{flex:none;white-space:nowrap}.time{flex:none}.reg-page{position:fixed;inset:0;background:#f5f5f5;display:flex;align-items:center;justify-content:center}.modal-mask{position:fixed;inset:0;background:rgba(0,0,0,.45);display:flex;align-items:center;justify-content:center;z-index:30}.modal-card{background:#fff;border-radius:10px;padding:24px;width:360px;display:flex;flex-direction:column;gap:12px}.modal-card h3{margin:0}.pair-code{font-size:34px;letter-spacing:8px;text-align:center;color:#07c160;font-weight:700}.pair-input{height:40px;border:1px solid #d5d5d5;border-radius:6px;padding:0 10px;text-align:center;font-size:16px;letter-spacing:4px}.modal-actions{display:flex;justify-content:flex-end;gap:8px}details summary{cursor:pointer}.transfer-group-title{font-weight:700;color:#333;margin-top:6px}.transfer-group-title .muted{font-weight:400;font-size:12px}.transfer-meta{overflow:hidden;text-overflow:ellipsis;white-space:nowrap}.transfer-list{display:flex;flex-direction:column;gap:12px;max-width:880px}.transfer-card{display:flex;gap:14px;align-items:flex-start;background:#fff;border:1px solid #e5e5e5;border-radius:10px;padding:16px}.transfer-icon{width:42px;height:42px;flex:none;border-radius:10px;background:#e8f5e9;color:#07c160;display:grid;place-items:center;font-size:19px;font-weight:700}.transfer-main{flex:1;min-width:0}.transfer-head{display:flex;align-items:center;gap:10px}.transfer-name{flex:1;min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}.transfer-badge{flex:none;font-size:12px;padding:3px 9px;border-radius:20px;background:#f0f0f0;color:#666;white-space:nowrap}.transfer-badge.sending{background:#e8f5e9;color:#07a84f}.transfer-badge.done{background:#e8f5e9;color:#07a84f}.transfer-badge.failed,.transfer-badge.rejected{background:#fdecec;color:#c62828}.transfer-badge.waiting,.transfer-badge.paused{background:#fff8e1;color:#8d6e00}.transfer-bar{margin-top:10px}.transfer-side{flex:none;width:150px;display:flex;flex-direction:column;align-items:flex-end;gap:8px}.transfer-pct{font-weight:700;color:#333}.transfer-actions{display:flex;gap:6px;flex-wrap:wrap;justify-content:flex-end}.danger-btn{color:#fa5151}
</style>
