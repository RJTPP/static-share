// Shows one day at a time, starting with today during the trip, and remembers what you have packed.
(() => {
  const tabs = [...document.querySelectorAll('[role=tab]')];
  const days = [...document.querySelectorAll('.day')];
  if (tabs.length > 1) {
    const pick = (n, focus) => {
      tabs.forEach((t, i) => { t.setAttribute('aria-selected', String(i === n)); t.tabIndex = i === n ? 0 : -1; days[i].hidden = i !== n; });
      if (focus) tabs[n].focus();
    };
    document.querySelector('.tabs').hidden = false;
    document.querySelector('.days').classList.add('tabbed');
    const now = new Date();
    const today = `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}-${String(now.getDate()).padStart(2, '0')}`;
    pick(Math.max(0, tabs.findIndex((t) => t.dataset.date === today)));
    tabs.forEach((t, i) => {
      t.addEventListener('click', () => pick(i));
      t.addEventListener('keydown', (e) => { const d = { ArrowRight: 1, ArrowLeft: -1 }[e.key]; if (d) pick((i + d + tabs.length) % tabs.length, true); });
    });
  }
  const key = 'packed:' + location.pathname;
  let packed = [];
  try { packed = JSON.parse(localStorage.getItem(key)) || []; } catch {}
  const boxes = [...document.querySelectorAll('.pack input')];
  const name = (b) => b.nextElementSibling.textContent;
  boxes.forEach((b) => {
    b.checked = packed.includes(name(b));
    b.addEventListener('change', () => { try { localStorage.setItem(key, JSON.stringify(boxes.filter((x) => x.checked).map(name))); } catch {} });
  });
})();
