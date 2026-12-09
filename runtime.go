package docs

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
)

// RuntimeJS is the small docs-owned browser layer. GoFastr still owns its
// core runtime; this file only wires docs-specific controls such as the
// responsive in-page selector, publication search, and active anchor state.
func RuntimeJS() string { return docsRuntimeJS }

const docsRuntimeJS = `(function(){
  function initTocSelect(root){
    var select = root.tagName === 'SELECT' ? root : root.querySelector('select,[data-docs-toc-select]') || root;
    if (!select || select.dataset.docsTocReady === 'true') return;
    if (window.__fastrDocsTocCleanup) window.__fastrDocsTocCleanup();
    select.dataset.docsTocReady = 'true';
    var rail = document.querySelector('.fastr-docs-toc--rail');
    var requestedHref = '';
    function restore(){
      try {
        var saved = sessionStorage.getItem('fastrDocsToc.' + normalizeDocsPath(location.pathname));
        if (saved && select.querySelector('option[value="' + saved + '"]')) {
          select.value = saved;
          requestedHref = saved;
        }
      } catch (_) {}
    }
    function remember(href){
      try { sessionStorage.setItem('fastrDocsToc.' + normalizeDocsPath(location.pathname), href); } catch (_) {}
    }
    function sync(){
      if (!rail) return;
      var active = rail.querySelector('a[aria-current="true"]');
      var activeHref = active && active.getAttribute('href');
      if (!activeHref || (requestedHref && activeHref !== requestedHref)) return;
      select.value = activeHref;
      requestedHref = '';
    }
    var observer = null;
    if (rail && window.MutationObserver) {
      observer = new MutationObserver(sync);
      observer.observe(rail, {subtree:true, attributes:true, attributeFilter:['aria-current']});
    }
    function onChange(){
      var href = select.value;
      if (!href || href.charAt(0) !== '#') return;
      if (!select.value) return;
      var target = document.querySelector(href);
      if (!target) return;
      requestedHref = href;
      remember(href);
      window.history.replaceState(null, '', href);
      var smooth = !window.matchMedia || !window.matchMedia('(prefers-reduced-motion: reduce)').matches;
      if (target) target.scrollIntoView({behavior: smooth ? 'smooth' : 'auto', block:'start'});
    }
    select.addEventListener('change', onChange);
    // Landing on #section selects that section rather than the first
    // entry; a later hash change (back button) follows too.
    var followHash = function(){
      var hash = location.hash || '';
      if (hash && select.querySelector('option[value="' + hash + '"]')) select.value = hash;
    };
    followHash();
    window.addEventListener('hashchange', followHash);
    restore();
    sync();
    window.__fastrDocsTocCleanup = function(){
      if (observer) observer.disconnect();
      select.removeEventListener('change', onChange);
      delete select.dataset.docsTocReady;
      window.__fastrDocsTocCleanup = null;
    };
  }
  // docsBase is the path prefix the site is served under: empty on the live
  // host, "/repo" for a GitHub project page or any export below a prefix.
  // Route paths in the page are root-relative; location.pathname is not.
  function docsBase(){
    var carrier = document.querySelector('[data-fastr-docs-base]');
    var base = (carrier && carrier.getAttribute('data-fastr-docs-base')) || '';
    base = base.replace(/\/+$/, '');
    return base && base.charAt(0) === '/' ? base : '';
  }
  // withBase turns a route path into the URL to navigate to.
  function withBase(path){
    var base = docsBase();
    if (!base || !path || path.charAt(0) !== '/') return path;
    if (path === base || path.indexOf(base + '/') === 0) return path;
    return base + path;
  }
  // normalizeDocsPath turns a URL path into the route path it serves, with
  // the base and any trailing slash removed, so a path from location and a
  // path from the page compare equal.
  function normalizeDocsPath(value){
    var raw = String(value || '/').split(/[?#]/, 1)[0] || '/';
    var path = raw;
    try { path = decodeURIComponent(raw); } catch (_) { path = raw; }
    path = path.length > 1 ? path.replace(/\/+$/, '') : path;
    var base = docsBase();
    if (base && (path === base || path.indexOf(base + '/') === 0)) path = path.slice(base.length) || '/';
    return path;
  }
  function syncDocsDrawerTrigger(){
    var currentPath = normalizeDocsPath(location.pathname);
    document.querySelectorAll('.fastr-docs-mobile-nav-trigger[data-fastr-docs-blog-prefixes]').forEach(function(trigger){
      var prefixes = (trigger.getAttribute('data-fastr-docs-blog-prefixes') || '').split(',').filter(Boolean);
      var matchingPrefix = '';
      prefixes.forEach(function(prefix){
        prefix = normalizeDocsPath(prefix);
        if ((currentPath === prefix || currentPath.indexOf(prefix + '/') === 0) && prefix.length > matchingPrefix.length) matchingPrefix = prefix;
      });
      // Each language owns a drawer with its own tree, so the trigger aims
      // at the drawer of the page's language first: the map keys are locale
      // home paths, longest match wins, and a blog prefix still overrides
      // because a collection's prefix is longer than its locale home.
      var drawer = trigger.getAttribute('data-fastr-docs-global-drawer');
      var localeMappings = (trigger.getAttribute('data-fastr-docs-locale-drawers') || '').split(';').filter(Boolean);
      var matchingHome = '';
      localeMappings.forEach(function(mapping){
        var separator = mapping.indexOf('=');
        if (separator < 0) return;
        var home = normalizeDocsPath(mapping.slice(0, separator));
        if ((currentPath === home || currentPath.indexOf(home + '/') === 0) && home.length > matchingHome.length){
          matchingHome = home;
          drawer = mapping.slice(separator + 1);
        }
      });
      if (matchingPrefix){
        drawer = trigger.getAttribute('data-fastr-docs-blog-drawer') || drawer;
        var mappings = (trigger.getAttribute('data-fastr-docs-blog-drawers') || '').split(';').filter(Boolean);
        mappings.forEach(function(mapping){
          var separator = mapping.indexOf('=');
          if (separator < 0) return;
          var prefix = normalizeDocsPath(mapping.slice(0, separator));
          if (prefix === matchingPrefix) drawer = mapping.slice(separator + 1);
        });
      }
      if (drawer) trigger.setAttribute('data-cui-open', drawer);
    });
  }
  // The section select at the top of a drawer jumps between top-level
  // sections, which replaces the header tabs a phone no longer shows. The
  // drawer's markup is per locale rather than per page, so the selected
  // option is stamped here from the current path, on load and after every
  // client-side navigation.
  function syncSectionSelect(select){
    var currentPath = normalizeDocsPath(location.pathname);
    // A versioned page (/v1/guide) prefixes no option path (/guide), so a
    // second pass strips a declared version segment and tries again; the
    // select then marks the section the reader is actually in.
    var versions = (select.getAttribute('data-fastr-docs-versions') || '').split(',').filter(Boolean);
    var unversioned = currentPath;
    for (var v = 0; v < versions.length; v++) {
      var segment = '/' + versions[v];
      if (unversioned.indexOf(segment + '/') === 0) {
        unversioned = unversioned.slice(segment.length);
        break;
      }
    }
    var best = '';
    Array.prototype.forEach.call(select.options, function(option){
      var value = option.value || '';
      if (value.charAt(0) !== '/') return;
      // The home option is "/" itself, which never matches a
      // segment-boundary prefix check, so it is special-cased: every
      // route path starts with it.
      var active = value === '/' ? currentPath.charAt(0) === '/' : (currentPath === value || currentPath.indexOf(value + '/') === 0 || unversioned === value || unversioned.indexOf(value + '/') === 0);
      if (active && value.length > best.length) best = value;
    });
    if (best) select.value = best;
  }
  function syncSectionSelects(){
    document.querySelectorAll('select[data-fastr-docs-section-select]').forEach(syncSectionSelect);
  }
  function bindSectionSelect(select){
    if (select.dataset.docsSectionReady === 'true') return;
    select.dataset.docsSectionReady = 'true';
    select.addEventListener('change', function(){
      var path = select.value;
      // A leading slash admits only same-origin paths, and a second slash
      // or backslash is rejected so a scheme-relative URL cannot ride in
      // through a project-registered route path.
      if (!path || path.charAt(0) !== '/' || path.charAt(1) === '/' || path.charAt(1) === '\\') return;
      var anchor = document.createElement('a');
      anchor.href = withBase(path);
      anchor.hidden = true;
      document.body.appendChild(anchor);
      anchor.click();
      anchor.remove();
    });
    syncSectionSelect(select);
  }
  function initSectionSelects(){
    document.querySelectorAll('select[data-fastr-docs-section-select]').forEach(bindSectionSelect);
  }
  // The drawer widget enters the DOM only when it is first opened, so the
  // selects are bound as they arrive; after that they persist across
  // client-side navigations and init() re-syncs their values per page.
  function watchSectionSelects(){
    if (window.__fastrDocsSectionSelectObserver) return;
    var observer = new MutationObserver(function(mutations){
      mutations.forEach(function(mutation){
        Array.prototype.forEach.call(mutation.addedNodes, function(node){
          if (!node.querySelectorAll) return;
          if (node.matches && node.matches('select[data-fastr-docs-section-select]')) bindSectionSelect(node);
          node.querySelectorAll('select[data-fastr-docs-section-select]').forEach(bindSectionSelect);
        });
        if (mutation.type === 'attributes' && mutation.attributeName === 'hidden') syncDrawerTriggers();
      });
    });
    observer.observe(document.documentElement, {childList: true, subtree: true, attributes: true, attributeFilter: ['hidden']});
    observer.observe(document.documentElement, {childList: true, subtree: true});
    window.__fastrDocsSectionSelectObserver = observer;
  }
  function syncDocsSidebar(sidebar){
    if (!sidebar) return;
    var currentPath = normalizeDocsPath(location.pathname);
    var activeLink = null;
    sidebar.querySelectorAll('a.fui-sidebar__link').forEach(function(link){
      var href = link.getAttribute('href');
      var linkPath = '';
      try { linkPath = normalizeDocsPath(new URL(href || '', document.baseURI).pathname); } catch (_) {}
      var active = !!linkPath && linkPath === currentPath;
      // This runtime owns the sidebar's active state, and compares route
      // paths with the base and any trailing slash removed. GoFastr's
      // active-link module compares raw hrefs, so on a static host, where
      // the URL ends in a slash and the link does not, it would clear what
      // was just set; the skip attribute is its hands-off marker.
      link.setAttribute('data-cui-activelink-skip', '');
      if (active) activeLink = link;
      if (active) {
        link.setAttribute('aria-current', 'page');
        link.classList.add('active');
      } else {
        link.removeAttribute('aria-current');
        link.classList.remove('active');
      }
    });
    sidebar.querySelectorAll('details.fui-sidebar__group').forEach(function(group){
      var summary = group.querySelector('summary.fui-sidebar__link');
      var routeIcon = summary && summary.querySelector('svg[data-fastr-docs-nav-path]');
      var groupPath = '';
      try { groupPath = normalizeDocsPath(new URL(routeIcon && routeIcon.getAttribute('data-fastr-docs-nav-path') || '', document.baseURI).pathname); } catch (_) {}
      var activeParent = !!groupPath && groupPath === currentPath;
      if (routeIcon) routeIcon.toggleAttribute('data-fastr-docs-active', activeParent);
      if (summary) summary.classList.toggle('fastr-docs-nav-group--active', activeParent);
      var active = activeParent || (!!activeLink && group.contains(activeLink));
      if (!active) return;
      group.open = true;
      if (summary) summary.setAttribute('aria-expanded', 'true');
    });
    sidebar.querySelectorAll('[data-hui-sidebar-group-toggle]').forEach(function(toggle){
      var targetID = toggle.getAttribute('aria-controls');
      var target = targetID && document.getElementById(targetID);
      var routeIcon = toggle.querySelector('svg[data-fastr-docs-nav-path]');
      var groupPath = '';
      try { groupPath = normalizeDocsPath(new URL(routeIcon && routeIcon.getAttribute('data-fastr-docs-nav-path') || '', document.baseURI).pathname); } catch (_) {}
      var activeParent = !!groupPath && groupPath === currentPath;
      var active = activeParent || (!!target && !!target.querySelector('a.fui-sidebar__link[aria-current="page"], a.fui-sidebar__link.active'));
      if (!active) return;
      if (routeIcon) routeIcon.toggleAttribute('data-fastr-docs-active', activeParent);
      toggle.setAttribute('aria-expanded', 'true');
      target.hidden = false;
    });
  }
  // The drawer widgets toggle a hidden attribute as GoFastr opens and closes
  // them. Syncing the triggers off that attribute gives every trigger the
  // aria-expanded state screen readers expect, and returns focus to the
  // trigger when its drawer closes.
  function syncDrawerTriggers(){
    document.querySelectorAll('[data-cui-widget]').forEach(function(widget){
      var name = widget.getAttribute('data-cui-widget') || '';
      if (name.indexOf('fastr-docs-sections') !== 0 && name.indexOf('fastr-docs-blog') !== 0) return;
      var open = !(widget.hasAttribute('hidden') || widget.getAttribute('aria-hidden') === 'true');
      var triggers = document.querySelectorAll('.fastr-docs-mobile-nav-trigger');
      Array.prototype.forEach.call(triggers, function(trigger){
        if (trigger.getAttribute('data-cui-open') === name) {
          trigger.setAttribute('aria-expanded', open ? 'true' : 'false');
          if (!open && widget.dataset.docsFocusReturned !== 'true' && document.activeElement && widget.contains(document.activeElement)) {
            trigger.focus();
          }
          if (open) delete widget.dataset.docsFocusReturned;
        }
      });
    });
  }
    function syncDocsSidebars(){
    // The attribute prefix matches every locale's drawer: the suffixed
    // fastr-docs-sections-es owns the same active-link state as the
    // default one, or a translated drawer keeps whatever the server baked.
    document.querySelectorAll('.fui-sidebar--persistent, [data-cui-widget^="fastr-docs-sections"], [data-cui-widget^="fastr-docs-blog"]').forEach(syncDocsSidebar);
  }
  function initSidebarState(){
    syncDocsSidebars();
    if (window.fastrDocsSidebarStateReady || !document.body || !window.MutationObserver) return;
    window.fastrDocsSidebarStateReady = true;
    var observer = new MutationObserver(function(records){
      for (var i = 0; i < records.length; i++) {
        var record = records[i];
        if (record.type === 'childList' || record.attributeName === 'hidden') {
          syncDocsSidebars();
          return;
        }
      }
    });
    observer.observe(document.body, {childList:true, subtree:true, attributes:true, attributeFilter:['hidden']});
    window.addEventListener('gofastr:navigate', function(){ setTimeout(syncDocsSidebars, 0); });
    window.addEventListener('fastr:navigate', function(){ setTimeout(syncDocsSidebars, 0); });
  }
  function pagefindTrigger(){
    return document.querySelector('[data-fastr-docs-backend="pagefind"]');
  }
  function jsonSearchTrigger(){
    return document.querySelector('[data-fastr-docs-backend="json"]');
  }
  // The command palette is mounted once for the whole site, so the strings
  // inside the modal cannot be rendered per language the way the rest of the
  // chrome is. The trigger is rendered into every page and carries them, and
  // they are applied to the shared modal for the page being read.
  function searchTriggerElement(){
    return pagefindTrigger() || jsonSearchTrigger();
  }
  // The modal is not in the document until it is opened, so localizing once at
  // init is too early. These fire when it appears, by click or by shortcut.
  function watchPaletteForLocalization(){
    if (window.__fastrDocsPaletteLocalized) return;
    window.__fastrDocsPaletteLocalized = true;
    document.addEventListener('click', function(event){
      if (event.target && event.target.closest && event.target.closest('.fastr-docs-command-trigger')) {
        requestAnimationFrame(localizePalette);
      }
    });
    document.addEventListener('focusin', function(event){
      if (event.target && event.target.id === 'fastr-docs-command-palette-input') localizePalette();
    });
    // Closing the palette strands focus at the top of the document; hand
    // it back to the trigger that opened it, and keep the trigger's
    // aria-expanded honest in both directions.
    var syncTriggerExpanded = function(open){
      document.querySelectorAll('.fastr-docs-command-trigger').forEach(function(node){
        node.setAttribute('aria-expanded', open ? 'true' : 'false');
      });
    };
    var palette = document.querySelector('[data-cui-widget="fastr-docs-command-palette"]');
    if (palette && window.MutationObserver) {
      var returnFocus = function(){
        if (palette.hasAttribute('hidden')) {
          syncTriggerExpanded(false);
          var trigger = document.querySelector('.fastr-docs-command-trigger');
          if (trigger) trigger.focus();
        } else {
          syncTriggerExpanded(true);
        }
      };
      new MutationObserver(returnFocus).observe(palette, {attributes: true, attributeFilter: ['hidden']});
    }
  }
  function localizePalette(){
    var trigger = searchTriggerElement();
    if (!trigger) return;
    var placeholder = trigger.getAttribute('data-fastr-docs-search-placeholder');
    var close = trigger.getAttribute('data-fastr-docs-search-close');
    var input = document.getElementById('fastr-docs-command-palette-input');
    if (input && placeholder) input.setAttribute('placeholder', placeholder);
    var modal = input ? input.closest('[role="dialog"], [data-cui-widget]') : null;
    if (modal && placeholder) modal.setAttribute('aria-label', placeholder);
    var button = document.querySelector('.fui-cmd-palette__close');
    if (button && close) button.setAttribute('aria-label', close);
  }
  function pagefindList(input){
    if (!input) return null;
    var id = input.getAttribute('aria-controls');
    return id ? document.getElementById(id) : null;
  }
  function pagefindModule(){
    if (window.fastrDocsPagefind) return window.fastrDocsPagefind;
    var trigger = pagefindTrigger();
    if (!trigger) return null;
    var base = trigger.getAttribute('data-fastr-docs-pagefind-path') || '/pagefind/';
    var href = new URL(base.replace(/\/$/, '') + '/pagefind.js', document.baseURI).href;
    window.fastrDocsPagefind = import(href).then(function(module){
      var pagefind = module.default || module;
      // Pagefind's result URLs are relative to the folder it indexed, which
      // is the site root, so an export served below a prefix tells it.
      var base = docsBase();
      if (typeof pagefind.options === 'function') {
        // Pagefind's worker constructor takes a string URL. Use its main-thread
        // mode in browsers that enforce the GoFastr Trusted Types policy.
        var options = { noWorker: Boolean(window.trustedTypes) };
        if (base) options.baseUrl = base + '/';
        return Promise.resolve(pagefind.options(options)).then(function(){ return pagefind; });
      }
      return pagefind;
    });
    return window.fastrDocsPagefind;
  }
  var initialPaletteOptions = new WeakMap();
  function rememberPalette(list){
    if (!initialPaletteOptions.has(list)) initialPaletteOptions.set(list, list.cloneNode(true));
  }
  function restorePalette(list, query){
    var initial = initialPaletteOptions.get(list);
    if (!initial) return;
    list.replaceChildren(...initial.cloneNode(true).childNodes);
    list.setAttribute('data-hui-combobox-static', '');
    list.removeAttribute('hidden');
    // Restoring replaces the markup the native combobox filter was tracking,
    // so a pending query has to be reapplied here. Without this the palette
    // answers every keystroke with the complete route list whenever the
    // search index is unreachable.
    filterStaticOptions(list, query);
  }
  function filterStaticOptions(list, query){
    var terms = jsonSearchTerms(query);
    var options = list.querySelectorAll('[role="option"]');
    var matched = 0;
    for (var i = 0; i < options.length; i++){
      var option = options[i];
      if (!terms.length){
        option.hidden = false;
        matched++;
        continue;
      }
      var haystack = (option.getAttribute('data-value') || '') + ' ' + (option.textContent || '');
      haystack = haystack.toLowerCase();
      var hit = terms.every(function(term){ return haystack.indexOf(term) !== -1; });
      option.hidden = !hit;
      if (hit) matched++;
    }
    if (!terms.length || matched) return;
    showSearchStatus(list, 'fastr-docs-search-empty', searchEmptyLabel());
  }
  // The empty row reads its label from the trigger so it follows the page
  // language instead of the runtime's English.
  function searchEmptyLabel(){
    var trigger = searchTriggerElement();
    var label = trigger && trigger.getAttribute('data-fastr-docs-search-empty');
    return label || 'No matching documentation';
  }
  function showSearchStatus(list, className, text){
    var row = document.createElement('li');
    row.className = className;
    row.setAttribute('role', 'option');
    row.setAttribute('aria-disabled', 'true');
    row.textContent = text;
    showSearchRows(list, [row]);
  }
  function showSearchRows(list, rows){
    list.replaceChildren(...rows);
    list.removeAttribute('data-hui-combobox-static');
    list.removeAttribute('hidden');
    var input = document.getElementById('fastr-docs-command-palette-input');
    if (input) {
      input.setAttribute('aria-expanded', 'true');
      input.removeAttribute('aria-activedescendant');
    }
  }
  function searchResult(id, title, excerpt, path, terms){
    var row = document.createElement('li');
    row.setAttribute('role', 'none');
    var link = document.createElement('a');
    link.id = id;
    link.className = 'fui-cmd-palette__option';
    link.setAttribute('role', 'option');
    link.setAttribute('data-value', title);
    var url;
    try { url = new URL(path, location.href); } catch (_) {}
    if (url && url.origin === location.origin && url.protocol === location.protocol) {
      link.setAttribute('href', url.pathname + url.search + url.hash);
      link.setAttribute('data-cui-push-state', url.pathname + url.search + url.hash);
    }
    link.tabIndex = -1;
    var label = document.createElement('span');
    label.className = 'fui-cmd-palette__option-label';
    var meta = document.createElement('span');
    meta.className = 'fui-cmd-palette__option-meta';
    highlightTerms(label, String(title), terms);
    highlightTerms(meta, excerpt, terms);
    link.append(label, meta);
    row.append(link);
    return row;
  }
  function renderPagefindResults(list, results){
    if (!list) return;
    if (!results || !results.length){
      showSearchStatus(list, 'fastr-docs-search-empty', searchEmptyLabel());
      return;
    }
    showSearchRows(list, results.map(function(result, index){
      var data = result.data || {};
      var meta = data.meta || {};
      var title = meta.title || data.url || 'Documentation';
      var excerpt = String(data.excerpt || data.url || '').replace(/<[^>]*>/g, '');
      return searchResult('fastr-docs-command-palette-list-opt-pagefind-' + index,
        title, excerpt, withBase(String(data.url || '#')), []);
    }));
  }
  function jsonSearchModule(controller){
    if (!controller && window.fastrDocsSearchIndex) return window.fastrDocsSearchIndex;
    var trigger = jsonSearchTrigger();
    if (!trigger) return null;
    var href = new URL(trigger.getAttribute('data-fastr-docs-index-path') || '/__fastr-docs/search.json', document.baseURI).href;
    var request = fetch(href, {headers:{'Accept':'application/json'}, signal: controller ? controller.signal : undefined}).then(function(response){
      if (!response.ok) throw new Error('Search index request failed');
      return response.json();
    });
    if (!controller) window.fastrDocsSearchIndex = request;
    return request;
  }
  function jsonSearchAbortController(){
    return window.AbortController ? new AbortController() : null;
  }
  function jsonSearchTerms(value){
    return String(value || '').toLowerCase().trim().split(/\s+/).filter(Boolean);
  }
  function jsonSearchExcerpt(entry){
		var value = String(entry.description || entry.text || '').replace(/[#*_>\[\]]/g, '').replace(/\s+/g, ' ').trim();
    return value.length > 140 ? value.slice(0, 137) + '...' : value;
  }
  // The matched term is wrapped in <mark> so the reader sees why the row
  // answered, not only that it did.
  function highlightTerms(element, text, terms){
    if (!terms.length) {
      element.textContent = text;
      return;
    }
    var pattern = terms.map(function(term){ return term.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'); }).join('|');
    text.split(new RegExp('(' + pattern + ')', 'gi')).forEach(function(part, i){
      if (i % 2 === 0) {
        element.append(part);
      } else {
        var mark = document.createElement('mark');
        mark.textContent = part;
        element.appendChild(mark);
      }
    });
  }
  function renderJSONResults(list, entries, query){
    if (!list) return;
    var terms = jsonSearchTerms(query);
    var ranked = (Array.isArray(entries) ? entries : []).map(function(entry, index){
      var haystack = [entry.title, entry.description, entry.tags, entry.headings, entry.text].join(' ').toLowerCase();
      if (terms.some(function(term){ return haystack.indexOf(term) === -1; })) return null;
      var title = String(entry.title || entry.path || 'Documentation');
      var score = terms.reduce(function(total, term){
        if (String(entry.title || '').toLowerCase().indexOf(term) !== -1) total += 20;
        if (String(entry.headings || '').toLowerCase().indexOf(term) !== -1) total += 8;
        if (String(entry.description || '').toLowerCase().indexOf(term) !== -1) total += 5;
        if (haystack.indexOf(term) !== -1) total += 1;
        return total;
      }, 0);
      return {entry: entry, score: score, index: index, title: title};
    }).filter(Boolean).sort(function(left, right){ return right.score - left.score || left.index - right.index; }).slice(0, 8);
    if (!ranked.length){
      showSearchStatus(list, 'fastr-docs-search-empty', searchEmptyLabel());
      return;
    }
    showSearchRows(list, ranked.map(function(result, index){
      var entry = result.entry || {};
      var url = withBase(String(entry.path || '#'));
      return searchResult('fastr-docs-command-palette-list-opt-json-' + index,
        result.title, jsonSearchExcerpt(entry) || url, url, terms);
    }));
    announceJSONResultCount(ranked.length, query);
  }
  // Screen readers hear how many results arrived rather than silence
  // followed by an unannounced list swap.
  function announceJSONResultCount(count, query){
    var existing = document.getElementById('fastr-docs-search-count');
    if (!existing) {
      existing = document.createElement('p');
      existing.id = 'fastr-docs-search-count';
      existing.setAttribute('role', 'status');
      existing.setAttribute('aria-live', 'polite');
      existing.className = 'fui-visually-hidden';
      document.body.appendChild(existing);
    }
    existing.textContent = count + (query ? ' / ' + query : '');
  }
  // Search results stay in the language of the page the reader is on. The
  // index carries every locale, so without this a Spanish reader gets English
  // pages for a Spanish query, and each result silently leaves the translation.
  //
  // The locale is read from the trigger, which is rendered into every page,
  // so the palette does not depend on what the document declares.
  function currentSearchLocale(){
    var trigger = jsonSearchTrigger();
    return (trigger && trigger.getAttribute('data-fastr-docs-locale')) || '';
  }
  function localeEntries(entries){
    var list = Array.isArray(entries) ? entries : [];
    var locale = currentSearchLocale();
    if (!locale) return list;
    var matching = list.filter(function(entry){
      return String((entry && entry.locale) || '') === locale;
    });
    // A site with no locale metadata at all must keep working unchanged.
    return matching.length ? matching : list;
  }
  function initJSONSearch(){
    if (!jsonSearchTrigger() || window.fastrDocsJSONSearchReady) return;
    window.fastrDocsJSONSearchReady = true;
    var requestID = 0;
    // A slow earlier query must not overwrite a later answer: the index
    // fetch is aborted when a newer keystroke arrives, and the handler
    // itself waits out the typist through a short debounce.
    var searchDebounceTimer = null;
    var searchAbortController = null;
    document.addEventListener('input', function(event){
      var input = event.target && event.target.closest && event.target.closest('#fastr-docs-command-palette-input');
      if (!input) return;
      var list = pagefindList(input);
      if (!list) return;
      rememberPalette(list);
      var pending = (input.value || '').trim();
      // A query swaps the route list out synchronously: leaving the
      // unfiltered links up while the index loads answers a Spanish
      // question with English pages.
      if (pending) {
        showSearchStatus(list, 'fastr-docs-search-loading', '\u2026');
      } else {
        restorePalette(list);
        return;
      }
      if (searchDebounceTimer) clearTimeout(searchDebounceTimer);
      searchDebounceTimer = setTimeout(function(){
        var query = (input.value || '').trim();
        if (!query){ restorePalette(list); return; }
        var current = ++requestID;
        document.querySelectorAll('.fastr-docs-search-count').forEach(function(node){ node.setAttribute('aria-busy', 'true'); });
        if (searchAbortController) searchAbortController.abort();
        searchAbortController = jsonSearchAbortController();
        var index = jsonSearchModule(searchAbortController);
        if (!index) return;
        index.then(function(entries){
          if (current === requestID) renderJSONResults(list, localeEntries(entries), query);
        }).catch(function(){
          if (current === requestID) restorePalette(list, query);
        }).finally(function(){
          document.querySelectorAll('.fastr-docs-search-count').forEach(function(node){ node.removeAttribute('aria-busy'); });
        });
      }, 150);
    });
  }
  function initPagefindSearch(){
    if (!pagefindTrigger() || window.fastrDocsPagefindSearchReady) return;
    window.fastrDocsPagefindSearchReady = true;
    document.addEventListener('input', function(event){
      var input = event.target && event.target.closest && event.target.closest('#fastr-docs-command-palette-input');
      if (!input) return;
      var list = pagefindList(input);
      if (!list) return;
      rememberPalette(list);
      var query = (input.value || '').trim();
      if (!query){ restorePalette(list); return; }
      var pagefind = pagefindModule();
      if (!pagefind) return;
      pagefind.then(function(api){
        if (!api || typeof api.search !== 'function') return;
        return api.search(query);
      }).then(function(response){
        if (!response || !Array.isArray(response.results)) return;
        return Promise.all(response.results.slice(0, 8).map(function(result){
          return result.data().then(function(data){ return {data: data}; });
        }));
      }).then(function(results){
        if (results) renderPagefindResults(list, results);
      }).catch(function(){
        // The portable JSON palette remains usable when Pagefind assets are
        // absent in dev or a deployment omitted the optional static bundle.
      });
    });
  }
  function blogSearchTerms(value){
    return String(value || '').normalize('NFD').replace(/[\u0300-\u036f]/g, '').toLowerCase().trim().split(/\s+/).filter(Boolean);
  }
  // The same diacritic fold search uses server-side: "diseno" finds the
  // post tagged "diseño".
  function foldSearchText(value){
    return String(value || '').normalize('NFD').replace(/[\u0300-\u036f]/g, '').toLowerCase();
  }
  function initBlogSearch(root){
    if (!root || root.dataset.fastrDocsBlogSearchReady === 'true') return;
    var form = root.querySelector('[data-fastr-docs-blog-search-form]');
    var input = root.querySelector('[data-fastr-docs-blog-search-input]');
    var summary = root.querySelector('[data-fastr-docs-blog-search-summary]');
    var empty = root.querySelector('[data-fastr-docs-blog-search-empty]');
    if (!form || !input) return;
    root.dataset.fastrDocsBlogSearchReady = 'true';
    var items = Array.prototype.slice.call(root.querySelectorAll('[data-fastr-docs-blog-search-item]'));
    function currentQuery(){
      try { return new URL(window.location.href).searchParams.get('q') || ''; } catch (_) { return input.value || ''; }
    }
    function apply(query){
      query = String(query || '').trim();
      var terms = blogSearchTerms(query);
      var visible = 0;
      items.forEach(function(item){
        var text = foldSearchText(String(item.getAttribute('data-fastr-docs-blog-search-item') || item.textContent || ''));
        var match = !terms.length || terms.every(function(term){ return text.indexOf(term) !== -1; });
        item.hidden = !match;
        if (match) visible++;
      });
      input.value = query;
      if (summary) {
        var resultsFor = root.getAttribute('data-fastr-docs-blog-results-for') || 'Results for “%s”';
        var idleLabel = root.getAttribute('data-fastr-docs-blog-search-label') || 'Search the publication';
        var matchLabel = root.getAttribute('data-fastr-docs-blog-match-summary') || '%d matches';
        var heading = query ? resultsFor.replace('%s', query) : idleLabel;
        summary.textContent = heading + ' · ' + matchLabel.replace('%d', visible);
        announceBlogResultCount(summary, heading, matchLabel, visible);
      }
      if (empty) empty.hidden = visible > 0;
    }
    // The summary text swapping is not enough for a screen reader; a polite
    // live region says how many posts survived the filter.
    function announceBlogResultCount(summary, heading, matchLabel, visible){
      var region = document.getElementById('fastr-docs-blog-search-count');
      if (!region) {
        region = document.createElement('p');
        region.id = 'fastr-docs-blog-search-count';
        region.setAttribute('role', 'status');
        region.setAttribute('aria-live', 'polite');
        region.className = 'fastr-docs-blog-search-count';
        summary.parentNode && summary.parentNode.appendChild(region);
      }
      // Only the count: the visible summary already says the rest, and a
      // duplicate of the whole line breaks text-based queries.
      region.textContent = matchLabel.replace('%d', visible);
    }
    // Typing filters live, debounced: the whole list re-renders and
    // re-announces otherwise.
    var blogDebounce = null;
    input.addEventListener('input', function(){
      if (blogDebounce) clearTimeout(blogDebounce);
      blogDebounce = setTimeout(function(){ apply(input.value.trim()); }, 150);
    });
    function onSubmit(event){
      event.preventDefault();
      var query = input.value.trim();
      var url = new URL(form.getAttribute('action') || window.location.pathname, document.baseURI);
      if (query) url.searchParams.set('q', query); else url.search = '';
      window.history.pushState(null, '', url.pathname + url.search + url.hash);
      apply(query);
      input.focus();
    }
    function onPopState(){ apply(currentQuery()); }
    form.addEventListener('submit', onSubmit);
    window.addEventListener('popstate', onPopState);
    apply(currentQuery() || input.value || '');
    window.__fastrDocsBlogSearchCleanup = function(){
      form.removeEventListener('submit', onSubmit);
      window.removeEventListener('popstate', onPopState);
      delete root.dataset.fastrDocsBlogSearchReady;
      window.__fastrDocsBlogSearchCleanup = null;
    };
  }
  function blogShareURL(path){
    try { return new URL(path || (location.pathname + location.search), document.baseURI).href; }
    catch (_) { return location.href; }
  }
  function announceBlogShare(button, message){
    var surface = button.closest && button.closest('[data-fastr-docs-share-surface]');
    var status = surface && surface.querySelector('[data-fastr-docs-share-status]');
    if (!status) return;
    status.textContent = '';
    window.setTimeout(function(){ status.textContent = message; }, 10);
    window.setTimeout(function(){ status.textContent = ''; }, 4500);
  }
  function copyBlogShareURL(url){
    if (navigator.clipboard && typeof navigator.clipboard.writeText === 'function') {
      return navigator.clipboard.writeText(url);
    }
    return new Promise(function(resolve, reject){
      var area = document.createElement('textarea');
      area.value = url;
      area.setAttribute('readonly', '');
      area.style.position = 'fixed';
      area.style.opacity = '0';
      document.body.appendChild(area);
      area.select();
      var copied = false;
      try { copied = document.execCommand('copy'); } catch (_) {}
      area.remove();
      if (copied) resolve(); else reject(new Error('Clipboard is unavailable'));
    });
  }
  function initBlogShare(){
    var buttons = Array.prototype.slice.call(document.querySelectorAll('[data-fastr-docs-share]'));
    if (!buttons.length) return;
    document.querySelectorAll('[data-fastr-docs-share-target]').forEach(function(target){
      target.textContent = blogShareURL(target.getAttribute('data-fastr-docs-share-path') || target.textContent);
    });
    var listeners = [];
    function fallback(button, url){
      copyBlogShareURL(url).then(function(){ announceBlogShare(button, 'Link copied'); })
        .catch(function(){ announceBlogShare(button, 'Copying the link was not available'); });
    }
    buttons.forEach(function(button){
      if (button.dataset.fastrDocsShareReady === 'true') return;
      button.dataset.fastrDocsShareReady = 'true';
      function onClick(event){
        event.preventDefault();
        var url = blogShareURL(button.getAttribute('data-fastr-docs-share-url'));
        var payload = {
          title: button.getAttribute('data-fastr-docs-share-title') || document.title,
          text: button.getAttribute('data-fastr-docs-share-text') || '',
          url: url
        };
        if (!navigator.share || typeof navigator.share !== 'function') {
          fallback(button, url);
          return;
        }
        try {
          var pending = navigator.share(payload);
          if (pending && typeof pending.then === 'function') {
            pending.then(function(){ announceBlogShare(button, 'Post shared'); })
              .catch(function(error){
                if (error && error.name === 'AbortError') return;
                fallback(button, url);
              });
          } else {
            announceBlogShare(button, 'Post shared');
          }
        } catch (_) {
          fallback(button, url);
        }
      }
      button.addEventListener('click', onClick);
      listeners.push(function(){ button.removeEventListener('click', onClick); delete button.dataset.fastrDocsShareReady; });
    });
    window.__fastrDocsBlogShareCleanup = function(){
      listeners.forEach(function(cleanup){ cleanup(); });
      window.__fastrDocsBlogShareCleanup = null;
    };
  }
  // A phone-width header has room for a code, not a language name, so
  // each option carries both spellings and this shows the one that fits.
  // The <select> text is the browser's, so it has to be the option text.
  var narrowHeader = window.matchMedia ? window.matchMedia('(max-width: 767px)') : null;
  function syncVariantShortLabels(){
    var narrow = !!(narrowHeader && narrowHeader.matches);
    document.querySelectorAll('[data-docs-variant-select] option[data-docs-variant-short]').forEach(function(option){
      var want = narrow ? option.getAttribute('data-docs-variant-short') : option.getAttribute('data-docs-variant-label');
      if (want && option.textContent !== want) option.textContent = want;
    });
  }
  if (narrowHeader && !window.__fastrDocsShortLabelsWired) {
    window.__fastrDocsShortLabelsWired = true;
    var onNarrowChange = function(){ syncVariantShortLabels(); };
    if (narrowHeader.addEventListener) narrowHeader.addEventListener('change', onNarrowChange);
    else if (narrowHeader.addListener) narrowHeader.addListener(onNarrowChange);
  }
  function initVariantSelectors(){
    syncVariantShortLabels();
    document.querySelectorAll('[data-docs-variant-select]').forEach(function(select){
      if (select.dataset.docsVariantReady === 'true') return;
      select.dataset.docsVariantReady = 'true';
      var currentPath = normalizeDocsPath(select.getAttribute('data-docs-current-path') || location.pathname);
      Array.prototype.forEach.call(select.options, function(option){
        if (normalizeDocsPath(option.value) === currentPath || normalizeDocsPath(option.value) === normalizeDocsPath(location.pathname)) {
          select.value = option.value;
        }
      });
      select.addEventListener('change', function(){
        var destination = select.value;
        if (!destination) return;
        // Variant changes can alter the mounted content slice and the
        // document language, so rebuild the shell from the destination URL
        // instead of keeping a stale selector inside an SPA layout. The
        // option holds a route path; the base is added here.
        location.href = withBase(destination);
      });
    });
  }
  function initVariantActiveLinks(){
    var node = document.querySelector('meta[name="fastr-docs-active-families"]');
    if (!node) return;
    var config;
    try { config = JSON.parse(node.getAttribute('content') || '{}'); } catch (_) { return; }
    if (!config.links || !config.routes) return;

    var state = window.fastrDocsVariantActive = window.fastrDocsVariantActive || {};
    state.config = config;
    state.normalize = normalizeDocsPath;
    state.update = function(path){
      var family = config.routes[state.normalize(path)] || '';
      document.querySelectorAll('header nav a').forEach(function(link){
        var linkFamily = config.links[state.normalize(link.getAttribute('href'))];
        if (!linkFamily) return;
        link.setAttribute('data-cui-activelink-skip', '');
        if (family && linkFamily === family) {
          link.setAttribute('aria-current', 'page');
          link.classList.add('active');
        } else {
          link.removeAttribute('aria-current');
          link.classList.remove('active');
        }
      });
    };
    state.update(location.pathname + location.search);
    if (state.wired) return;
    state.wired = true;
    window.addEventListener('gofastr:navigate', function(event){
      var current = window.fastrDocsVariantActive;
      if (current && current.update) {
        current.update((event.detail && event.detail.path) || (location.pathname + location.search));
      }
      setTimeout(initVariantActiveLinks, 0);
    });
    if (document.body && window.MutationObserver) {
      state.observer = new MutationObserver(function(){
        var current = window.fastrDocsVariantActive;
        if (current && current.update) current.update(location.pathname + location.search);
      });
      state.observer.observe(document.body, {childList:true, subtree:true});
    }
  }
  // The header is in the layout layer GoFastr keeps across client-side
  // navigations, so it is rendered for the page that was loaded first. Every
  // page carries its own header in a template inside the swapped region;
  // this copies the parts that change into the live one: nav tabs, language
  // and version selectors, the search trigger's language and labels, and
  // the document language. On a full load it copies identical markup.
  function syncChrome(){
    var template = document.querySelector('template[data-fastr-docs-chrome]');
    var live = document.querySelector('.fastr-docs-site-header');
    if (!template || !template.content || !live) return;
    var fresh = template.content;
    // The browser chrome color rides on meta theme-color; the template
    // carries the destination's value, the live head keeps the first
    // page's otherwise.
    var freshTheme = fresh.querySelector('meta[name="theme-color"]');
    if (freshTheme) {
      var liveTheme = document.querySelector('meta[name="theme-color"]');
      if (liveTheme) liveTheme.setAttribute('content', freshTheme.getAttribute('content') || '');
    }
    // Compared by their links, not their markup: GoFastr's active-link
    // module adds aria-current to the live anchors, so the markup always
    // differs and a same-language navigation would wipe the active state.
    var linksOf = function(root){
      return Array.prototype.map.call(root.querySelectorAll('a'), function(a){ return a.getAttribute('href') + '|' + a.textContent; }).join(';');
    };
    var current = normalizeDocsPath(location.pathname);
    var markActive = function(root){
      root.querySelectorAll('a[href]').forEach(function(link){
        var href = normalizeDocsPath(link.getAttribute('href'));
        var active = href === current || (link.hasAttribute('data-cui-match-prefix') && current.indexOf(href + '/') === 0);
        if (active) { link.setAttribute('aria-current', 'page'); link.classList.add('active'); }
        else { link.removeAttribute('aria-current'); link.classList.remove('active'); }
      });
    };
    ['.fastr-docs-site-header__links', '.fastr-docs-site-header__mobile-links'].forEach(function(selector){
      var target = live.querySelector(selector);
      var source = fresh.querySelector(selector);
      if (target && source && linksOf(target) !== linksOf(source)) {
        target.replaceChildren(...source.cloneNode(true).childNodes);
        markActive(target);
      }
    });
    var selectors = live.querySelector('.fastr-docs-variant-selectors');
    var freshSelectors = fresh.querySelector('.fastr-docs-variant-selectors');
    if (selectors && freshSelectors && selectors.innerHTML !== freshSelectors.innerHTML) selectors.replaceChildren(...freshSelectors.cloneNode(true).childNodes);
    var trigger = live.querySelector('.fastr-docs-command-trigger');
    var freshTrigger = fresh.querySelector('.fastr-docs-command-trigger');
    if (trigger && freshTrigger) {
      Array.prototype.forEach.call(freshTrigger.attributes, function(attr){
        if (attr.name.indexOf('data-fastr-docs-') === 0 || attr.name === 'aria-label') trigger.setAttribute(attr.name, attr.value);
      });
      var label = trigger.querySelector('.fastr-docs-command-trigger__label');
      var freshLabel = freshTrigger.querySelector('.fastr-docs-command-trigger__label');
      if (label && freshLabel) label.textContent = freshLabel.textContent;
    }
    var freshMenu = fresh.querySelector('.fastr-docs-mobile-nav-trigger');
    if (freshMenu) {
      live.querySelectorAll('.fastr-docs-mobile-nav-trigger').forEach(function(button){
        button.setAttribute('aria-label', freshMenu.getAttribute('aria-label') || '');
      });
    }
    var lang = template.getAttribute('data-fastr-docs-lang');
    if (lang) document.documentElement.setAttribute('lang', lang);
    var dir = template.getAttribute('data-fastr-docs-dir');
    if (dir) document.documentElement.setAttribute('dir', dir);
    var skip = template.getAttribute('data-fastr-docs-skip');
    if (skip) {
      var skipLink = document.querySelector('.skip-link');
      if (skipLink) skipLink.textContent = skip;
    }
  }
  // A theme change in one tab should reach the others. GoFastr's toggle
  // persists under its own key; any storage write whose key mentions theme
  // re-syncs this tab from the same source of truth.
  function watchThemeStorage(){
    if (window.__fastrDocsThemeStorage) return;
    window.__fastrDocsThemeStorage = true;
    window.addEventListener('storage', function(event){
      // GoFastr persists its color scheme under gofastr.colorScheme; the
      // namespaced fastr-docs-theme alias covers projects that mirror the
      // choice themselves. Any other key that merely contains "theme"
      // belongs to a plugin and must not bounce the reader's page.
      if (event && event.key && (event.key === 'fastr-docs-theme' || event.key === 'gofastr.colorScheme')) {
        location.reload();
      }
    });
  }
  // Client-side navigation drops the reading position; the browser only
  // restores it on full loads. Keep the offset across swaps.
  function watchScrollRestoration(){
    if (window.__fastrDocsScrollRestoration || !('scrollRestoration' in history)) return;
    window.__fastrDocsScrollRestoration = true;
    history.scrollRestoration = 'manual';
    var savedScroll = null;
    window.addEventListener('gofastr:navigate', function(){ savedScroll = window.scrollY; });
    window.addEventListener('fastr:navigate', function(){ savedScroll = window.scrollY; });
    window.addEventListener('popstate', function(){
      requestAnimationFrame(function(){
        if (savedScroll != null) { window.scrollTo(0, savedScroll); savedScroll = null; }
      });
    });
    // Passive listeners keep scroll bookkeeping off the main thread, and a
    // theme change re-syncs the browser chrome color with the page.
    window.addEventListener('scroll', function(){ savedScroll = window.scrollY; }, { passive: true });
    var resyncThemeColor = function(){ syncChrome(); };
    window.addEventListener('gofastr:theme', resyncThemeColor);
    window.addEventListener('fastr:theme', resyncThemeColor);
  }
  // Heading anchors copy their link instead of scrolling: the reader is
  // already at the section and wants the URL out of the page.
  function initHeadingAnchors(){
    if (window.__fastrDocsAnchorsReady || !document.body) return;
    window.__fastrDocsAnchorsReady = true;
    document.addEventListener('click', function(event){
      var button = event.target && event.target.closest && event.target.closest('.heading-anchor[data-fastr-docs-anchor]');
      if (!button) return;
      event.preventDefault();
      var hash = button.getAttribute('data-fastr-docs-anchor') || '';
      var url = location.origin + location.pathname + location.search + hash;
      try { history.replaceState(null, '', hash); } catch (_) {}
      var done = function(){
        var label = button.getAttribute('data-anchor-copied') || 'Link copied';
        button.setAttribute('aria-label', label);
      };
      if (navigator.clipboard && typeof navigator.clipboard.writeText === 'function') {
        navigator.clipboard.writeText(url).then(done).catch(done);
      } else {
        var field = document.createElement('textarea');
        field.value = url;
        field.hidden = true;
        document.body.appendChild(field);
        field.select();
        try { document.execCommand('copy'); } catch (_) {}
        field.remove();
        done();
      }
    });
  }
  // Printing captures whatever is open; drawers and the palette are
  // chrome, so they close before the print dialog renders the page.
  function closeOverlaysForPrint(){
    document.querySelectorAll('[data-cui-widget]').forEach(function(widget){
      if (!widget.hasAttribute('hidden')) widget.setAttribute('hidden', '');
    });
  }
  window.addEventListener('beforeprint', closeOverlaysForPrint);
  function init(){
    watchScrollRestoration();
    initHeadingAnchors();
    if (window.__fastrDocsTocCleanup) window.__fastrDocsTocCleanup();
    syncChrome();
    if (window.__fastrDocsBlogSearchCleanup) window.__fastrDocsBlogSearchCleanup();
    if (window.__fastrDocsBlogShareCleanup) window.__fastrDocsBlogShareCleanup();
    document.querySelectorAll('[data-docs-toc-select]').forEach(function(el){ initTocSelect(el); });
    document.querySelectorAll('[data-fastr-docs-blog-search]').forEach(function(el){ initBlogSearch(el); });
    initBlogShare();
    initSidebarState();
    syncDocsDrawerTrigger();
    syncDrawerTriggers();
    syncSectionSelects();
    initSectionSelects();
    watchSectionSelects();
    initPagefindSearch();
    initJSONSearch();
    localizePalette();
    initVariantSelectors();
    initVariantActiveLinks();
    watchPaletteForLocalization();
    watchThemeStorage();
    if (window.__fastrDocsRuntimeReady) return;
    window.__fastrDocsRuntimeReady = true;
    var scheduleInit = function(){ setTimeout(init, 0); };
    // GoFastr's released SPA runtime emits this event after replacing the
    // page body. Keep the older event as a compatibility hook for hosts that
    // still use the pre-SPA runtime.
    window.addEventListener('gofastr:navigate', scheduleInit);
    document.addEventListener('fastr:navigate', scheduleInit);
  }
  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', init);
  else init();
  window.fastrDocs = window.fastrDocs || {};
  window.fastrDocs.initTocSelect = initTocSelect;
  // Shared for plugins: the base and path helpers every asset needs.
  window.fastrDocs.base = docsBase;
  window.fastrDocs.withBase = withBase;
  window.fastrDocs.normalizePath = normalizeDocsPath;
  window.fastrDocs.initSectionSelects = initSectionSelects;
  window.fastrDocs.syncSectionSelects = syncSectionSelects;
  window.fastrDocs.initPagefindSearch = initPagefindSearch;
  window.fastrDocs.initBlogSearch = initBlogSearch;
  window.fastrDocs.initBlogShare = initBlogShare;
  window.fastrDocs.initVariantSelectors = initVariantSelectors;
})();`

