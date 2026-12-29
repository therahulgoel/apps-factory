'use strict';
const byId = id => document.getElementById(id);
const install = 'mkdir -p "$HOME/.local/bin"\ngo build -o "$HOME/.local/bin/apps-factory" .\nexport PATH="$HOME/.local/bin:$PATH"\n\n';
const flows = {
  existing: ['Start with your Xcode project', byId('guide').textContent,
    'cd ~/Developer/Orbit\napps-factory doctor\napps-factory detect\napps-factory verify --scheme Orbit'],
  new: ['Create an app in Xcode', 'Choose File → New → Project, select an App template and include a test target. Save the app and share its scheme. The CLI uses your Xcode project. The init command only creates configuration files.',
    'cd ~/Developer/MyApp\napps-factory doctor\napps-factory verify --scheme MyApp --skip-tests\napps-factory verify --scheme MyApp'],
  multi: ['Configure each app once', 'Run init only if you have no manifest. Edit the generated app keys, directories, platforms and shared schemes. See the example in Reference. Then verify every configured app.',
    'cd ~/Developer/OrbitSuite\n[ -f apps-factory.json ] || apps-factory init\n# Edit and save the manifest before continuing\nvi apps-factory.json\napps-factory apps\napps-factory verify --all --preflight --skip-sim'],
  package: ['Run a Swift package on macOS', 'Point the CLI at the directory containing Package.swift. Tests run on the host Mac with a fresh scratch directory. Use an Xcode app project to run simulator tests or make an archive.',
    'cd ~/Developer/OrbitKit\napps-factory verify --platform macos --json']
};
function chooseFlow(key) {
  document.querySelectorAll('[data-flow]').forEach(b => b.setAttribute('aria-pressed', String(b.dataset.flow === key)));
  const [title, guide, code] = flows[key];
  byId('flowtitle').textContent = title;
  byId('guide').textContent = guide;
  byId('quick').textContent = install + code;
}
document.querySelectorAll('[data-flow]').forEach(b => b.onclick = () => chooseFlow(b.dataset.flow));
chooseFlow('existing');
function quote(s) {
  return /^[a-zA-Z0-9_./-]+$/.test(s) ? s : "'" + s.replaceAll("'", "'\\''") + "'";
}
function update() {
  const cmd = byId('cmd').value;
  const all = ['verify','preflight','clean'].includes(cmd) && byId('all').checked;
  const args = ['apps-factory',cmd];
  document.querySelectorAll('[data-for]').forEach(label => {
    const id = label.firstElementChild.id;
    label.hidden = !label.dataset.for.split(' ').includes(cmd) ||
      (all && ['app','platform','scheme','metadata','device'].includes(id)) ||
      (id === 'device' && byId('platform').value === 'macos');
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
    verify: 'Isolation uses committed HEAD. Strict checks require metadata. The CLI exits nonzero if any app fails.',
    preflight: 'Strict mode requires metadata and treats warnings as errors.'
  })[cmd] || 'Run from your terminal with apps-factory on PATH.';
}
byId('controls').oninput = update;
byId('controls').onsubmit = e => e.preventDefault();
update();
document.querySelectorAll('[data-copy]').forEach(button => {
  button.onclick = async () => {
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
      button.textContent = 'Press ⌘C';
    }
    setTimeout(() => {button.textContent = 'Copy';}, 2000);
  };
});
