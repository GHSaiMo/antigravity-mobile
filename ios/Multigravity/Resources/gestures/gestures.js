(() => {
  'use strict';
  const root = document.documentElement;
  // Without the stylesheet leave all text available, and let the app use its offline guide.
  if (getComputedStyle(root).getPropertyValue('--gesture-guide').trim() !== '1') return;
  const lessons = [...document.querySelectorAll('.lesson')];
  const links = [...document.querySelectorAll('.guide nav a')];
  const player = document.querySelector('.guide .player');
  const image = document.querySelector('#image');
  const players = document.querySelectorAll('.player');
  const language = document.querySelector('.language select');
  const parts = location.hash.slice(1).split('&');
  const params = new URLSearchParams(parts.slice(1).join('&'));
  const source = params.get('from');
  const themeParam = params.get('theme');
  const from = ['ios', 'android', 'features'].includes(source) ? source : 'web';
  const theme = themeParam === 'dark' || themeParam === 'light' ? themeParam : '';
  const suffix = (from === 'web' ? '' : '&from=' + from) + (theme ? '&theme=' + theme : '');
  const markInteracted = () => { root.dataset.userInteracted = '1'; };
  const mobile = matchMedia('(max-width: 759px)');
  const visible = new IntersectionObserver(entries => {
    for (const entry of entries) entry.target.classList.toggle('outside', !entry.isIntersecting);
  });
  const indexOf = id => Math.max(0, lessons.findIndex(el => el.id === id));
  let current = 0;
  const selectedId = () => image.open ? image.id : lessons[current].id;
  const fragment = () => location.hash.slice(1).split('&')[0];

  // Local integration hook only. Never forward the URL, device identifiers or page contents.
  function event(action, extra = {}) {
    document.dispatchEvent(new CustomEvent('mgy:gestures', {
      detail: {action, from, lang: root.lang, gesture: selectedId(), ...extra},
    }));
  }

  function pause(target, value) {
    const toggle = target.querySelector('[data-action="toggle"]');
    target.classList.toggle('paused', value);
    toggle.title = value ? toggle.dataset.play : toggle.dataset.pause;
    toggle.setAttribute('aria-label', toggle.title);
  }

  function select(index, action) {
    current = (index + lessons.length) % lessons.length;
    lessons.forEach((el, i) => {
      el.hidden = i !== current;
      if (i === current) links[i].setAttribute('aria-current', 'true');
      else links[i].removeAttribute('aria-current');
    });
    if (action) {
      image.open = false;
      history.replaceState(null, '', '#' + lessons[current].id + suffix);
      event(action);
    }
  }

  function replay(target) {
    pause(target, false);
    for (const animation of target.getAnimations({subtree: true})) animation.currentTime = 0;
    event('replay', {gesture: target === player ? lessons[current].id : image.id});
  }

  // Keep old #image links working without including the optional demo in the stepper.
  function navigate() {
    const id = fragment();
    image.open = id === image.id;
    select(image.open ? current : indexOf(id));
    if (image.open) image.scrollIntoView({block: 'start'});
  }

  image.addEventListener('toggle', () => {
    if (image.open === (fragment() === image.id)) return;
    markInteracted();
    history.replaceState(null, '', '#' + selectedId() + suffix);
    if (image.open) event('select');
  });
  for (const item of document.querySelectorAll('.more details')) {
    if (item !== image) item.addEventListener('toggle', () => { if (item.open) markInteracted(); });
  }

  links.forEach((link, index) => {
    link.hash = lessons[index].id + suffix;
    link.addEventListener('click', e => {
      if (e.metaKey || e.ctrlKey || e.altKey || e.shiftKey) return;
      e.preventDefault();
      markInteracted();
      if (index === current && !image.open) replay(player);
      else select(index, 'select');
      if (mobile.matches) {
        player.scrollIntoView({block: 'start'});
        if (e.detail === 0) lessons[current].querySelector('h2').focus({preventScroll: true});
      }
    });
  });
  function playback(e) {
    const target = e.currentTarget;
    const button = e.target.closest('button');
    if (!button) return;
    markInteracted();
    switch (button.dataset.action) {
      case 'prev': select(current - 1, 'prev'); break;
      case 'next': select(current + 1, 'next'); break;
      case 'replay': replay(target); break;
      case 'toggle': {
        const stopped = !target.classList.contains('paused');
        pause(target, stopped);
        event(stopped ? 'pause' : 'play', {gesture: target === player ? lessons[current].id : image.id});
        break;
      }
    }
  }
  language.addEventListener('change', () => {
    const option = language.selectedOptions[0];
    event('language', {to: option.lang});
    location.assign(option.value + '#' + selectedId() + suffix);
  });
  window.addEventListener('pageshow', () => {
    language.value = language.querySelector('[selected]').value;
  });
  window.addEventListener('hashchange', navigate);
  document.addEventListener('visibilitychange', () => {
    for (const target of players) target.classList.toggle('inactive', document.hidden);
  });

  if (from === 'ios' || from === 'android') root.dataset.embedded = from;
  if (theme && !root.dataset.theme) root.dataset.theme = theme;
  for (const target of players) {
    pause(target, false);
    target.addEventListener('click', playback);
    visible.observe(target);
  }
  root.dataset.gestures = 'ready';
  navigate();
  event('open');
})();
