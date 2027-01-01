const root = document.documentElement, wood = document.getElementById('wood');
const label = () => { const next = root.dataset.wood === 'walnut' ? 'Maple' : 'Walnut'; wood.textContent = next; wood.setAttribute('aria-label', `Switch to ${next.toLowerCase()} colors`); };
label();
wood.onclick = () => { root.dataset.wood = root.dataset.wood === 'walnut' ? 'maple' : 'walnut'; try { localStorage.setItem('wood', root.dataset.wood); } catch {} label(); };

// Turntable: 24 frames, 6 across by 4 down
document.querySelectorAll('.turn').forEach(t => {
  let frame = 5, x = null, start = 0;
  const show = n => { frame = Math.max(0, Math.min(23, Math.round(n))); t.style.backgroundPosition = `${frame % 6 * 20}% ${Math.floor(frame / 6) * 100 / 3}%`; t.setAttribute('aria-valuenow', frame); };
  show(frame);
  t.onpointerdown = e => { x = e.clientX; start = frame; t.setPointerCapture(e.pointerId); };
  t.onpointermove = e => { if (x !== null) show(start - (e.clientX - x) / (t.clientWidth / 30)); };
  t.onpointerup = t.onpointercancel = () => { x = null; };
  t.onkeydown = e => { const d = { ArrowLeft: -1, ArrowRight: 1 }[e.key]; if (d) { e.preventDefault(); show(frame + d); } };
});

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
