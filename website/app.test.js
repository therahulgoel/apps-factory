const {test} = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const path = require('node:path');
const html = fs.readFileSync(path.join(__dirname, 'index.html'), 'utf8');
const js = fs.readFileSync(path.join(__dirname, 'app.js'), 'utf8');
test('local links, anchors, ids and examples', () => {
  const ids = [...html.matchAll(/\bid="([^"]+)"/g)].map(m => m[1]);
  assert.equal(new Set(ids).size, ids.length);
  for (const [,src] of html.matchAll(/(?:href|src)="([^"]+)"/g)) {
    if (src.startsWith('mailto:') || src.startsWith('https:') || src==='#') continue;
    assert.ok(src.startsWith('#') ? ids.includes(src.substring(1)) : fs.existsSync(path.join(__dirname, src)), src);
  }
  for (const [,id] of html.matchAll(/data-copy="([^"]+)"/g)) assert.ok(ids.includes(id));
  assert.ok(JSON.parse(html.match(/id="manifest">([^<]+)/)[1]).apps.mobile);
});
test('command generation respects hidden options and shell quotes', () => {
  const nodes = {};
  const fields = [];
  const labels = [];
  for (const [,id] of html.matchAll(/\bid="([^"]+)"/g)) nodes[id] = {id,value:'',textContent:''};
  for (const [,list,tag,id] of html.matchAll(/<label(?: data-for="([^"]*)")?>[^<]*<(input[^>]*?|select) id="([^"]+)"/g)) {
    const field = nodes[id];
    field.type = tag.includes('checkbox') ? 'checkbox' : 'text';
    const label = {firstElementChild:field,dataset:{for:list}};
    field.closest = () => label.hidden;
    if (list) labels.push(label);
    fields.push(field);
  }
  nodes.controls.elements = fields;
  nodes.cmd.value = 'verify';
  const context = {document:{getElementById:id=>nodes[id],querySelectorAll:q=>q==='[data-for]'?labels:[]}};
  vm.runInNewContext(js,context);
  assert.equal(nodes.quick.textContent, 'apps-factory verify --all');
  context.chooseFlow('existing');
  assert.match(nodes.quick.textContent, /--scheme Orbit/);
  context.chooseFlow('multi');
  assert.equal(nodes.quick.textContent, 'apps-factory verify --all');
  function preview() {context.update();return nodes.preview.textContent;}
  assert.equal(preview(),'apps-factory verify');
  nodes.scheme.value="John's App";
  nodes.json.checked=true;
  assert.equal(preview(),"apps-factory verify --scheme='John'\\''s App' --json");
  nodes.all.checked=true;
  assert.equal(preview(),'apps-factory verify --all --json');
  nodes.cmd.value='ship';
  assert.doesNotMatch(preview(),/--all|--execute|--upload/);
  nodes.cmd.value='detect';
  assert.equal(preview(),'apps-factory detect --json');
  context.selectPreset('ci');
  assert.equal(preview(),'apps-factory verify --all --skip-sim --preflight --ci --json');
  context.selectPreset('local');
  assert.equal(preview(),'apps-factory verify --skip-tests --skip-sim');
  context.selectPreset('plan');
  assert.equal(preview(),'apps-factory ship');
  context.selectPreset('reset');
  nodes.device.value='iPhone 16';
  nodes.os.value='latest';
  assert.equal(preview(),"apps-factory verify --device='iPhone 16' --os=latest");
  nodes.platform.value='macos';
  assert.equal(preview(),'apps-factory verify --platform=macos');
  context.selectPreset('shots');
  assert.match(preview(), /screenshots --locale=en-US --appearance='light,dark' --store/);
  context.selectPreset('discover');
  assert.equal(preview(),'apps-factory init --discover');
  context.selectPreset('reset');
  nodes.cmd.value='submit';
  assert.match(preview(), /^Enter /);
  nodes.app.value='mobile';nodes.version.value='1.0';nodes.build.value='42';
  assert.equal(preview(),'apps-factory submit --app=mobile --version=1.0 --build=42');
  for (const cmd of ['release','sync','ship','distribute']) {
    nodes.cmd.value=cmd; nodes.group.value='QA';
    assert.doesNotMatch(preview(),/--execute/);
  }
  for (const key of ['sample','existing','new','multi','package']) {
    context.chooseFlow(key);
    assert.match(nodes.quick.textContent,/apps-factory verify/);
  }
});
test('maintainer links and observed example are accessible without scripts', () => {
  for (const link of ['https://www.linkedin.com/in/therahulgoel/','https://x.com/therahulgoel','mailto:therahulgoel@gmail.com']) {
    assert.ok(html.includes('href="' + link + '"'));
  }
  const report = JSON.parse(html.match(/id="excerpt">([^<]+)/)[1]);
  assert.equal(report.tests,'skipped');
  assert.equal(report.preflight.warnings,2);
  assert.equal(report.success,true);
});
test('developer guide matches the Orbit fixture and covers every CLI command', () => {
  const fixture = JSON.parse(fs.readFileSync(path.join(__dirname,'../testdata/Orbit/screens.json'),'utf8'));
  assert.deepEqual(JSON.parse(html.match(/id="screen-data">([^<]+)/)[1]),fixture);
  const usage = fs.readFileSync(path.join(__dirname,'../main.go'),'utf8').split('const usage = `')[1].split('`')[0];
  for (const [,command] of usage.matchAll(/^  (\w+)\s+/gm)) {
    assert.ok(html.includes('apps-factory '+command) || html.includes('>'+command+'</option>'),command);
  }
  for (const [,example] of html.matchAll(/<pre[^>]*>([^<]*)<\/pre>/g)) assert.doesNotMatch(example,/--execute/);
  assert.match(html,/id="architecture"/);
  assert.match(html,/id="why"/);
});
test('showcase offers a copyable app ID command without a submission tile', () => {
  const template = 'showcase.yml';
  const link = 'https://github.com/therahulgoel/apps-factory/issues/new?template=' + template;
  const section = html.match(/<section [^>]*id="showcase"[^>]*>([\s\S]*?)<\/section>/)[1];
  assert.doesNotMatch(section, /Submit yours|add-icon/);
  assert.ok(section.includes(link));
  assert.ok(section.includes('apps-factory apps wall submit --app "APP_ID" --confirm'));
  assert.match(section,/data-copy="wall-command"/);
  assert.match(section, /Wall of Apps/);
  assert.match(section, /Sample app/);
  const form = fs.readFileSync(path.join(__dirname,'../.github/ISSUE_TEMPLATE',template),'utf8');
  assert.match(form, /submission is public/);
  for (const field of ['app-name','link','platforms','workflow','permission']) assert.ok(form.includes('id: ' + field));
  assert.match(form,/id: permission[\s\S]+required: true/);
});

test('wall validates CLI and form consent and ignores unrelated issues', () => {
  const {parse} = require('../.github/scripts/showcase.cjs');
  const issue = {number:12,title:'[Showcase] App 123',body:'Please review https://apps.apple.com/app/id123 for the Wall of Apps. I confirm that this app uses Apps Factory and I have permission to feature it.'};
  assert.equal(parse(issue).id,'123');
  assert.equal(parse({...issue,body:'https://apps.apple.com/app/id123'}),null);
  assert.equal(parse({...issue,title:'[Showcase] App 1234'}),null);
  const form={number:7,title:'[Showcase] Test',body:'### Public App Store link\r\n\r\nhttps://apps.apple.com/in/app/test/id987?x=y\r\n\r\n- [x] I maintain this app or have permission to submit it.'};
  assert.deepEqual(parse(form),{issue:7,country:'in',id:'987'});
  assert.equal(parse({...form,body:form.body.replace('apps.apple.com','example.org')}),null);
  assert.equal(parse({...form,body:form.body.replace('[x]','[ ]')}),null);
});

test('wall selects only matching Apple results and safely renders each app once', () => {
  const {lookup,merge} = require('../.github/scripts/showcase.cjs');
  const {render} = require('./wall.cjs');
  const item={wrapperType:'software',trackId:123,trackName:'A & <B>',artworkUrl100:'https://is1-ssl.mzstatic.com/image/thumb/icon.jpg'};
  const app = lookup({id:'123',issue:7},url=>({results:url.endsWith('country=in')?[item]:[]}));
  assert.equal(app.country,'in');
  assert.equal(lookup({id:'42',issue:7},()=>({results:[item]})),null);
  assert.equal(merge(app,[app]).length,1);
  assert.match(render([app]), /A &amp; &lt;B&gt;/);
  assert.match(render([app]), /https:\/\/apps.apple.com\/in\/app\/id123/);
  assert.throws(()=>render([app,app]));
  assert.throws(()=>render([{...app,icon:'https://example.org/x.png'}]));
});
