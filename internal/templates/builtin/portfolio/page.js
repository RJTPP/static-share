// Switches between pictures and a list. In the list, a whole row opens its picture.
(() => {
  const box = document.querySelector('.switch');
  if (!box) return;
  const views = [...box.querySelectorAll('button')];
  const work = document.querySelector('.work');
  box.hidden = false;
  views.forEach((v, i) => v.addEventListener('click', () => { work.classList.toggle('list', i === 1); views.forEach((x) => x.setAttribute('aria-pressed', String(x === v))); }));
  work.querySelectorAll('li').forEach((li) => li.addEventListener('click', (e) => { if (work.classList.contains('list') && !e.target.closest('button')) li.querySelector('button').click(); }));
})();
