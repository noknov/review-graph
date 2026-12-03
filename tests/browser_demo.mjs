import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { once } from 'node:events';
import path from 'node:path';
import { createInterface } from 'node:readline';
import { chromium } from 'playwright';

const root = path.resolve(import.meta.dirname, '..');
const binary = process.env.REVIEWGRAPH_BIN ?? path.join(root, 'review-graph');
const server = spawn(binary, ['serve', '--demo'], {
  cwd: root, stdio: ['ignore', 'pipe', 'inherit'],
});
const exited = once(server, 'exit');
const output = createInterface({ input: server.stdout });
let browser;
try {
  const url = await Promise.race([
    once(output, 'line').then(([line]) => line),
    exited.then(([status]) => { throw new Error(`ReviewGraph exited with ${status}`); }),
  ]);
  assert.match(url, /^http:\/\/127\.0\.0\.1:/);
  browser = await chromium.launch({ executablePath: process.env.CHROMIUM });
  const page = await browser.newPage({ viewport: { width: 1440, height: 1024 } });
  const errors = [];
  const requests = [];
  page.on('pageerror', error => errors.push(String(error)));
  page.on('request', request => requests.push(request.url()));
  await page.goto(url);
  await page.getByText('Read-only review').waitFor();
  const block = page.locator('[data-block]').first();
  assert.equal(await block.locator('[data-note]').getAttribute('open'), null);
  assert(await block.locator('.codewrap').isVisible());
  await block.getByText('Explanation', { exact: true }).click();
  await block.getByText('Creating an order now requires', { exact: false }).waitFor();
  assert.deepEqual(await block.locator('.block-tag').allTextContents(), ['Create order', 'Cancel order']);
  assert.equal(await block.locator('.line .block-tag').count(), 0);
  const code = await block.locator('.codewrap').innerText();

  await page.getByRole('button', { name: /^Cancel order/ }).click();
  await block.getByText('Cancellation now goes through', { exact: false }).waitFor();
  assert.equal(await block.locator('.rationale').count(), 1);
  assert.equal(await block.locator('.codewrap').innerText(), code);
  assert.equal(await page.locator('input, textarea, [contenteditable]').count(), 0);
  assert.equal(await page.getByRole('button', { name: /accept|question|export/i }).count(), 0);

  await page.getByRole('button', { name: /^All requirements/ }).click();
  const sourceFolder = page.locator('details[data-folder="src"]');
  const permissionFile = sourceFolder.getByRole('button', { name: /permissions.py/ });
  await sourceFolder.locator('summary').first().click();
  assert.equal(await permissionFile.isVisible(), false);
  await sourceFolder.locator('summary').first().click();
  assert(await permissionFile.isVisible());
  const panel = page.locator('#paths');
  const bounds = await panel.boundingBox();
  assert(bounds.width > 1000);
  assert(bounds.y >= (await page.locator('main').boundingBox()).height);
  assert.equal(await panel.locator('[data-node]').count(), 7);
  await panel.getByRole('button', { name: 'Fit' }).click();
  await panel.getByRole('button', { name: 'permissions.py' }).click();
  assert(await panel.isVisible());
  await page.getByRole('heading', { name: 'src/permissions.py' }).waitFor();
  await page.getByText('Jump to symbol').click();
  await page.locator('[data-symbol]').first().click();
  assert.match(await page.locator('.highlight').innerText(), /def require_owner/);
  await page.getByRole('button', { name: 'Before' }).click();
  assert.match(await page.locator('.full').innerText(), /def require_owner/);
  assert.deepEqual(errors, []);
  assert.deepEqual(requests, [url]);

  const offline = await browser.newPage({ viewport: { width: 390, height: 844 } });
  const demoURL = 'http://reviewgraph-offline.invalid/';
  await offline.route('**/*', route => route.request().url() === demoURL
    ? route.fulfill({ path: path.join(root, 'examples/demo/demo.html'), contentType: 'text/html' })
    : route.abort());
  await offline.goto(demoURL);
  await offline.getByText('Read-only review').waitFor();
  assert.equal(await offline.locator('#navigation').isVisible(), false);
  assert(await offline.locator('#graph [data-node]').first().isVisible());
  await offline.getByRole('button', {name:'Close graph'}).click();
  assert.equal(await offline.locator('#paths').isVisible(), false);
  await offline.getByRole('button', {name:'Execution graph'}).click();
  assert(await offline.locator('#paths').isVisible());
  await offline.getByRole('button', {name:'Navigation'}).click();
  await offline.getByRole('button', { name: /^Cancel order/ }).click();
  await offline.getByText('Explanation', {exact:true}).first().click();
  await offline.getByText('Cancellation now goes through', { exact: false }).waitFor();
  assert.equal(await offline.evaluate(() => document.documentElement.scrollWidth), 390);
  console.log('Browser flow passed: block rationale, requirement scope, graph navigation, source and offline rendering.');
} finally {
  if (!server.killed && server.exitCode === null) server.kill();
  try {
    await exited;
  } finally {
    await browser?.close();
  }
}
