import { createServer } from 'vite'
import assert from 'node:assert/strict'
import { spawn, spawnSync } from 'node:child_process'
import { createHmac, randomBytes } from 'node:crypto'
import { mkdtemp, writeFile } from 'node:fs/promises'
import { createServer as httpServer } from 'node:http'
import { tmpdir } from 'node:os'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { chromium } from 'playwright'

const root = fileURLToPath(new URL('../..', import.meta.url))
const builtConsole = process.argv.includes('--built-console')
const temp = await mkdtemp(path.join(tmpdir(), 'imagor-style-e2e-'))
const binary = path.join(
  temp,
  process.platform === 'win32' ? 'server.exe' : 'server'
)
const configPath = path.join(temp, 'config.yaml')
const secret = randomBytes(24).toString('hex')
let password = ''
const png = Buffer.from(
  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jZ1kAAAAASUVORK5CYII=',
  'base64'
)
const builds = spawnSync('go', ['build', '-o', binary, './cmd/server'], {
  cwd: root,
  encoding: 'utf8',
})
assert.equal(builds.status, 0, builds.stderr)
let backend, browser, vite
let logs = ''
const processorPaths = []
const origin = httpServer((req, res) => {
  if (req.url !== '/media/sample.png') {
    res.writeHead(404)
    res.end()
    return
  }
  res.writeHead(200, {
    'Content-Type': 'image/png',
    'Content-Length': png.length,
  })
  res.end(png)
})
const processor = httpServer(async (req, res) => {
  try {
    if (req.url === '/') {
      res.end('test processor')
      return
    }
    const [signature, ...parts] = req.url.slice(1).split('/')
    const payload = parts.join('/')
    assert.equal(
      signature,
      createHmac('sha256', secret).update(payload).digest('base64url') + '='
    )
    processorPaths.push(payload)
    const source = Buffer.from(
      payload.slice(payload.lastIndexOf('/b64:') + 5),
      'base64url'
    ).toString()
    const image = await fetch(source)
    assert.equal(image.status, 200, await image.clone().text())
    if (payload.startsWith('meta/')) {
      await image.arrayBuffer()
      res.writeHead(200, { 'Content-Type': 'application/json' })
      res.end(
        JSON.stringify({ width: 300, height: 300, blurhash: 'test-hash' })
      )
    } else {
      res.writeHead(200, { 'Content-Type': 'image/png' })
      res.end(Buffer.from(await image.arrayBuffer()))
    }
  } catch (err) {
    res.writeHead(500)
    res.end(String(err))
  }
})
async function listen(server) {
  await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve))
  return `http://127.0.0.1:${server.address().port}`
}
async function stopBackend() {
  if (!backend || backend.exitCode !== null) return
  const ended = new Promise((resolve) => backend.once('exit', resolve))
  backend.kill()
  await ended
}
try {
  const originURL = await listen(origin)
  const processorURL = await listen(processor)
  const reserved = httpServer()
  const apiURL = await listen(reserved)
  await new Promise((resolve) => reserved.close(resolve))
  await writeFile(
    configPath,
    JSON.stringify({
      server: { port: new URL(apiURL).port, mode: 'test' },
      database: {
        driver: 'sqlite',
        path: path.join(temp, 'catalog.db'),
        auto_migrate: true,
      },
      jwt: { secret: randomBytes(24).toString('hex') },
      gateway: {
        enabled: true,
        imagor_url: processorURL,
        imagor_secret: secret,
        source_base_url: apiURL,
        public_url: apiURL,
        allow_private_sources: true,
      },
    })
  )
  async function startBackend() {
    const env = { ...process.env }
    for (const key of [
      'DATABASE_DRIVER',
      'DATABASE_PATH',
      'DATABASE_HOST',
      'DATABASE_NAME',
      'JWT_SECRET',
      'GATEWAY_ENABLED',
      'GATEWAY_SOURCE_BASE_URL',
      'GATEWAY_DEFAULT_SOURCE_URL',
      'GATEWAY_PUBLIC_URL',
      'GATEWAY_ALLOW_PRIVATE_SOURCES',
      'GATEWAY_IMAGOR_UNSAFE',
      'IMAGOR_URL',
      'IMAGOR_SECRET',
      'SERVER_PORT',
    ])
      delete env[key]
    backend = spawn(binary, ['--config', configPath], {
      cwd: root,
      env,
      windowsHide: true,
    })
    backend.stdout.on('data', (chunk) => (logs += chunk))
    backend.stderr.on('data', (chunk) => (logs += chunk))
    for (let i = 0; i < 100; i++) {
      if (backend.exitCode !== null) throw new Error(logs)
      try {
        if ((await fetch(`${apiURL}/health`)).ok) return
      } catch {}
      await new Promise((resolve) => setTimeout(resolve, 100))
    }
    throw new Error(`Backend did not start: ${logs}`)
  }
  await startBackend()
  const initialPassword = logs.match(/初始管理员密码: (\S+)/)
  assert.ok(
    initialPassword,
    'Startup should generate an administrator password'
  )
  password = initialPassword[1]
  assert.ok(password.length >= 26)
  assert.match(logs, /初始管理员账号: admin/)
  if (!builtConsole) {
    vite = await createServer({
      root: path.join(root, 'web'),
      server: {
        port: 0,
        strictPort: false,
        host: '127.0.0.1',
        proxy: {
          '/v1': { target: apiURL, changeOrigin: true },
        },
      },
    })
    await vite.listen()
  }
  browser = await chromium.launch({ headless: true })
  const page = await browser.newPage({
    viewport: { width: 1440, height: 1000 },
  })
  const errors = []
  page.on('pageerror', (err) => errors.push(err.message))
  page.on('dialog', (dialog) => {
    errors.push(`Unexpected native dialog: ${dialog.type()}`)
    void dialog.dismiss()
  })
  async function acceptConfirmation(action) {
    const confirmation = page.getByRole('alertdialog')
    await confirmation
      .getByRole('button', { name: action, exact: true })
      .click()
    await confirmation.waitFor({ state: 'hidden' })
  }
  page.setDefaultTimeout(15000)
  const address = new URL(
    '/console/',
    builtConsole ? apiURL : vite.resolvedUrls.local[0]
  ).href
  await page.goto(address)
  await page.getByRole('heading', { name: '欢迎回来' }).waitFor()
  await page.getByLabel('账号', { exact: true }).fill('admin')
  await page.getByLabel('密码', { exact: true }).fill(password)
  await page.getByRole('button', { name: '登录', exact: true }).click()
  await page.getByRole('heading', { name: '图片样式', exact: true }).waitFor()
  const contentBounds = () =>
    page.getByRole('main').locator(':scope > div').first().boundingBox()
  const stylesBounds = await contentBounds()
  assert.equal(
    await page.getByRole('link', { name: '命名空间', exact: true }).count(),
    0
  )
  await page
    .getByRole('button', { name: '新建样式', exact: true })
    .first()
    .click()
  let draftSheet = page.getByRole('main')
  await draftSheet.getByLabel('样式标识', { exact: true }).fill('draft-only')
  await draftSheet
    .getByRole('button', { name: '保存草稿', exact: true })
    .click()
  await page.waitForURL('**/styles/draft-only')
  await draftSheet.getByRole('button', { name: '删除草稿' }).click()
  const deletion = page.getByRole('alertdialog')
  await deletion.getByRole('button', { name: '取消', exact: true }).click()
  await deletion.waitFor({ state: 'hidden' })
  assert.equal(
    await draftSheet.getByLabel('样式标识', { exact: true }).count(),
    0
  )
  await draftSheet.getByLabel('显示名称').fill('保留未保存修改')
  await draftSheet.getByRole('button', { name: '返回样式列表' }).click()
  const discard = page.getByRole('alertdialog')
  await discard.getByRole('heading', { name: '放弃未保存的修改？' }).waitFor()
  await page.keyboard.press('Escape')
  await discard.waitFor({ state: 'hidden' })
  assert.equal(
    await draftSheet.getByLabel('显示名称').inputValue(),
    '保留未保存修改'
  )
  await draftSheet.getByRole('button', { name: '返回样式列表' }).click()
  await acceptConfirmation('放弃修改')
  await page.waitForURL(address)
  await page.getByRole('heading', { name: 'draft-only', exact: true }).click()
  draftSheet = page.getByRole('main')
  assert.equal(await draftSheet.getByLabel('显示名称').inputValue(), '')
  await draftSheet.getByRole('button', { name: '删除草稿' }).click()
  await acceptConfirmation('删除草稿')
  await page.waitForURL(address)
  await page.getByRole('link', { name: '源站设置', exact: true }).click()
  await page.getByRole('heading', { name: '源站设置', exact: true }).waitFor()
  const sourcesBounds = await contentBounds()
  assert.equal(sourcesBounds.width, stylesBounds.width)
  assert.equal(sourcesBounds.x, stylesBounds.x)
  await page
    .getByRole('button', { name: '添加源站', exact: true })
    .first()
    .click()
  let sheet = page.getByRole('dialog')
  await sheet.getByLabel('源站标识', { exact: true }).fill('assets')
  await sheet.getByLabel('显示名称').fill('测试源站')
  await sheet
    .getByLabel('源站地址', { exact: true })
    .fill(`${originURL}/media/`)
  await sheet.getByRole('button', { name: '保存源站' }).click()
  await sheet.waitFor({ state: 'hidden' })
  await page.getByRole('button', { name: '添加源站', exact: true }).click()
  sheet = page.getByRole('dialog')
  await sheet.getByLabel('源站标识', { exact: true }).fill('temporary')
  await sheet
    .getByLabel('源站地址', { exact: true })
    .fill(`${originURL}/media/`)
  await sheet.getByRole('button', { name: '保存源站' }).click()
  await sheet.waitFor({ state: 'hidden' })
  await page
    .getByRole('button', { name: '删除源站 temporary', exact: true })
    .click()
  await page
    .getByRole('alertdialog')
    .getByRole('button', { name: '取消', exact: true })
    .click()
  await page.getByRole('alertdialog').waitFor({ state: 'hidden' })
  await page
    .getByRole('button', { name: '删除源站 temporary', exact: true })
    .click()
  await acceptConfirmation('删除源站')
  await page
    .getByRole('button', { name: '删除源站 temporary', exact: true })
    .waitFor({ state: 'hidden' })
  await page.getByRole('link', { name: '网关设置', exact: true }).click()
  const settingsSaved = page.waitForResponse(
    (response) =>
      response.url().endsWith('/management/settings') &&
      response.request().method() === 'PUT'
  )
  assert.equal(await page.getByLabel('默认源站', { exact: true }).count(), 0)
  await page
    .getByLabel('远程来源白名单', { exact: true })
    .fill(`${originURL}/media/`)
  await page.getByRole('button', { name: '保存网关设置' }).click()
  assert.equal((await settingsSaved).status(), 200)
  const beforeOriginal = processorPaths.length
  const originalImage = await fetch(`${apiURL}/sample.png`)
  assert.equal(originalImage.status, 404)
  assert.equal(
    processorPaths.length,
    beforeOriginal,
    'Original should bypass imagor'
  )
  await page.getByRole('link', { name: '图片样式', exact: true }).click()
  await page
    .getByRole('button', { name: '新建样式', exact: true })
    .first()
    .click()
  sheet = page.getByRole('main')
  await sheet.getByLabel('样式标识', { exact: true }).fill('thumbnail')
  await sheet.getByLabel('显示名称').fill('商品缩略图')
  await sheet.locator('summary').first().click()
  await sheet.getByLabel('分组', { exact: true }).fill('商品')
  await sheet.getByLabel('样式源站').selectOption('assets')
  await sheet.getByRole('button', { name: '保存草稿', exact: true }).click()
  await page.waitForURL('**/styles/thumbnail')
  await sheet.getByLabel('原图相对路径').fill('/sample.png')
  await sheet.getByRole('button', { name: '预览已保存草稿' }).click()
  await sheet.getByRole('img', { name: '处理后的图片预览' }).waitFor()
  await sheet.getByRole('button', { name: '发布新版本' }).click()
  await page
    .getByRole('alertdialog')
    .getByRole('button', { name: '取消', exact: true })
    .click()
  await page.getByRole('alertdialog').waitFor({ state: 'hidden' })
  assert.equal(
    (await fetch(`${apiURL}/sample.png?style=thumbnail`)).status,
    404
  )
  await sheet.getByRole('button', { name: '发布新版本' }).click()
  await acceptConfirmation('确认发布')
  await sheet.getByText('v1 已发布，网关配置已生效').waitFor()
  const stableURL = `${apiURL}/sample.png?style=thumbnail`
  assert.ok((await sheet.locator('code').innerText()) === stableURL)
  let liveImage = await fetch(stableURL)
  assert.equal(liveImage.status, 200)
  await liveImage.arrayBuffer()
  assert.ok(processorPaths.at(-1).includes('300x300'))

  await sheet.getByRole('button', { name: '草稿', exact: true }).click()
  await sheet.getByLabel('宽度（px）').fill('600')
  await sheet.getByRole('button', { name: '保存草稿', exact: true }).click()
  await sheet.getByText('草稿已保存', { exact: true }).waitFor()
  await sheet.getByRole('button', { name: '发布新版本' }).click()
  await acceptConfirmation('确认发布')
  await sheet.getByText('v2 已发布，网关配置已生效').waitFor()
  assert.equal(await sheet.locator('code').innerText(), stableURL)
  liveImage = await fetch(stableURL)
  assert.equal(liveImage.status, 200)
  assert.equal(
    liveImage.headers.get('Cache-Control'),
    'public, no-cache, must-revalidate'
  )
  await liveImage.arrayBuffer()
  assert.ok(processorPaths.at(-1).includes('600x300'))

  await sheet.getByRole('button', { name: '发布历史', exact: true }).click()
  await sheet.getByRole('button', { name: 'v1', exact: true }).click()
  assert.equal(await sheet.getByLabel('宽度（px）').inputValue(), '300')
  assert.equal(await sheet.getByLabel('宽度（px）').isDisabled(), true)
  await sheet.getByRole('button', { name: '预览 v1' }).click()
  await sheet.getByRole('img', { name: '处理后的图片预览' }).waitFor()
  assert.ok(
    processorPaths.at(-1).includes('300x300'),
    'Historical preview must remain v1'
  )
  assert.equal(await sheet.locator('code').innerText(), stableURL)
  await sheet.getByRole('button', { name: '当前生效 v2', exact: true }).click()
  assert.equal(await sheet.getByLabel('宽度（px）').inputValue(), '600')
  await sheet.getByLabel('图片地址类型').selectOption('fetch')
  await sheet
    .getByLabel('完整原图 URL', { exact: true })
    .fill(`${originURL}/media/sample.png`)
  const fetchURL = `${apiURL}/fetch/thumbnail?${new URLSearchParams({ url: `${originURL}/media/sample.png` })}`
  assert.equal(await sheet.locator('code').innerText(), fetchURL)
  await sheet.getByRole('button', { name: '预览 v2' }).click()
  await sheet.getByRole('img', { name: '处理后的图片预览' }).waitFor()
  const fetched = await fetch(fetchURL)
  assert.equal(fetched.status, 200)
  assert.equal(fetched.headers.get('Cache-Control'), 'private, no-store')
  await fetched.arrayBuffer()
  assert.equal(
    (await fetch(`${apiURL}/fetch/thumbnail?url=/sample.png`)).status,
    400
  )
  assert.equal((await fetch(`${apiURL}/shop/thumbnail/sample.png`)).status, 404)
  await sheet.getByRole('button', { name: '草稿', exact: true }).click()
  await sheet.getByLabel('宽度（px）').fill('777')
  await sheet
    .getByRole('button', { name: '恢复 v1 到草稿', exact: true })
    .click()
  await page
    .getByRole('alertdialog')
    .getByRole('button', { name: '取消', exact: true })
    .click()
  await page.getByRole('alertdialog').waitFor({ state: 'hidden' })
  assert.equal(await sheet.getByLabel('宽度（px）').inputValue(), '777')
  await sheet
    .getByRole('button', { name: '恢复 v1 到草稿', exact: true })
    .click()
  await acceptConfirmation('恢复到草稿')
  await sheet
    .getByText('v1 已恢复到草稿，发布后才会生效', { exact: true })
    .waitFor()
  assert.equal(await sheet.getByLabel('宽度（px）').inputValue(), '300')
  const beforeRestorePublish = await fetch(stableURL)
  await beforeRestorePublish.arrayBuffer()
  assert.ok(processorPaths.at(-1).includes('600x300'))
  await sheet.getByRole('button', { name: '发布新版本' }).click()
  await acceptConfirmation('确认发布')
  await sheet.getByText('v3 已发布，网关配置已生效').waitFor()
  const afterRestorePublish = await fetch(stableURL)
  await afterRestorePublish.arrayBuffer()
  assert.ok(processorPaths.at(-1).includes('300x300'))
  await sheet.getByRole('button', { name: '暂停样式', exact: true }).click()
  await sheet.getByRole('button', { name: '启用样式', exact: true }).waitFor()
  assert.equal((await fetch(stableURL)).status, 404)
  await sheet.getByRole('button', { name: '启用样式', exact: true }).click()
  await sheet.getByRole('button', { name: '暂停样式', exact: true }).waitFor()
  await page.screenshot({ path: path.join(temp, 'editor.png'), fullPage: true })
  await sheet.getByRole('button', { name: '返回样式列表' }).click()
  await page.waitForURL(address)
  await page.reload()
  await page.getByRole('heading', { name: '商品缩略图', exact: true }).waitFor()
  await page.screenshot({ path: path.join(temp, 'styles.png'), fullPage: true })
  await stopBackend()
  await startBackend()
  assert.equal(
    (logs.match(/初始管理员密码:/g) || []).length,
    1,
    'Restart must preserve credentials without printing them again'
  )
  await page.reload()
  await page.getByRole('heading', { name: '商品缩略图', exact: true }).waitFor()
  const restored = await fetch(stableURL)
  assert.equal(restored.status, 200)
  await restored.arrayBuffer()
  assert.ok(
    processorPaths.at(-1).includes('300x300'),
    'Active release not preserved on restart'
  )
  await page
    .getByRole('button', { name: '新建样式', exact: true })
    .first()
    .click()
  const advanced = page.getByRole('main')
  await advanced.getByLabel('样式标识', { exact: true }).fill('advanced')
  await advanced.getByLabel('显示名称', { exact: true }).fill('高级参数测试')
  await advanced.locator('summary').first().click()
  await advanced.getByLabel('样式源站').selectOption('assets')
  await advanced.getByLabel('水平对齐', { exact: true }).selectOption('left')
  await advanced.getByLabel('垂直对齐', { exact: true }).selectOption('top')
  await advanced.getByLabel('自动去边', { exact: true }).check()
  await advanced.getByLabel('去边容差', { exact: true }).fill('12')
  const tabs = advanced.getByRole('tablist', {
    name: '处理参数分类',
    exact: true,
  })
  const switchCategory = async (category) => {
    await tabs.getByRole('tab', { name: category, exact: true }).click()
    assert.equal(await advanced.getByRole('tabpanel').count(), 1)
    assert.equal(new URL(page.url()).hash, '')
  }
  await switchCategory('画面效果')
  await advanced
    .getByLabel('选择画面效果处理步骤', { exact: true })
    .selectOption('blur')
  const effects = advanced.locator('[data-slot="card"]').filter({
    has: page.getByRole('heading', { name: '画面效果', exact: true }),
  })
  await effects.getByRole('button', { name: '添加步骤', exact: true }).click()
  await effects.getByLabel('高斯模糊', { exact: true }).fill('6')
  await switchCategory('水印合成')
  await advanced
    .getByLabel('选择水印合成处理步骤', { exact: true })
    .selectOption('text')
  const overlays = advanced.locator('[data-slot="card"]').filter({
    has: page.getByRole('heading', { name: '水印合成', exact: true }),
  })
  await overlays.getByRole('button', { name: '添加步骤', exact: true }).click()
  await overlays
    .getByLabel('文字', { exact: true })
    .fill('中文水印 (a,b): 100%')
  await advanced
    .getByLabel('选择水印合成处理步骤', { exact: true })
    .selectOption('watermark')
  await overlays.getByRole('button', { name: '添加步骤', exact: true }).click()
  await overlays
    .getByLabel('水印完整 URL', { exact: true })
    .fill(`${originURL}/media/sample.png`)
  await switchCategory('画面效果')
  assert.equal(
    await effects.getByLabel('高斯模糊', { exact: true }).inputValue(),
    '6'
  )
  await advanced
    .getByLabel('选择画面效果处理步骤', { exact: true })
    .selectOption('sharpen')
  await effects.getByRole('button', { name: '添加步骤', exact: true }).click()
  await advanced
    .getByRole('button', { name: '上移步骤 4', exact: true })
    .click()
  await advanced.getByRole('button', { name: '保存草稿', exact: true }).click()
  await page.waitForURL('**/styles/advanced')
  await advanced.getByLabel('原图相对路径', { exact: true }).fill('/sample.png')
  await advanced
    .getByRole('button', { name: '预览已保存草稿', exact: true })
    .click()
  await advanced.getByRole('img', { name: '处理后的图片预览' }).waitFor()
  assert.ok(processorPaths.at(-1).includes('trim:12/fit-in/300x300/left/top/'))
  assert.ok(processorPaths.at(-1).includes('blur(6):text(b64:'))
  await page.reload()
  await switchCategory('画面效果')
  await advanced.getByLabel('高斯模糊', { exact: true }).waitFor()
  assert.equal(
    await advanced.getByLabel('高斯模糊', { exact: true }).inputValue(),
    '6'
  )
  await switchCategory('编码输出')
  await advanced.getByLabel('响应内容', { exact: true }).selectOption('meta')
  await switchCategory('色彩元数据')
  await advanced
    .getByLabel('选择色彩元数据处理步骤', { exact: true })
    .selectOption('blurhash')
  const metadata = advanced.locator('[data-slot="card"]').filter({
    has: page.getByRole('heading', { name: '色彩元数据', exact: true }),
  })
  await metadata.getByRole('button', { name: '添加步骤', exact: true }).click()
  await advanced.getByRole('button', { name: '保存草稿', exact: true }).click()
  await advanced.getByText('草稿已保存', { exact: true }).waitFor()
  await advanced.getByLabel('原图相对路径', { exact: true }).fill('sample.png')
  await advanced
    .getByRole('button', { name: '预览已保存草稿', exact: true })
    .click()
  await advanced.getByLabel('处理结果 JSON', { exact: true }).waitFor()
  assert.match(
    await advanced.getByLabel('处理结果 JSON', { exact: true }).innerText(),
    /test-hash/
  )
  await page.setViewportSize({ width: 390, height: 844 })
  await switchCategory('尺寸裁剪')
  assert.equal(
    await advanced.getByLabel('去边容差', { exact: true }).inputValue(),
    '12'
  )
  assert.ok(
    !(await page.evaluate(
      () => document.documentElement.scrollWidth > innerWidth
    )),
    'Full editor overflows on mobile'
  )
  await page.screenshot({
    path: path.join(temp, 'advanced-mobile.png'),
    fullPage: true,
  })
  await page.setViewportSize({ width: 1440, height: 1000 })
  await page.screenshot({
    path: path.join(temp, 'advanced-editor.png'),
    fullPage: true,
  })
  await advanced
    .getByRole('button', { name: '返回样式列表', exact: true })
    .click()
  await page.getByRole('link', { name: '网关设置', exact: true }).click()
  await page.getByRole('heading', { name: '网关设置', exact: true }).waitFor()
  assert.equal(await page.getByLabel('默认源站', { exact: true }).count(), 0)
  const settingsBounds = await contentBounds()
  assert.equal(settingsBounds.width, stylesBounds.width)
  assert.equal(settingsBounds.x, stylesBounds.x)
  assert.equal(
    await page.getByLabel('远程来源白名单', { exact: true }).inputValue(),
    `${originURL}/media/`
  )
  await page.getByRole('link', { name: '源站设置', exact: true }).click()
  assert.equal(
    (await fetch(`${apiURL}/sample.png?style=thumbnail`)).status,
    200
  )
  await page.getByRole('button', { name: '编辑源站 assets' }).click()
  assert.equal(
    await page
      .getByRole('dialog')
      .getByLabel('源站地址', { exact: true })
      .isDisabled(),
    false
  )
  await page.keyboard.press('Escape')
  await page.getByRole('button', { name: '暂停源站 assets' }).click()
  await page.getByText('已暂停', { exact: true }).waitFor()
  assert.equal((await fetch(`${apiURL}/sample.png`)).status, 404)
  assert.equal(
    (await fetch(`${apiURL}/sample.png?style=thumbnail`)).status,
    404
  )
  await page.getByRole('button', { name: '启用源站 assets' }).click()
  await page.getByText('已启用', { exact: true }).waitFor()
  await page.getByRole('button', { name: '退出登录', exact: true }).click()
  await page.getByRole('heading', { name: '欢迎回来' }).waitFor()
  await page.getByLabel('账号', { exact: true }).fill('admin')
  await page.getByLabel('密码', { exact: true }).fill(password)
  await page.getByRole('button', { name: '登录', exact: true }).click()
  await page.getByRole('heading', { name: '源站设置', exact: true }).waitFor()
  await page.setViewportSize({ width: 390, height: 844 })
  await page.getByRole('button', { name: 'Toggle Sidebar' }).click()
  await page.getByRole('dialog').waitFor()
  await page.keyboard.press('Escape')
  assert.ok(
    !(await page.evaluate(
      () => document.documentElement.scrollWidth > innerWidth
    )),
    'Mobile layout overflows'
  )
  assert.deepEqual(errors, [])
  console.log(
    'PASS: startup-generated administrator password, username login, shadcn confirmations with cancel/accept/Escape, independent styles without prerequisites, optional grouping, allowlist-only gateway settings, matching page widths, category tabs preserve parameters, draft preview, query style URL and absolute fetch URL, explicit style sources, immutable source/parameter snapshots, historical draft restore, style pause/resume, restart persistence, source pause/resume, responsive UI'
  )
  console.log(`Screenshots and temporary test database: ${temp}`)
} catch (err) {
  console.error(
    logs.replace(/初始管理员密码: .*/g, '初始管理员密码: [redacted]')
  )
  throw err
} finally {
  await browser?.close()
  await vite?.close()
  await stopBackend()
  await Promise.all([
    new Promise((resolve) => origin.close(resolve)),
    new Promise((resolve) => processor.close(resolve)),
  ])
}
