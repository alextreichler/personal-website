const root = document.documentElement, toggle = document.getElementById('theme');
const label = () => { const next = root.dataset.theme === 'dark' ? 'Light' : 'Dark'; toggle.textContent = next; toggle.setAttribute('aria-label', `Switch to ${next.toLowerCase()} colors`); };
label();
toggle.onclick = () => { root.dataset.theme = root.dataset.theme === 'dark' ? 'light' : 'dark'; try { localStorage.setItem('theme', root.dataset.theme); } catch {} label(); };

// Models load only when asked for, in a frame that cannot reach this site
document.querySelectorAll('.viewer .open').forEach(b => b.onclick = () => {
  const v = b.closest('.viewer'), f = document.createElement('iframe');
  f.setAttribute('sandbox', 'allow-scripts allow-pointer-lock');
  f.allow = 'fullscreen'; f.title = v.dataset.title; f.src = v.dataset.src;
  v.classList.add('on'); v.replaceChildren(f); f.focus();
});

document.querySelectorAll('form[data-confirm]').forEach(f => f.onsubmit = () => confirm(f.dataset.confirm));

const toc = document.querySelector('.toc');
if (toc) {
  if (matchMedia('(max-width:900px)').matches) toc.open = false;
  const links = [...toc.querySelectorAll('a')], heads = links.map(a => document.getElementById(decodeURIComponent(a.hash.slice(1))));
  const update = () => {
    let k = 0; heads.forEach((h, i) => { if (h && h.getBoundingClientRect().top < 160) k = i; });
    if (innerHeight + scrollY >= document.body.scrollHeight - 4) k = heads.length - 1;
    links.forEach((a, i) => i === k ? a.setAttribute('aria-current', 'true') : a.removeAttribute('aria-current'));
  };
  addEventListener('scroll', update, { passive: true }); update();
}