// DefaultIconPNG provides one source image for GoFastr's derived PWA icons.
// Projects can replace it with their own image or use BrandConfig for the
// browser-facing logo.
func DefaultIconPNG() []byte {
	const size = 512
	canvas := image.NewRGBA(image.Rect(0, 0, size, size))
	draw.Draw(canvas, canvas.Bounds(), &image.Uniform{C: color.RGBA{R: 247, G: 245, B: 239, A: 255}}, image.Point{}, draw.Src)
	ink := color.RGBA{R: 28, G: 31, B: 29, A: 255}
	orange := color.RGBA{R: 236, G: 113, B: 49, A: 255}
	// A simple rounded-ish square mark with three rising bars. The generated
	// icon is intentionally brand-neutral and remains legible at 16px.
	for y := 108; y < 404; y++ {
		for x := 108; x < 404; x++ {
			dx, dy := x-256, y-256
			if dx*dx+dy*dy < 148*148 && dx*dx+dy*dy > 128*128 {
				canvas.Set(x, y, ink)
			}
		}
	}
	for _, bar := range []struct{ x, top int }{{205, 275}, {250, 220}, {295, 165}} {
		for y := bar.top; y < 360; y++ {
			for x := bar.x; x < bar.x+25; x++ {
				canvas.Set(x, y, orange)
			}
		}
	}
	var body bytes.Buffer
	_ = png.Encode(&body, canvas)
	return body.Bytes()
}
