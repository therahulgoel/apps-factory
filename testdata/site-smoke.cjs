const { chromium } = require('playwright');
const assert = require('node:assert/strict');
(async () => {
  const browser = await chromium.launch();
  try {
    for (const width of [375, 768, 1440]) {
      const page = await browser.newPage({ viewport: {width, height: 900} });
      const errors = [];
      page.on('pageerror', error => errors.push(error.message));
      await page.goto('http://127.0.0.1:8080/');
      await page.screenshot({path: 'preview-' + width + '.png', fullPage: true});
      assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true);
      await page.getByRole('button', {name:'Swift package'}).click();
      assert.match(await page.locator('#quick').innerText(), /--platform macos/);
      await page.locator('#cmd').selectOption('ship');
      await page.locator('#scheme').fill('Orbit TV');
      assert.equal(await page.locator('#preview').innerText(), "apps-factory ship --scheme='Orbit TV'");
      assert.deepEqual(errors, []);
      await page.close();
    }
  } finally {
    await browser.close();
  }
})().catch(error => {console.error(error);process.exitCode=1;});
