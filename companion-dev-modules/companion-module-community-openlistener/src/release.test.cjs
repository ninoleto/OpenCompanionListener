'use strict'
const assert = require('node:assert/strict')
const test = require('node:test')
const Module = require('node:module')
const { singleKeyChoices } = require('./keys.cjs')
const { windowsSettingsChoices, controlPanelChoices } = require('./windows-tools.cjs')

// Capture module class without connecting to Companion; no network is used.
const originalLoad = Module._load
let Class
let RegisteredUpgradeScripts
Module._load = function(id, parent, isMain) {
  if (id === '@companion-module/base') {
    return {
      InstanceBase: class {},
      InstanceStatus: {Connecting: 1, Ok: 2, ConnectionFailure: 3},
      runEntrypoint: (ctor, scripts) => {Class = ctor; RegisteredUpgradeScripts = scripts}
    }
  }
  return originalLoad.call(this, id, parent, isMain)
}
try {require('./main.cjs')} finally {Module._load = originalLoad}
function fixture() {
  const app = new Class()
  const calls = []
  app.send = async cmd => {calls.push(cmd);return {ok:true}}
  return {actions:app.actions(),calls}
}

test('Num Lock only in dedicated dropdown, never in single key choices', () => {
  assert.ok(!singleKeyChoices.some(x=>x.id==='NUMLOCK'))
  const {actions,calls}=fixture()
  assert.ok(actions.single_key)
  assert.ok(actions.single_key_down)
  assert.ok(actions.single_key_up)
  assert.ok(actions.num_lock)
  return actions.num_lock.callback({options:{mode:'off'}}).then(()=>{
    assert.deepEqual(calls.at(-1),{type:'num_lock',mode:'off'})
  })
})

test('only builder UI is exposed; legacy actions are migrated, not duplicated', async () => {
  const {actions,calls}=fixture()
  for(const id of ['hotkey','key_down','key_up','scroll_slider','open_url','open_file','click','mouse_down','mouse_up','move']) assert.ok(actions[id],id)
  for(const id of ['shortcut_builder','scroll']) assert.equal(actions[id],undefined,id)
  await actions.hotkey.callback({options:{mode:'builder',ctrl:true,shift:true,alt:false,win:false,key:'F23'}})
  await actions.key_down.callback({options:{mode:'builder',ctrl:true,shift:false,alt:false,win:false,key:'F24'}})
  await actions.key_up.callback({options:{mode:'builder',ctrl:true,shift:false,alt:false,win:false,key:'F24'}})
  assert.deepEqual(calls,[
    {type:'hotkey',keys:'CTRL+SHIFT+F23'},
    {type:'key_down',keys:'CTRL+F24'},
    {type:'key_up',keys:'CTRL+F24'}
  ])
})

test('legacy unconvertible multi-key combo remains executable in advanced mode', async()=>{
  const {actions,calls}=fixture()
  await actions.hotkey.callback({options:{mode:'advanced',keys:'CTRL+F23+F24'}})
  await actions.key_up.callback({options:{keys:'CTRL+F23+F24'}})
  assert.deepEqual(calls,[{type:'hotkey',keys:'CTRL+F23+F24'}, {type:'key_up',keys:'CTRL+F23+F24'}])
})

test('scroll slider emits one signed integer and rejects out-of-range input', async()=>{
  const {actions,calls}=fixture()
  const action=actions.scroll_slider
  const step=action.options.find(x=>x.id==='magnitude')
  assert.equal(step.range,true)
  assert.equal(step.min,1)
  assert.equal(step.max,20)
  await action.callback({options:{axis:'horizontal',magnitude:5,reverse:true}})
  assert.deepEqual(calls.at(-1),{type:'scroll',axis:'horizontal',steps:-5})
  await assert.rejects(()=>action.callback({options:{axis:'vertical',magnitude:100,reverse:false}}))
})

