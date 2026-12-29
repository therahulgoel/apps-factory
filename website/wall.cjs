const validID = id => typeof id === 'string' && /^[1-9][0-9]{0,18}$/.test(id);

function validate(app) {
  if (!validID(app.id) || typeof app.name !== 'string' || !app.name.trim() || app.name.length > 160 ||
      /[\x00-\x1f\x7f]/.test(app.name) ||
      typeof app.icon !== 'string' || !/^https:\/\/is[0-9]+(?:-ssl)?\.mzstatic\.com\/image\/[a-zA-Z0-9_.%~/-]+$/.test(app.icon) ||
      !/^[a-z]{2}$/.test(app.country) || !Number.isSafeInteger(app.issue) || app.issue < 1) {
    throw Error('Invalid showcase metadata');
  }
  return app;
}
function listing(app) {
  return 'https://apps.apple.com/' + app.country + '/app/id' + app.id;
}
function render(apps) {
  const ids = new Set();
  return apps.map(app => {
    validate(app);
    if (ids.has(app.id)) throw Error('Duplicate showcase ID');
    ids.add(app.id);
    const name = app.name.replaceAll('&','&amp;').replaceAll('<','&lt;').replaceAll('>','&gt;');
    return '<li><a href="' + listing(app) + '"><img loading="lazy" width="72" height="72" alt="" src="' +
      app.icon + '"><span>' + name + '</span></a></li>\n';
  }).join('');
}
module.exports = {validID, validate, listing, render};
