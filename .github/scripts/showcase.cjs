const fs = require('node:fs');
const {execFileSync: run} = require('node:child_process');
const {validID, validate, listing} = require('../../website/wall.cjs');
const file = 'website/apps.json';
const repo = process.env.GITHUB_REPOSITORY;
const labels = ['showcase-approved','showcase-rejected'];

function parse(issue) {
  if (!issue.title.startsWith('[Showcase] ') || issue.pull_request) return null;
  const body = issue.body || '';
  const cli = /^\[Showcase\] App ([0-9]+)$/.exec(issue.title);
  const form = /### Public (?:App Store |app )link\s+([^\s]+)/i.exec(body);
  let url;
  if (form && /- \[x\] I maintain this app or have permission to submit it\./i.test(body)) {
    url = form[1];
  } else if (cli && body.includes('I confirm that this app uses Apps Factory and I have permission to feature it.') &&
      body.includes('https://apps.apple.com/app/id' + cli[1] + ' ')) {
    url = 'https://apps.apple.com/app/id' + cli[1];
  } else return null;
  const match = /^https:\/\/apps\.apple\.com\/(?:([a-z]{2})\/)?app\/(?:[^/?#\s]+\/)?id([0-9]+)\/?(?:[?#].*)?$/i.exec(url);
  if (!match || !validID(match[2])) return null;
  return {id:match[2],country:match[1]?.toLowerCase(),issue:issue.number};
}

function lookup(request, fetchJSON) {
  for (const country of request.country ? [request.country] : ['us','in']) {
    const data = fetchJSON('https://itunes.apple.com/lookup?id='+request.id+'&country='+country);
    const item = data.results.find(r=>String(r.trackId)===request.id && r.wrapperType==='software');
    if (item) return validate({...request,country,name:item.trackName,icon:item.artworkUrl100 || item.artworkUrl512});
  }
  return null;
}

function api(route, method='GET', fields) {
  return JSON.parse(run('gh',['api','--method',method,'repos/'+repo+'/'+route,...(fields?['--input','-']:[])],
    {input:fields && JSON.stringify(fields), encoding:'utf8',timeout:20000}));
}
function apple(url) {
  return JSON.parse(run('curl',['--fail','--silent','--show-error','--max-time','20','--retry','2',url],
    {encoding:'utf8',maxBuffer:4*1024*1024,env:{PATH:process.env.PATH}}));
}
function main(event) {
  if (!event.issue) {
    for (const name of labels) {
      const existing = api('labels?per_page=100');
      if (!existing.some(l=>l.name===name)) api('labels','POST',{name,color:name===labels[0]?'16834a':'b04032'});
    }
    return;
  }
  const issue=event.issue, route='issues/'+issue.number;
  const comment=body=>api(route+'/comments','POST',{body});
  const label=event.label?.name;
  const review=event.action==='labeled';
  if (review) {
    if (!labels.includes(label)) return;
    const user=api('collaborators/'+encodeURIComponent(event.sender.login)+'/permission');
    if (!['admin','write','maintain'].includes(user.permission)) throw Error('Reviewer needs write access');
    const current=api(route);
    if (current.state!=='open' || current.body!==issue.body || current.title!==issue.title ||
        !current.labels.some(l=>l.name===label) || current.labels.some(l=>l.name!==label && labels.includes(l.name))) {
      throw Error('Issue changed or conflicting decisions. Review and reapply one label.');
    }
    if (label===labels[1]) {
      api(route,'PATCH',{state:'closed',state_reason:'not_planned'});
      return;
    }
  }
  const request=parse(issue);
  const app=request && lookup(request,apple);
  if (!app) {
    comment('Could not match this submission to a public app. Use the showcase form with the full App Store link for your country and confirm permission. After correcting the issue, ask a maintainer to reapply the approval label.');
    if (review) throw Error('Invalid submission');
    return;
  }
  if (!review) {
    const safeName=app.name.replace(/[^\p{L}\p{N} ._-]/gu,' ');
    comment('Apple listing found for **'+safeName+'** ('+app.country.toUpperCase()+'). [View the listing]('+listing(app)+'). A maintainer will review this submission.');
    return;
  }
  fs.writeFileSync(process.env.RUNNER_TEMP+'/approved.json',JSON.stringify(app));
  fs.appendFileSync(process.env.GITHUB_OUTPUT,'publish=true\n');
}
function merge(app, apps) {
  validate(app);
  return apps.some(a=>a.id===app.id) ? apps : [app,...apps];
}
if (require.main===module) {
  if (process.argv[2]==='merge') {
    const apps=merge(JSON.parse(fs.readFileSync(process.argv[3],'utf8')),JSON.parse(fs.readFileSync(file,'utf8')));
    fs.writeFileSync(file,JSON.stringify(apps,null,2)+'\n');
  } else main(JSON.parse(fs.readFileSync(process.env.GITHUB_EVENT_PATH,'utf8')));
}
module.exports={parse,lookup,main,merge};