test('Windows Settings and Control Panel selectors contain expected tools',async()=>{
  const {actions,calls}=fixture()
  assert.ok(windowsSettingsChoices.some(x=>x.id==='ms-settings:apps-volume'))
  assert.ok(controlPanelChoices.some(x=>x.id==='appwiz.cpl'))
  await actions.windows_settings.callback({options:{page:'ms-settings:apps-volume'}})
  await actions.control_panel.callback({options:{tool:'appwiz.cpl'}})
  assert.deepEqual(calls,[{type:'open_file',path:'ms-settings:apps-volume',args:''},{type:'open_file',path:'control.exe',args:'appwiz.cpl'}])
})

test('module registers presets after action definitions and registers upgrade migration', async()=>{
  assert.equal(RegisteredUpgradeScripts.length,2)
  const inst=new Class()
  const ordered=[]
  inst.setActionDefinitions=defs=>{ordered.push('actions');assert.ok(defs.hotkey)}
  inst.setPresetDefinitions=defs=>{ordered.push('presets');assert.equal(Object.keys(defs).length,38)}
  inst.configUpdated=async()=>{ordered.push('config')}
  await inst.init({},false,{})
  assert.deepEqual(ordered,['actions','presets','config'])
})

test('Send Text expands variables at execution and preserves Unicode, whitespace and Enter choice',async()=>{
  const {actions,calls}=fixture()
  const action=actions.send_text
  assert.ok(action.options[0].multiline && action.options[0].useVariables)
  const context={parseVariablesInString:async text=>text.replace('$(test:city)','Đakovo')}
  const text='  $(test:city)\nČćžŠ 123 + % {} 🙂  '
  for (const enter of [undefined,true]) {
    await action.callback({options:{text,enter}},context)
    assert.deepEqual(calls.at(-1),{type:'send_text',text:'  Đakovo\nČćžŠ 123 + % {} 🙂  ',enter:!!enter})
  }
  for(const text of ['','\0','ć'.repeat(4096)]) await assert.rejects(action.callback({options:{text}},context))
  assert.equal(calls.length,2)
})

test('Send Text redacts variable errors and listener error bodies',async()=>{
  const app=new Class()
  const logs=[]
  app.log=(...args)=>logs.push(args)
  const action=app.actions().send_text
  const ev={options:{text:'sensitive sample'}}
  await assert.rejects(action.callback(ev,{parseVariablesInString:async()=>{throw Error(ev.options.text)}}),/^Error: Send Text variable expansion failed$/)
  const server=require('node:http').createServer((req,res)=>{res.writeHead(400);res.end(ev.options.text)})
  await new Promise(resolve=>server.listen(0,'127.0.0.1',resolve))
  try {
    app.config={host:'127.0.0.1',port:server.address().port}
    app.key='00'.repeat(32)
    await assert.rejects(action.callback(ev,{parseVariablesInString:async s=>s}),/^Error: Send Text failed\./)
    assert.ok(!JSON.stringify(logs).includes(ev.options.text))
  } finally {server.close()}
})

test('all six key actions preserve old payloads and opt in to physical mode',async()=>{
  const {actions,calls}=fixture()
  for (const [i,type] of ['hotkey','key_down','key_up'].entries()){
    for (const id of [type,['single_key','single_key_down','single_key_up'][i]]){
      const action=actions[id]
      assert.equal(action.options.find(o=>o.id==='keyboardMode').default,'standard')
      const options={key:'LBRACKET',ctrl:true}
      const keys=id===type?'CTRL+LBRACKET':'LBRACKET'
      await action.callback({options})
      assert.deepEqual(calls.at(-1),{type,keys})
      await action.callback({options:{...options,keyboardMode:'physical'}})
      assert.deepEqual(calls.at(-1),{type,keys,keyboard_mode:'physical'})
    }
  }
})

