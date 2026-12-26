// Optional browser regression. Use a test-only playwright-core install and
// set OCL_BROWSER to Chrome or Edge. All requests are intercepted locally.
'use strict'
const { chromium } = require('playwright-core')
const fs = require('node:fs')
const assert = require('node:assert/strict')

async function testDelays(page,field,save,discard){
  const steps=page.locator('.script').first().locator('.stepper')
  assert.equal(await steps.count(),3)
  for(const [index,name] of ['startup','first','reconnect'].entries()){
    const box=steps.nth(index)
    const minus=box.locator('button').first(),plus=box.locator('button').last()
    const delay=field(name+'_delay')
    if(index===1){
      assert(await minus.isDisabled() && await plus.isDisabled() && await delay.isDisabled())
      await field(name).check()
    }
    for(const element of [minus,delay,plus]){
      const {width,height}=await element.boundingBox()
      assert(width>=44 && height>=44)
    }
    assert.equal(await delay.evaluate(el=>getComputedStyle(el).appearance),'textfield')
    await delay.fill('30')
    await plus.tap()
    assert.equal(await delay.inputValue(),'31')
    await minus.click()
    assert.equal(await delay.inputValue(),'30')
    await plus.press('Enter')
    await minus.press('Space')
    assert.equal(await delay.inputValue(),'30')
    await delay.press('ArrowUp')
    assert.equal(await delay.inputValue(),'31')
    await delay.fill('300')
    await plus.click()
    assert.equal(await delay.inputValue(),'300')
    await delay.fill('0')
    await minus.tap()
    assert.equal(await delay.inputValue(),'0')
    await field(name).uncheck()
    assert(await minus.isDisabled() && await plus.isDisabled() && await delay.isDisabled())
  }
  await discard.click()
  assert(await save.isDisabled())
  const delay=field('startup_delay')
  const plus=steps.first().locator('[data-step="1"]')
  const minus=steps.first().locator('[data-step="-1"]')
  await plus.click()
  assert(await save.isEnabled() && await discard.isEnabled())
  await minus.click()
  assert(await save.isDisabled())
  await delay.fill('301')
  await save.click()
  assert.equal(await page.locator('#save-state').getAttribute('data-kind'),'error')
  await delay.fill('30')
  for(const stop of ['release','focus','blur']){
    const button=stop==='release'?minus:plus
    await button.hover()
    const start=Number(await delay.inputValue())
    await page.mouse.down()
    await page.waitForFunction(value=>Math.abs(document.querySelector('[name=startup_delay]').valueAsNumber-value)>1,start)
    if(stop==='release'){
      await page.mouse.move(1,1)
      await page.mouse.up()
    }else if(stop==='focus'){
      await delay.focus()
    }else{
      await page.evaluate(()=>window.dispatchEvent(new Event('blur')))
    }
    const end=Number(await delay.inputValue())
    assert(stop==='release'?end<start:end>start)
    await page.waitForTimeout(240)
    if(stop!=='release')await page.mouse.up()
    assert.equal(Number(await delay.inputValue()),end)
  }
  // Real browser touch sequences exercise pointer capture and the follow-up click.
  const touch=await page.context().newCDPSession(page)
  for(const type of ['touchEnd','touchCancel']){
    await plus.scrollIntoViewIfNeeded()
    const {x,y,width,height}=await plus.boundingBox()
    const initial=Number(await delay.inputValue())
    await touch.send('Input.dispatchTouchEvent',{type:'touchStart',touchPoints:[{x:x+width/2,y:y+height/2}]})
    await page.waitForFunction(value=>document.querySelector('[name=startup_delay]').valueAsNumber>value+1,initial)
    await touch.send('Input.dispatchTouchEvent',{type,touchPoints:[]})
    const stopped=await delay.inputValue()
    await page.waitForTimeout(240)
    assert.equal(await delay.inputValue(),stopped)
  }
  await touch.detach()
  await discard.click()
  assert.equal(await delay.inputValue(),'0')
}

