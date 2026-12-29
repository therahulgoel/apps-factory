'use strict';
const byId = id => document.getElementById(id);
const flows = {
  sample: ['Try the included Orbit app', 'From the apps-factory checkout, build the sample without signing or launching a simulator. This checks compilation and runs offline checks. Test results will say skipped.', 'apps-factory verify --dir testdata/Orbit --scheme Orbit --platform ios --skip-tests --skip-sim --preflight'],
  existing: ['Start with your Xcode project', 'Use the directory containing your workspace or project. Share your scheme in Xcode and install a matching simulator runtime. No manifest is required.',
    'cd ~/Developer/Orbit &&\napps-factory doctor &&\napps-factory detect &&\napps-factory verify --scheme Orbit'],
  new: ['Create an app in Xcode', 'Choose File → New → Project, select an App template and include a test target. Save the app and share its scheme. The CLI uses your Xcode project. The init command only creates configuration files.',
    'cd ~/Developer/MyApp &&\napps-factory doctor &&\napps-factory verify --scheme MyApp --skip-tests &&\napps-factory verify --scheme MyApp'],
  multi: [byId('flowtitle').textContent, byId('guide').textContent, 'apps-factory verify --all'],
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
chooseFlow('multi');
function quote(s) {
  return /^[a-zA-Z0-9_./-]+$/.test(s) ? s : "'" + s.replaceAll("'", "'\\''") + "'";
}
const presets = {
  discover: {cmd:'init', discover:true},
  shots: {cmd:'screenshots', locale:'en-US', appearance:'light,dark', store:true},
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
  update(true);
}
document.querySelectorAll('[data-preset]').forEach(b => b.onclick = () => selectPreset(b.dataset.preset));
let previousCommand;
function update(preset = false) {
  const cmd = byId('cmd').value;
  if (previousCommand && previousCommand !== cmd && preset !== true) {
    for (const id of ['all','testflight','wait','bump']) byId(id).checked = false;
  }
  previousCommand = cmd;
  const all = ['verify','preflight','clean','doctor','ship','screenshots'].includes(cmd) && byId('all').checked;
  const args = ['apps-factory',cmd];
  document.querySelectorAll('[data-for]').forEach(label => {
    const id = label.firstElementChild.id;
    label.hidden = !label.dataset.for.split(' ').includes(cmd) ||
      (all && ['app','platform','scheme','metadata','device','build','export-options'].includes(id)) ||
      (id==='wait' && cmd==='ship' && !byId('testflight').checked) ||
      (id==='build' && cmd==='ship' && byId('bump').checked) ||
      (id==='bump' && !all && !!byId('build').value.trim()) ||
      (['device','os','udid','all-devices'].includes(id) && (all || byId('platform').value === 'macos')) ||
      (id==='device' && !!byId('udid').value.trim()) ||
      (id==='udid' && !!byId('device').value.trim()) ||
      (id==='all-devices' && ((cmd==='verify' && byId('skip-sim').checked) || !!byId('udid').value.trim()));
  });
  for (const input of byId('controls').elements) {
    if (input.id === 'cmd' || input.closest('[hidden]')) continue;
    if (input.type === 'checkbox') {
      if (input.checked) args.push('--' + input.id);
    } else if (input.value.trim() && !(input.id === 'dir' && input.value.trim() === '.')) {
      args.push('--' + input.id + '=' + quote(input.value.trim()));
    }
  }
  const needs = [];
  const storeCommands = ['auth','status','sync','submit','distribute','release'];
  if (storeCommands.includes(cmd) || (cmd==='ship' && !all && byId('testflight').checked)) needs.push('app');
  if (['distribute','sync','submit','release'].includes(cmd)) needs.push('version');
  if (['distribute','submit','release'].includes(cmd)) needs.push('build');
  if (cmd==='distribute') needs.push('group');
  if (cmd==='status' && (byId('wait').checked || byId('build').value.trim())) needs.push('version','build');
  const missing = needs.filter(k => !byId(k).value.trim());
  const warning = missing.length ? 'Enter ' + missing.join(', ') + ' to generate this command.' :
    cmd==='screenshots' && !all && byId('platform').value==='macos' ? 'Select iOS or tvOS for simulator screenshots.' : '';
  byId('preview').textContent = warning || args.join(' ');
  document.querySelectorAll('[data-copy="preview"]').forEach(button => {button.disabled = !!warning;});
  byId('note').textContent = ({
    screenshots: 'Runs the app on a simulator without running tests. Use the named screen plan for sample data and deep links.',
    auth: 'Reads the app record from Apple using your local team key. No credentials are entered here.',
    agents: 'Creates AGENTS.md only when it does not exist.',
    status: 'Contacts Apple. Supply a version and build number to track an exact upload.',
    sync: 'Preview only. Supply metadata_file in your manifest, a metadata file or a localized PNG folder. Execution requires Fastlane.',
    distribute: 'Preview only. Select an existing group and an exact processed build.',
    submit: 'Preview only. Execution requests App Review through Fastlane.',
    release: 'Preview only. Execution can make an approved version public.',
    clean: 'Deletes completed run folders, including archives and screenshots. Save anything you need first.',
    ship: 'Plan only. Review the app, signing team and build number in Terminal before authorizing a release.',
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

// Wall of Apps browser submission form (opens a pre-filled public GitHub issue)
const wallForm = byId('wall-form');
if (wallForm && typeof window !== 'undefined') {
  wallForm.onsubmit = e => {
    e.preventDefault();
    const id = byId('wall-id').value.trim();
    const status = byId('wall-status');
    if (!/^[1-9][0-9]{0,18}$/.test(id)) {
      if (status) status.textContent = 'Enter a numeric App Store ID (e.g. 6774886246).';
      return;
    }
    const title = '[Showcase] App ' + id;
    const body = 'Please review https://apps.apple.com/app/id' + id + ' for the Wall of Apps. I confirm that this app uses Apps Factory and I have permission to feature it.';
    const url = 'https://github.com/therahulgoel/apps-factory/issues/new?title=' + encodeURIComponent(title) + '&body=' + encodeURIComponent(body);
    if (status) status.textContent = 'Opening pre-filled GitHub issue for App ' + id + '…';
    window.open(url, '_blank', 'noopener,noreferrer');
  };
}

// A bookmarked walkthrough should open even when it starts collapsed.
function openWalkthrough() {
  const panel = byId(location.hash.slice(1));
  if (panel && panel.tagName === 'DETAILS') {
    panel.open = true;
    panel.scrollIntoView({block: 'start'});
  }
}
if (typeof window !== 'undefined') {
  window.addEventListener('hashchange', openWalkthrough);
  window.addEventListener('load', openWalkthrough);
  document.querySelectorAll('a[href^="#"]').forEach(link => {
    link.addEventListener('click', () => {
      if (link.hash === location.hash) openWalkthrough();
    });
  });
}
