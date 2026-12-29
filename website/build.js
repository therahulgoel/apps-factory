// Publish the same guide when GitHub Pages serves the main branch at its root.
const fs = require('node:fs');
const path = require('node:path');
const site = path.join(__dirname,'index.html');
const original = fs.readFileSync(site,'utf8');
const wall = require('./wall.cjs').render(require('./apps.json'));
const region = /<!-- approved apps -->[\s\S]*?<!-- end approved apps -->/;
if (!region.test(original)) throw Error('Missing app wall markers');
const source = original.replace(region, () => '<!-- approved apps -->\n' + wall + '<!-- end approved apps -->');
if (source !== original) {
  if (process.argv.includes('--check')) throw Error('Refresh the Wall of Apps with node website/build.js');
  fs.writeFileSync(site, source);
}
const root = '<!-- Generated from website/index.html by node website/build.js -->\n' +
  source.replace(/(href|src)="(mark\.svg|stack\.svg|styles\.css|app\.js)"/g, '$1="website/$2"');
const target = path.join(__dirname,'..','index.html');
if (process.argv.includes('--check')) {
  if (fs.readFileSync(target,'utf8') !== root) throw Error('Run node website/build.js to refresh index.html');
} else {
  fs.writeFileSync(target,root);
}

if (process.argv.includes('--standalone')) {
  const read = name => fs.readFileSync(path.join(__dirname,name), 'utf8');
  const standalone = source
    .replace(/(href|src)="(mark|stack)\.svg"/g, (_, attr, name) =>
      attr + '="data:image/svg+xml;base64,' + Buffer.from(read(name + '.svg')).toString('base64') + '"')
    .replace('<link rel="stylesheet" href="styles.css">', () => '<style>' + read('styles.css') + '</style>')
    .replace('<script src="app.js" defer></script>', '')
    .replace('</body>', () => '<script>' + read('app.js') + '</script></body>');
  const dir = path.join(__dirname,'..','dist');
  fs.mkdirSync(dir,{recursive:true});
  fs.writeFileSync(path.join(dir,'apps-factory-guide.html'),standalone);
}
