'use strict'
const { InstanceBase, InstanceStatus, runEntrypoint } = require('@companion-module/base')
const { randomBytes } = require('node:crypto')
const { request } = require('./transport.cjs')
const { singleKeyChoices } = require('./keys.cjs')
const { windowsSettingsChoices, controlPanelChoices } = require('./windows-tools.cjs')
const { presets } = require('./presets.cjs')
const { upgradeScripts } = require('./upgrades.cjs')

class OpenListener extends InstanceBase {
  constructor(internal) { super(internal); this.config = {}; this.key = ''; this.monitor = null; this.online = false }

  async init(config, _firstInit, secrets) {
    // Companion creates a fresh module on enable. Ordinary settings edits
    // restart the monitor without creating another connection session.
    this.session = { session_id: randomBytes(16).toString('hex'), started_ms: Date.now(), sequence: 0, input_sessions: true }
    this.setActionDefinitions(this.actions())
    this.setPresetDefinitions(presets)
    await this.configUpdated(config, secrets)
  }
  async configUpdated(config, secrets) {
    this.config = config || {}
    this.key = secrets?.pairing_key || ''
    this.online = false
    if (this.monitor) clearInterval(this.monitor)
    this.updateStatus(InstanceStatus.Connecting)
    this.initialCheck = this.ping()
    this.monitor = setInterval(() => { void this.ping() }, 6500)
  }
  async destroy() { if (this.monitor) clearInterval(this.monitor); this.monitor = null }
  getConfigFields() {
    return [
      { type:'static-text', id:'setup_help', label:'Connect to Windows', width:12,
        value:'Install and start Open Companion Listener on the Windows PC. Right-click its tray icon and select Open GUI. Enter the Windows PC IP address, listener port and pairing key below.' },
      { type: 'textinput', id: 'host', label: 'Listener IP address', width: 8, default: '127.0.0.1' },
      { type: 'number', id: 'port', label: 'Listener port', width: 4, default: 17992, min: 1024, max: 65535 },
      { type: 'secret-text', id: 'pairing_key', label: 'Pairing key (from listener Settings)', width: 12 },
      { type:'static-text', id:'dashboard_help', label:'Windows dashboard', width:12,
        value:'Open http://127.0.0.1:17993/ on the Windows computer running the listener. Manage automations, startup and security settings there, and view activity logs.' }
    ]
  }
  async ping() {
    try {
      // The existing request signature covers the serialized status body.
      this.session.sequence++
      const status = await request(this.config, this.key, 'GET', '/v1/status', this.session)
      this.bindInputs = status.input_sessions === true
      if (!this.online) { this.online = true; this.updateStatus(InstanceStatus.Ok) }
    } catch (err) {
      if (this.online) this.log('warn', `Listener connection lost: ${err.message}`)
      this.online = false
      this.updateStatus(InstanceStatus.ConnectionFailure, 'Cannot reach or authenticate with listener')
    }
  }
  async send(cmd) {
    try {
      if (['hotkey','key_down','key_up','click','mouse_down','mouse_up','release_all'].includes(cmd.type)) {
        await this.initialCheck
        if (this.bindInputs) cmd = {...cmd,session_id:this.session.session_id}
      }
      await request(this.config, this.key, 'POST', '/v1/command', cmd)
      if (!this.online) {this.online = true; this.updateStatus(InstanceStatus.Ok)}
    } catch(err) {
      if (cmd.type === 'send_text') throw new Error('Send Text failed. Check the connection and listener version.')
      this.log('error', `Action ${cmd.type} failed: ${err.message}`)
      throw err
    }
  }
  actions() {
    const text = (id, label, value) => ({ type:'textinput', id, label, default: value })
    const number = (id, label, value) => ({ type:'number', id, label, default:value, min:-10000, max:10000 })
    const button = {type:'dropdown', id:'button', label:'Mouse button', default:'left', choices:[{id:'left',label:'Left'},{id:'right',label:'Right'},{id:'middle',label:'Middle'}]}
    const actions = {}
    actions.release_all = {
      name:'Release all held inputs', options:[],
      callback:async()=>this.send({type:'release_all'})
    }
    actions.send_text = {
      name:'Send Text',
      options:[
        {type:'textinput',id:'text',label:'Text (Companion variables supported)',default:'',multiline:true,useVariables:true},
        {type:'checkbox',id:'enter',label:'Press Enter after sending',default:false}
      ],
      callback:async (ev, context)=>{
        let value
        try {
          value = await context.parseVariablesInString(String(ev.options.text ?? ''))
        } catch {
          throw new Error('Send Text variable expansion failed')
        }
        if (!value || value.includes('\0')) throw new Error('Send Text requires nonempty text without NUL')
        const cmd = {type:'send_text',text:value,enter:!!ev.options.enter}
        if (Buffer.byteLength(JSON.stringify(cmd)) > 8192) throw new Error('Send Text exceeds the 8192-byte command limit')
        return this.send(cmd)
      }
    }
    const keyboardMode = {
      type:'dropdown', id:'keyboardMode', label:'Keyboard mode', default:'standard',
      tooltip:'Standard sends Windows virtual keys. Physical uses US physical key positions. Application behaviour depends on the active layout.',
      choices:[
        {id:'standard',label:'Standard (Recommended)'},
        {id:'physical',label:'Physical key position (Advanced)'}
      ]
    }
    const sendKeys = (type, keys, options) => this.send(options.keyboardMode === 'physical'
      ? {type,keys,keyboard_mode:'physical'} : {type,keys})
    // Dedicated single-key actions for encoders and regular buttons. The
    // original free-form shortcut actions remain available and unchanged.
    const singleKeyOption = {
      type:'dropdown', id:'key', label:'Key', default:'ENTER', choices:singleKeyChoices
    }
    for (const [id,name,type] of [
      ['single_key','Press single key','hotkey'],
      ['single_key_down','Hold single key','key_down'],
      ['single_key_up','Release single key','key_up']
    ]) {
      actions[id] = {
        name, options:[keyboardMode,singleKeyOption],
        callback:async(ev)=>sendKeys(type,String(ev.options.key),ev.options)
      }
    }
    for (const [id,name] of [['click','Mouse click'],['mouse_down','Mouse button down'],['mouse_up','Mouse button up']]) {
      actions[id] = { name, options:[button], callback: async (ev)=>this.send({type:id,button:ev.options.button}) }
    }
    // Builder is the primary interface for press, hold, and release.
    // Advanced mode retains uncommon legacy multi-key expressions.
    const comboOptions = [
      keyboardMode,
      {type:'dropdown',id:'mode',label:'Shortcut configuration',default:'builder',choices:[
        {id:'builder',label:'Shortcut builder (Recommended)'}, {id:'advanced',label:'Manual entry (Advanced)'}]},
      ...[['ctrl','Ctrl'],['shift','Shift'],['alt','Alt'],['win','Windows']].map(([id,label]) => ({
        type:'checkbox',id,label,default:false,isVisibleExpression:'$(options:mode) == "builder"'
      })),
      {type:'dropdown',id:'key',label:'Key',default:'F23',choices:singleKeyChoices,isVisibleExpression:'$(options:mode) == "builder"'},
      {type:'static-text',id:'shortcut_help',label:'How to enter a shortcut',
        value:'Join key names with a plus sign. Examples include CTRL+C, CTRL+SHIFT+S and ALT+TAB. Use the same keys and keyboard mode for Hold and Release.',
        isVisibleExpression:'$(options:mode) == "advanced"'},
      {type:'textinput',id:'keys',label:'Manual shortcut',default:'',isVisibleExpression:'$(options:mode) == "advanced"'}
    ]
    for(const [id,name] of [['hotkey','Press keyboard shortcut'],['key_down','Hold keyboard shortcut'],['key_up','Release keyboard shortcut']]){
      actions[id]={name,options:comboOptions,callback: async ev=>{
        const o=ev.options
        const raw=String(o.keys??'').trim()
        // Existing saved configurations may predate the new mode field.
        const useAdvanced=o.mode==='advanced' || (!o.mode && raw)
        const keys=useAdvanced ? raw : [o.ctrl&&'CTRL',o.shift&&'SHIFT',o.alt&&'ALT',o.win&&'WIN',String(o.key||'F23')].filter(Boolean).join('+')
        if(!keys)throw new Error('Shortcut is empty')
        return sendKeys(id,keys,o)
      }}
    }
    actions.num_lock = {
      name:'Num Lock — Toggle / ON / OFF',
      options:[{type:'dropdown',id:'mode',label:'Num Lock state',default:'toggle',choices:[
        {id:'toggle',label:'Toggle state'}, {id:'on',label:'Turn ON'}, {id:'off',label:'Turn OFF'}
      ]}],
      callback: async(ev)=>this.send({type:'num_lock',mode:String(ev.options.mode)})
    }
    actions.scroll_slider = {
      name:'Mouse wheel scroll',
      options:[
        {type:'dropdown',id:'mode',label:'Scroll configuration',default:'builder',choices:[
          {id:'builder',label:'Slider + direction'}, {id:'advanced',label:'Existing signed value / expression'}]},
        {type:'dropdown',id:'axis',label:'Axis',default:'vertical',choices:[{id:'vertical',label:'Vertical'},{id:'horizontal',label:'Horizontal'}]},
        {type:'number',id:'magnitude',label:'Scroll steps',default:1,min:1,max:20,step:1,range:true,isVisibleExpression:'$(options:mode) != "advanced"'},
        {type:'checkbox',id:'reverse',label:'Reverse direction (negative)',default:false,isVisibleExpression:'$(options:mode) != "advanced"'},
        {type:'number',id:'steps',label:'Signed scroll steps (nonzero)',default:1,min:-20,max:20,step:1,isVisibleExpression:'$(options:mode) == "advanced"'}
      ],
      callback:async(ev)=>{
        if(ev.options.mode==='advanced') {
          const steps=Number(ev.options.steps)
          if(!Number.isSafeInteger(steps) || steps===0 || Math.abs(steps)>20) throw Error('Signed scroll steps must be -20 to -1 or 1 to 20')
          return this.send({type:'scroll',axis:ev.options.axis,steps})
        }
        const raw = Number(ev.options.magnitude)
        if (!Number.isSafeInteger(raw) || raw < 1 || raw > 20) throw Error('Scroll steps must be between 1 and 20')
        return this.send({type:'scroll',axis:ev.options.axis,steps:ev.options.reverse ? -raw : raw})
      }
    }
    actions.windows_settings = {
      name:'Windows 10/11 Settings (dropdown)',
      options:[{type:'dropdown',id:'page',label:'Settings page',default:'ms-settings:',choices:windowsSettingsChoices}],
      callback:async(ev)=>this.send({type:'open_file',path:String(ev.options.page),args:''})
    }
    actions.control_panel = {
      name:'Windows Control Panel (dropdown)',
      options:[{type:'dropdown',id:'tool',label:'Control Panel tool',default:'appwiz.cpl',choices:controlPanelChoices}],
      callback:async(ev)=>this.send({type:'open_file',path:'control.exe',args:String(ev.options.tool)})
    }
    actions.move = {name:'Move mouse (relative)', options:[number('dx','Horizontal pixels',0),number('dy','Vertical pixels',0)],callback:async(ev)=>this.send({type:'move',dx:Number(ev.options.dx),dy:Number(ev.options.dy)})}
    actions.open_url = {name:'Open URL in default browser', options:[text('url','Web address','https://example.com/')], callback:async(ev)=>this.send({type:'open_url',url:String(ev.options.url)})}
    actions.open_file = {name:'Open application, file or folder', options:[text('path','Absolute path','C:\\Windows\\notepad.exe'),text('args','Arguments (optional)','')], callback:async(ev)=>this.send({type:'open_file',path:String(ev.options.path),args:String(ev.options.args||'')})}
    return actions
  }
}
runEntrypoint(OpenListener, upgradeScripts)
