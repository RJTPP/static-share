// "In 12 days", "Tomorrow", "Today". Nothing once the day has passed.
(() => {
  const el = document.querySelector('.count');
  if (!el) return;
  const [y, m, d] = el.dataset.date.split('-').map(Number);
  const now = new Date();
  const days = Math.round((new Date(y, m - 1, d) - new Date(now.getFullYear(), now.getMonth(), now.getDate())) / 864e5);
  el.textContent = days > 1 ? `In ${days} days` : days === 1 ? 'Tomorrow' : days === 0 ? 'Today' : '';
  el.hidden = !el.textContent;
})();
