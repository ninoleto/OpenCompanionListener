// Optional browser regression. Use a test-only playwright-core install and
// set OCL_BROWSER to Chrome or Edge. All requests are intercepted locally.
'use strict'
const { chromium } = require('playwright-core')
const fs = require('node:fs')
const assert = require('node:assert/strict')

async function test() {
  const browser = await chromium.launch({executablePath:process.env.OCL_BROWSER,headless:true})
  try {
    const page = await browser.newPage()
    page.setDefaultTimeout(4000)
    let saved=[], fail=true, accept=false, prompts=0, releases=0, runs=0
    let finishSave
    const saveGate = new Promise(resolve=>{finishSave=resolve})
    page.on('dialog', d=>{prompts++;return accept?d.accept():d.dismiss()})
    page.on('pageerror', e=>{throw e})
    await page.route('**/*',async route=>{
      const req=route.request(),path=new URL(req.url()).pathname
      if(path==='/')return route.fulfill({contentType:'text/html',body:fs.readFileSync('listener/ui/index.html')})
      if(path==='/icon.png')return route.fulfill({contentType:'image/png',body:fs.readFileSync('listener/ui/icon.png')})
      assert.equal(req.headers()['x-ocl-local-ui'],'1')
      if(path==='/ui/state')return route.fulfill({json:{config:{automations:saved},running:true,events:[]}})
      if(path==='/ui/automations'){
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
    const field=name=>page.locator('[name='+name+']').first()
    assert(await save.isDisabled())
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
    assert(await page.evaluate(()=>!window.dispatchEvent(new Event('beforeunload',{cancelable:true}))))
    assert(await save.evaluate(el=>el.classList.contains('primary')))
    await save.click()
    await page.getByText(/Save failed/).waitFor()
    await page.evaluate(()=>refresh())
    assert.equal(await field('first_delay').inputValue(),'10')
    assert(await save.isEnabled())
    accept=true
    await page.click('.run-now')
    await page.getByText(/Run requested/).waitFor()
    assert.equal(runs,1)
    assert.equal(saved.length,0)
    fail=false
    await save.click()
    await page.getByText('Saving changes…').waitFor()
    assert(await save.isDisabled())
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
    console.log('PASS isolated dashboard draft, navigation, failed save, retry, reload, delays, run, release and responsive controls')
  }finally{await browser.close()}
}
test()
