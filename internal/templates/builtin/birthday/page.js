// Opens the letter, turns the photos and blows out the candles. Without scripts everything is simply shown.
(() => {
  const $ = (s) => document.querySelector(s);
  const paper = $('.paper');
  const open = $('.open');
  const reveal = () => { paper.hidden = false; open.hidden = true; open.setAttribute('aria-expanded', 'true'); paper.classList.add('in'); paper.focus({ preventScroll: true }); paper.scrollIntoView({ block: 'nearest', behavior: 'smooth' }); };
  const blow = $('.blow');
  paper.hidden = true;
  if (blow) {
    blow.addEventListener('click', () => {
      $('.wish').classList.add('out');
      blow.disabled = true;
      blow.textContent = 'Your wish is safe';
      const colours = ['#ffd23f', '#ff5d7d', '#8fd0ff', '#fff', '#ff9d5c'];
      $('.confetti').innerHTML = Array.from({ length: 46 }, (_, i) => `<i style="left:${(i * 37) % 100}%;background:${colours[i % 5]};animation-delay:${(i % 9) * 60 + 450}ms;--x:${((i * 53) % 120) - 60}px;--r:${(i * 97) % 720}deg"></i>`).join('');
      setTimeout(reveal, 1100);
    });
  } else {
    open.hidden = false;
    open.setAttribute('aria-expanded', 'false');
    open.addEventListener('click', reveal);
  }
  const turn = $('.turn');
  if (turn) turn.addEventListener('click', () => {
    const list = $('.pile ul');
    const top = list.firstElementChild;
    top.classList.add('away');
    setTimeout(() => { list.append(top); top.classList.remove('away'); }, 260);
  });
})();
