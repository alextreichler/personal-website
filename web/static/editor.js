const area = document.getElementById('content');
const key = area.dataset.draft;
let mde = null;
// The editor comes from a CDN. Without it, the plain text box still works.
if (window.EasyMDE) mde = new EasyMDE({ element: area, spellChecker: false, autoDownloadFontAwesome: false, minHeight: '320px', autosave: key ? { enabled: true, uniqueId: key, delay: 1000 } : undefined });
const insert = document.getElementById('model-insert');
if (insert) insert.onclick = () => {
  const text = `\n\n{{model:${document.getElementById('model-pick').value}}}\n\n`;
  if (mde) { mde.codemirror.replaceSelection(text); mde.codemirror.focus(); }
  else { area.setRangeText(text, area.selectionStart, area.selectionEnd, 'end'); area.focus(); }
};
