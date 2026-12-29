const { chromium } = require('playwright');
const assert = require('node:assert/strict');
(async () => {
  const browser = await chromium.launch();
  try {
    for (const width of [375, 768, 1440]) {
      const page = await browser.newPage({ viewport: {width, height: 900} });
      await page.context().grantPermissions(['clipboard-read','clipboard-write']);
      const errors = [];
      page.on('pageerror', error => errors.push(error.message));
      await page.goto('http://127.0.0.1:8080/');
      await page.keyboard.press('Tab');
      assert.equal(await page.evaluate(() => document.activeElement.getAttribute('href')), '#start');
      await page.keyboard.press('Enter');
      await page.waitForURL('**/#start');
      await page.goto('http://127.0.0.1:8080/');
      await page.evaluate(() => window.scrollTo({top:0,behavior:'instant'}));
      await page.screenshot({path: 'preview-' + width + '.png', fullPage: true});
      assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true);
      await page.getByRole('button', {name:'Copy prompt'}).click();
      assert.equal(await page.evaluate(() => navigator.clipboard.readText()), await page.locator('#prompt').textContent());
      await page.getByRole('button', {name:'Swift package'}).click();
      assert.match(await page.locator('#quick').innerText(), /--platform macos/);
      await page.locator('[data-preset="ci"]').click();
      assert.match(await page.locator('#preview').innerText(), /--all --skip-sim --preflight --ci --json/);
      await page.locator('[data-preset="plan"]').click();
      await page.locator('#scheme').fill('Orbit TV');
      assert.equal(await page.locator('#preview').innerText(), "apps-factory ship --scheme='Orbit TV'");
      assert.deepEqual(errors, []);
      await page.close();
    }
  } finally {
    await browser.close();
  }
})().catch(error => {console.error(error);process.exitCode=1;});