test('keyboard menus share recommended defaults and short descriptions',()=>{
  const {actions}=fixture()
  for (const id of ['single_key','single_key_down','single_key_up','hotkey','key_down','key_up']){
    const option=name=>actions[id].options.find(o=>o.id===name)
    const keyboard=option('keyboardMode')
    assert.deepEqual(keyboard.choices.map(c=>c.label),['Standard (Recommended)','Physical key position (Advanced)'])
    assert.match(keyboard.tooltip,/Standard.*US physical key positions.*active layout/)
    if(!id.startsWith('single_')){
      assert.equal(option('mode').default,'builder')
      assert.deepEqual(option('mode').choices.map(c=>c.label),['Shortcut builder (Recommended)','Manual entry (Advanced)'])
    }
  }
})

test('init, settings update and disable/enable use signed, ordered sessions without extra checks',async t=>{
  const {makeHeaders}=require('./transport.cjs')
  const key='ab'.repeat(32)
  const checks=[], commands=[]
  const server=require('node:http').createServer(async(req,res)=>{
    const chunks=[]
    for await(const chunk of req)chunks.push(chunk)
    const body=Buffer.concat(chunks)
    const h=req.headers
    assert.equal(req.url,req.method==='GET'?'/v1/status':'/v1/command')
    const signed=makeHeaders(key,req.method,req.url,body,h['x-ocl-timestamp'],h['x-ocl-nonce'])
    assert.equal(h['x-ocl-signature'],signed['X-OCL-Signature'])
    if(req.method==='GET')checks.push(JSON.parse(body))
    else commands.push(JSON.parse(body))
    res.end(JSON.stringify({ok:true,input_sessions:checks.length>1}))
  })
  await new Promise(resolve=>server.listen(0,'127.0.0.1',resolve))
  t.after(()=>{server.closeAllConnections();server.close()})
  const config={host:'127.0.0.1',port:server.address().port}
  const secrets={pairing_key:key}
  async function enable(){
    const app=new Class()
    app.setActionDefinitions=app.setPresetDefinitions=app.updateStatus=()=>{}
    t.after(()=>app.destroy())
    const ping=app.ping.bind(app)
    app.ping=()=>app.pending=ping()
    await app.init(config,false,secrets)
    await app.pending
    return app
  }
  const first=await enable()
  await first.send({type:'key_down',keys:'A'}) // older listener
  await first.ping()
  await first.send({type:'key_up',keys:'A'})
  await first.configUpdated(config,secrets)
  await first.pending
  await first.destroy()
  assert.equal(first.monitor,null)
  await new Promise(resolve=>setTimeout(resolve,5))
  const second=await enable()
  await second.actions().release_all.callback()
  await second.destroy()
  assert.equal(checks[0].input_sessions,true)
  assert.deepEqual(commands,[
    {type:'key_down',keys:'A'},
    {type:'key_up',keys:'A',session_id:checks[0].session_id},
    {type:'release_all',session_id:checks[3].session_id}
  ])
  assert.deepEqual(checks.map(check=>check.sequence),[1,2,3,1])
  assert.match(checks[0].session_id,/^[0-9a-f]{32}$/)
  assert.deepEqual(checks[2],{...checks[0],sequence:3})
  assert.notEqual(checks[0].session_id,checks[3].session_id)
  assert.ok(checks[0].started_ms<checks[3].started_ms)
})

test('connection guidance, manual examples and emergency action',async()=>{
  const {actions,calls}=fixture()
  const info=new Class().getConfigFields().filter(f=>f.type==='static-text').map(f=>f.value).join(' ')
  for(const str of ['Install','tray icon','Open GUI','pairing key','http://127.0.0.1:17993/','activity logs'])assert.ok(info.includes(str))
  for(const id of ['hotkey','key_down','key_up']){
    const help=actions[id].options.find(o=>o.type==='static-text')
    assert.equal(help.isVisibleExpression,'$(options:mode) == "advanced"')
    for(const keys of ['CTRL+C','CTRL+SHIFT+S','ALT+TAB']){
      assert.ok(help.value.includes(keys))
      await actions[id].callback({options:{mode:'advanced',keys}})
      assert.deepEqual(calls.at(-1),{type:id,keys})
    }
  }
  await actions.release_all.callback()
  assert.deepEqual(calls.at(-1),{type:'release_all'})
})