async function test() {
  const browser = await chromium.launch({executablePath:process.env.OCL_BROWSER,headless:true})
  try {
    const page = await browser.newPage({hasTouch:true})
    page.setDefaultTimeout(4000)
    let saved=[], fail=true, accept=false, prompts=0, releases=0, runs=0
    let network={listen_ip:'127.0.0.1',port:17992,trusted_ip:'127.0.0.1'}
    let failNetwork=true, finishNetwork
    const networkGate = new Promise(resolve=>{finishNetwork=resolve})
    const writes=[]
    let finishSave
    const saveGate = new Promise(resolve=>{finishSave=resolve})
    page.on('dialog', d=>{prompts++;return accept?d.accept():d.dismiss()})
    page.on('pageerror', e=>{throw e})
    await page.route('**/*',async route=>{
      const req=route.request(),path=new URL(req.url()).pathname
      if(path==='/')return route.fulfill({contentType:'text/html',body:fs.readFileSync('listener/ui/index.html')})
      if(path==='/icon.png')return route.fulfill({contentType:'image/png',body:fs.readFileSync('listener/ui/icon.png')})
      assert.equal(req.headers()['x-ocl-local-ui'],'1')
      if(path==='/ui/state')return route.fulfill({json:{config:{...network,automations:saved},running:true,events:[]}})
      writes.push(path)
      if(path==='/ui/save'){
        if(failNetwork)return route.fulfill({status:409,body:'Port unavailable'})
        await networkGate
        network=req.postDataJSON()
      }else if(path==='/ui/automations'){
        if(fail)return route.fulfill({status:500,body:'Disk unavailable'})
        await saveGate
        saved=req.postDataJSON()
      }else if(path==='/ui/automations/test')runs++
      else if(path==='/ui/release')releases++
      else throw Error(path)
      return route.fulfill({json:{ok:true}})
    })
    await page.goto('http://127.0.0.1:18996/')
    await page.click('#release-inputs')
    await page.click('#nav-automations')
    assert.equal(releases,1)
    const save=page.locator('#save-scripts')
    const discard=page.locator('#discard-scripts')
    const saveNetwork=page.locator('#save-network')
    const discardNetwork=page.locator('#discard-network')
    const port=page.locator('#port')
    const warns=()=>page.evaluate(()=>!window.dispatchEvent(new Event('beforeunload',{cancelable:true})))
    const field=name=>page.locator('[name='+name+']').first()
    assert(await save.isDisabled() && await discard.isDisabled())
    await page.click('#add-script')
    await field('path').fill('C:/scripts/example.ahk')
    await page.getByText('example.ahk',{exact:true}).waitFor()
    for (const [i,name] of ['startup','first','reconnect'].entries()){
      const delay=field(name+'_delay')
      assert(await delay.isDisabled())
      await field(name).check()
      await delay.fill(String(10*i))
    }
    await field('first').uncheck()
    assert(await field('first_delay').isDisabled())
    await page.click('#nav-settings')
    assert.equal(prompts,1)
    assert(await page.locator('#view-automations').isVisible())
    assert(await warns())
    assert(await save.evaluate(el=>el.classList.contains('primary')))
    await save.click()
    await page.getByText(/Save failed/).waitFor()
    await page.evaluate(()=>refresh())
    assert.equal(await field('first_delay').inputValue(),'10')
    assert(await save.isEnabled())
    assert(await discard.isEnabled())
    accept=true
    await page.click('.run-now')
    await page.getByText(/Run requested/).waitFor()
    assert.equal(runs,1)
    assert.equal(saved.length,0)
    fail=false
    await save.click()
    await page.getByText('Saving changes…').waitFor()
    assert(await save.isDisabled() && await discard.isDisabled())
    await field('args').fill('edit during save')
    finishSave()
    await page.getByText('Unsaved changes').waitFor()
    await field('args').fill('')
    assert(await save.isDisabled())
    assert.equal(saved[0].reconnect_delay,20)
    await page.reload()
    await page.click('#nav-automations')
    await page.getByText('example.ahk',{exact:true}).waitFor()
    assert.equal(await field('first_delay').inputValue(),'10')
    await page.click('#nav-settings')
    assert(await saveNetwork.isDisabled() && await discardNetwork.isDisabled())
    assert.equal(await port.evaluate(el=>getComputedStyle(el).appearance),'textfield')
    const beforeInvalid=writes.length
    for(const invalid of ['','1023','65536','1234.5']){
      await port.fill(invalid)
      await saveNetwork.click()
      assert.equal(await page.locator('#network-state').getAttribute('data-kind'),'error')
    }
    assert.equal(writes.length,beforeInvalid)
    await port.fill('17992')
    assert(await saveNetwork.isDisabled() && !await warns())
    await port.fill('18000')
    await page.fill('#peer','192.0.2.5')
    assert.equal(await page.locator('#network-state').textContent(),'Unsaved changes')
    assert(await saveNetwork.evaluate(el=>el.classList.contains('primary')))
    assert(await warns())
    accept=false
    await page.click('#nav-automations')
    assert(await page.locator('#view-settings').isVisible())
    accept=true
    await saveNetwork.click()
    await page.getByText(/Save failed.*Port unavailable/).waitFor()
    await page.evaluate(()=>refresh())
    assert.equal(await port.inputValue(),'18000')
    assert.equal(await page.inputValue('#peer'),'192.0.2.5')
    assert(await saveNetwork.isEnabled() && await discardNetwork.isEnabled())
    failNetwork=false
    await saveNetwork.click()
    await page.getByText('Saving changes…').waitFor()
    assert(await saveNetwork.isDisabled() && await discardNetwork.isDisabled())
    await port.fill('18001')
    finishNetwork()
    await page.locator('#network-state[data-kind=dirty]').waitFor()
    await page.evaluate(()=>refresh())
    assert.equal(await port.inputValue(),'18001')
    const afterSave=writes.length
    await discardNetwork.click()
    assert.equal(await port.inputValue(),'18000')
    assert(!await warns())
    assert.equal(writes.length,afterSave)
    await page.fill('#ip','0.0.0.0')
    await saveNetwork.click()
    await page.getByText('Network settings saved').waitFor()
    assert.deepEqual(network,{listen_ip:'0.0.0.0',port:18000,trusted_ip:'192.0.2.5'})

    // Two simultaneous drafts, with navigation and refresh between discards.
    await port.fill('18010')
    await page.click('#nav-automations')
    await field('args').fill('pending')
    assert(await discard.isEnabled())
    const afterNetwork=writes.length
    await page.click('#nav-settings')
    await discardNetwork.click()
    assert(await warns())
    await page.click('#nav-automations')
    assert.equal(await field('args').inputValue(),'pending')
    await discard.click()
    assert(!await warns())
    assert.equal(await field('args').inputValue(),'')
    assert.equal(writes.length,afterNetwork)
    await page.click('#add-script')
    await page.locator('[name=path]').last().fill('C:/scripts/second.exe')
    await save.click()
    await page.getByText('Automations saved').waitFor()
    await page.click('#nav-settings')
    await port.fill('18011')
    await page.click('#nav-automations')
    await field('args').fill('modified')
    await page.locator('.remove').last().click()
    await page.click('#add-script')
    await page.locator('[name=path]').last().fill('C:/scripts/third.exe')
    fail=true
    await save.click()
    await page.getByText(/Save failed/).waitFor()
    const beforeDiscard=writes.length
    await discard.click()
    await page.evaluate(()=>refresh())
    assert.deepEqual(await page.evaluate(()=>scriptList()),saved)
    assert(await save.isDisabled() && await discard.isDisabled() && await warns())
    await page.click('#nav-settings')
    assert.equal(await port.inputValue(),'18011')
    await discardNetwork.click()
    assert(!await warns())
    assert.equal(writes.length,beforeDiscard)
    fail=false
    await page.click('#nav-automations')
    await testDelays(page,field,save,discard)
    assert.equal(writes.length,beforeDiscard)
    await page.locator('.remove').last().click()
    await page.click('.remove')
    await save.click()
    await page.getByText('Automations saved').waitFor()
    assert(await save.isDisabled())
    for(const width of [390,1280]){
      await page.setViewportSize({width,height:780})
      await page.click('#add-script')
      await page.evaluate(()=>scrollTo(0,document.body.scrollHeight))
      assert((await save.boundingBox()).y<780)
      assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth))
      await page.click('.remove')
    }
    console.log('PASS independent drafts, save, discard, validation, warnings, retry, reload, delay controls, run, release and responsive layout')
  }finally{await browser.close()}
}
test()
