'use strict';
const byId = id => document.getElementById(id);
const flows = {
  existing: ['Start with your Xcode project', byId('guide').textContent,
    'cd ~/Developer/Orbit &&\napps-factory doctor &&\napps-factory detect &&\napps-factory verify --scheme Orbit'],
  new: ['Create an app in Xcode', 'Choose File → New → Project, select an App template and include a test target. Save the app and share its scheme. The CLI uses your Xcode project. The init command only creates configuration files.',
    'cd ~/Developer/MyApp &&\napps-factory doctor &&\napps-factory verify --scheme MyApp --skip-tests &&\napps-factory verify --scheme MyApp'],
  multi: ['Configure each app once', 'Run init only if you have no manifest. Edit the app keys, directories, platforms and shared schemes in TextEdit. Save and quit that window to continue. See the example in Reference. Then verify every configured app.',
    'cd ~/Developer/OrbitSuite &&\n( [ -f apps-factory.json ] || apps-factory init ) &&\nopen -W -n -a TextEdit apps-factory.json &&\napps-factory apps &&\napps-factory verify --all --preflight --skip-sim'],
  package: ['Run a Swift package on macOS', 'Point the CLI at the directory containing Package.swift. Tests run on the host Mac with a fresh scratch directory. Use an Xcode app project to run simulator tests or make an archive.',
    'cd ~/Developer/OrbitKit &&\napps-factory verify --platform macos --json']
};
function chooseFlow(key) {
  document.querySelectorAll('[data-flow]').forEach(b => b.setAttribute('aria-pressed', String(b.dataset.flow === key)));
  const [title, guide, code] = flows[key];
  byId('flowtitle').textContent = title;
  byId('guide').textContent = guide;
  byId('quick').textContent = code;
}
document.querySelectorAll('[data-flow]').forEach(b => b.onclick = () => chooseFlow(b.dataset.flow));
chooseFlow('existing');
function quote(s) {
  return /^[a-zA-Z0-9_./-]+$/.test(s) ? s : "'" + s.replaceAll("'", "'\\''") + "'";
}
const presets = {
  local: {cmd:'verify', 'skip-tests':true, 'skip-sim':true},
  ci: {cmd:'verify', all:true, ci:true, json:true, preflight:true, 'skip-sim':true},
  plan: {cmd:'ship'},
  reset: {cmd:'verify'}
};
function selectPreset(name) {
  const values = presets[name];
  for (const field of byId('controls').elements) {
    if (field.type === 'checkbox') field.checked = !!values[field.id];
    else if (field.id !== 'dir' || name === 'reset') field.value = values[field.id] || (field.id === 'dir' ? '.' : '');
  }
  update();
}
document.querySelectorAll('[data-preset]').forEach(b => b.onclick = () => selectPreset(b.dataset.preset));
function update() {
  const cmd = byId('cmd').value;
  const all = ['verify','preflight','clean'].includes(cmd) && byId('all').checked;
  const args = ['apps-factory',cmd];
  document.querySelectorAll('[data-for]').forEach(label => {
    const id = label.firstElementChild.id;
    label.hidden = !label.dataset.for.split(' ').includes(cmd) ||
      (all && ['app','platform','scheme','metadata','device'].includes(id)) ||
      (['device','os','udid','all-devices'].includes(id) && (all || byId('platform').value === 'macos')) ||
      (id==='device' && !!byId('udid').value.trim()) ||
      (id==='udid' && !!byId('device').value.trim()) ||
      (id==='all-devices' && (byId('skip-sim').checked || !!byId('udid').value.trim()));
  });
  for (const input of byId('controls').elements) {
    if (input.id === 'cmd' || input.closest('[hidden]')) continue;
    if (input.type === 'checkbox') {
      if (input.checked) args.push('--' + input.id);
    } else if (input.value.trim() && !(input.id === 'dir' && input.value.trim() === '.')) {
      args.push('--' + input.id + '=' + quote(input.value.trim()));
    }
  }
  byId('preview').textContent = args.join(' ');
  byId('note').textContent = ({
    clean: 'Deletes completed run folders, including archives and screenshots. Save anything you need first.',
    ship: 'This shows the plan only. It cannot archive or upload without --execute.',
    init: 'Creates a manifest and sample metadata. Existing manifests are preserved.',
    verify: [
      all && 'Requires a configured apps-factory.json.',
      byId('isolate').checked && 'Isolation checks committed HEAD only.',
      byId('strict').checked && 'Strict checks require metadata.',
      byId('skip-tests').checked && 'Tests will be skipped.',
      byId('skip-sim').checked && 'Screenshots are off.',
      'Any failed app makes this command exit nonzero.'
    ].filter(Boolean).join(' '),
    preflight: 'Strict mode requires metadata and treats warnings as errors.'
  })[cmd] || 'Run from your terminal with apps-factory on PATH.';
}
byId('controls').oninput = update;
byId('controls').onsubmit = e => e.preventDefault();
update();
document.querySelectorAll('[data-copy]').forEach(button => {
  const original = button.textContent;
  button.setAttribute('aria-live', 'polite');
  let timer;
  button.onclick = async () => {
    clearTimeout(timer);
    const node = byId(button.dataset.copy);
    try {
      await navigator.clipboard.writeText(node.textContent);
      button.textContent = 'Copied';
    } catch {
      const range = document.createRange();
      range.selectNodeContents(node);
      const selection = window.getSelection();
      selection.removeAllRanges();
      selection.addRange(range);
      button.textContent = 'Text selected';
    }
    timer = setTimeout(() => {button.textContent = original;}, 2000);
  };
});
