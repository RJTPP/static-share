// Works out the reply links. The page is complete without it.
(() => {
  const reply = document.querySelector('.reply');
  if (reply) {
    const { way, to, title, when } = reply.dataset;
    const link = (text) => {
      const body = encodeURIComponent(text);
      if (way === 'email') return `mailto:${encodeURIComponent(to.trim()).replace('%40', '@')}?subject=${encodeURIComponent(title)}&body=${body}`;
      const number = to.replace(/[^\d+]/g, '');
      return way === 'whatsapp' ? `https://wa.me/${number.replace('+', '')}?text=${body}` : `sms:${number}?&body=${body}`;
    };
    const yes = reply.querySelector('.yes');
    const no = reply.querySelector('.no');
    yes.href = link(`I’m coming to ${title} on ${when}!`);
    no.href = link(`Sorry, I can’t come to ${title} on ${when}.`);
    yes.addEventListener('click', () => document.body.classList.add('going'));
    no.addEventListener('click', () => document.body.classList.remove('going'));
  }
})();
