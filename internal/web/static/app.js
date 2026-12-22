(() => {
  'use strict';

  const $ = (id) => document.getElementById(id);

  let state = null;
  let currentEditHost = null;
  let currentGroup = null;
  let groupChecked = new Set();
  let settingsDirty = false;
  let hostsInitialized = false;
  let groupsInitialized = false;
  let toastTimer = 0;

  function h(tag, attrs, ...children) {
    const node = document.createElement(tag);
    const props = attrs || {};
    for (const [key, value] of Object.entries(props)) {
      if (value === null || value === undefined || value === false) continue;
      if (key === 'class') {
        node.className = value;
      } else if (key === 'text') {
        node.textContent = value;
      } else if (key.startsWith('on') && typeof value === 'function') {
        node.addEventListener(key.slice(2), value);
      } else if (value === true) {
        node.setAttribute(key, '');
      } else {
        node.setAttribute(key, String(value));
      }
    }
    for (const child of children.flat()) {
      if (child === null || child === undefined || child === false) continue;
      node.append(child instanceof Node ? child : document.createTextNode(String(child)));
    }
    return node;
  }

  function splitLines(value) {
    return String(value || '')
      .split('\n')
      .map((line) => line.trim())
      .filter(Boolean);
  }

  function splitComma(value) {
    return String(value || '')
      .split(',')
      .map((part) => part.trim())
      .filter(Boolean);
  }

  function hostKey(host) {
    return `${host.source_file || ''}|${host.line_number || 0}|${host.name}`;
  }

  function hostSummary(host) {
    const userHost = [host.user, host.hostname].filter(Boolean).join('@');
    if (!userHost) return '—';
    if (host.port && host.port !== '22') return `${userHost}:${host.port}`;
    return userHost;
  }

  function showError(id, message) {
    const node = $(id);
    if (!node) return;
    node.textContent = message;
    node.classList.remove('hidden');
  }

  function hideError(id) {
    const node = $(id);
    if (!node) return;
    node.textContent = '';
    node.classList.add('hidden');
  }

  function toast(message, kind) {
    const node = $('toast');
    node.textContent = message;
    node.classList.toggle('is-error', kind === 'error');
    node.classList.add('show');
    window.clearTimeout(toastTimer);
    toastTimer = window.setTimeout(() => node.classList.remove('show'), 3400);
  }

  async function api(method, url, body) {
    const options = {
      method,
      headers: { Accept: 'application/json' },
    };
    if (body !== undefined) {
      options.headers['Content-Type'] = 'application/json';
      options.body = JSON.stringify(body);
    }
    let response;
    try {
      response = await fetch(url, options);
    } catch (err) {
      throw new Error('Could not reach the local sshm config server.');
    }
    let data = null;
    try {
      data = await response.json();
    } catch (err) {
      data = null;
    }
    if (!response.ok || !data || data.ok === false) {
      throw new Error((data && data.error) || `Request failed (${response.status})`);
    }
    return data;
  }

  async function withBusy(button, task) {
    if (button) button.disabled = true;
    try {
      await task();
    } finally {
      if (button) button.disabled = false;
    }
  }

  /* Tabs */

  function showTab(name) {
    document.querySelectorAll('.tab').forEach((tab) => {
      const active = tab.dataset.tab === name;
      tab.classList.toggle('is-active', active);
      tab.setAttribute('aria-selected', active ? 'true' : 'false');
    });
    document.querySelectorAll('.panel').forEach((panel) => {
      panel.classList.toggle('is-active', panel.dataset.panel === name);
    });
  }

  document.querySelectorAll('.tab').forEach((tab) => {
    tab.addEventListener('click', () => showTab(tab.dataset.tab));
  });

  /* State */

  function syncHostFileOptions() {
    const select = $('hostFile');
    const previous = select.value;
    select.replaceChildren();
    const files = (state && state.config_files) || [];
    for (const file of files) {
      select.append(h('option', { value: file, text: file }));
    }
    if (previous && files.includes(previous)) {
      select.value = previous;
    } else if (state && state.base_config && files.includes(state.base_config)) {
      select.value = state.base_config;
    }
  }

  function syncJumpOptions() {
    const datalist = $('jumpHostOptions');
    if (!datalist) return;
    datalist.replaceChildren();
    const hosts = (state && state.hosts) || [];
    const jumpTagged = [];
    const others = [];
    for (const host of hosts) {
      const tags = [...(host.tags || []), ...(host.derived_tags || [])].map((t) => t.toLowerCase());
      if (tags.includes('jump') || tags.includes('bastion')) {
        jumpTagged.push(host.name);
      } else {
        others.push(host.name);
      }
    }
    for (const name of [...jumpTagged, ...others]) {
      datalist.append(h('option', { value: name }));
    }
  }

  function applyState(next, forceSettings) {
    state = next;
    $('baseConfig').textContent = state.base_config || '—';
    $('appConfigPath').textContent = state.app_config_path || '—';
    $('hostCount').textContent = String((state.hosts || []).length);
    $('groupCount').textContent = String((state.groups || []).length);

    syncHostFileOptions();
    syncJumpOptions();
    renderHostList();
    renderGroupList();
    if (!settingsDirty || forceSettings) {
      renderSettings();
      settingsDirty = false;
    }
    renderSyncConfig();

    if (!hostsInitialized) {
      hostsInitialized = true;
      selectHost(state.hosts && state.hosts.length ? state.hosts[0] : null);
    }
    if (!groupsInitialized) {
      groupsInitialized = true;
      selectGroup(state.groups && state.groups.length ? state.groups[0] : null);
    }
  }

  async function loadState(force) {
    try {
      const data = await api('GET', '/api/state');
      if (force) settingsDirty = false;
      applyState(data.state, force);
      if (force) {
        if (currentEditHost) {
          const match = state.hosts.find((host) => hostKey(host) === hostKey(currentEditHost));
          selectHost(match || state.hosts[0] || null);
        }
        if (currentGroup) {
          const match = state.groups.find((group) => group.name.toLowerCase() === currentGroup.name.toLowerCase());
          selectGroup(match || state.groups[0] || null);
        } else {
          selectGroup(state.groups[0] || null);
        }
      }
    } catch (err) {
      toast(err.message, 'error');
      if (!state) {
        const hostList = $('hostList');
        hostList.replaceChildren(h('div', { class: 'empty', text: err.message }));
      }
    }
  }

  /* Hosts */

  function renderHostList() {
    const list = $('hostList');
    if (!state) {
      list.replaceChildren(h('div', { class: 'empty', text: 'Loading…' }));
      return;
    }
    const query = $('hostFilter').value.trim().toLowerCase();
    const terms = query.split(/\s+/).filter(Boolean);
    const hosts = state.hosts.filter((host) => {
      if (!terms.length) return true;
      const haystack = [
        host.name,
        host.hostname,
        host.user,
        host.port,
        host.source_file,
        ...(host.tags || []),
        ...(host.derived_tags || []),
      ]
        .join(' ')
        .toLowerCase();
      return terms.every((term) => haystack.includes(term));
    });

    if (!hosts.length) {
      const text = state.hosts.length
        ? 'No hosts match this filter.'
        : 'No SSH hosts yet. Create one to get started.';
      list.replaceChildren(h('div', { class: 'empty', text }));
      return;
    }

    const selectedKey = currentEditHost ? hostKey(currentEditHost) : null;
    list.replaceChildren(
      ...hosts.map((host) => {
        const selected = selectedKey === hostKey(host);
        const subParts = [];
        if (host.hostname) subParts.push(hostSummary(host));
        if (host.source_file) subParts.push(host.source_file);
        const item = h(
          'button',
          {
            type: 'button',
            class: `item${selected ? ' is-selected' : ''}`,
            role: 'option',
            'aria-selected': selected ? 'true' : 'false',
            onclick: () => selectHost(host),
          },
          h('span', { class: 'item-title', text: host.name }),
          h('span', { class: 'item-sub', text: subParts.join(' · ') || '—' })
        );
        const explicitTags = host.tags || [];
        const allTags = [...explicitTags, ...(host.derived_tags || [])];
        if (allTags.length) {
          const tags = h('span', { class: 'item-tags' });
          for (const tag of allTags) {
            const derived = !explicitTags.some((t) => t.toLowerCase() === tag.toLowerCase());
            tags.append(h('span', { class: derived ? 'tag tag-derived' : 'tag', text: tag }));
          }
          item.append(tags);
        }
        return item;
      })
    );
  }

  function selectHost(host) {
    currentEditHost = host;
    hideError('hostError');
    resetHostForm();
    renderHostList();
  }

  function resetHostForm() {
    const host = currentEditHost;
    $('hostFormTitle').textContent = host ? `Edit ${host.name}` : 'New host';
    if (host) {
      const location = host.source_file || 'SSH config';
      $('hostFormMeta').textContent = host.line_number
        ? `${location} · line ${host.line_number}`
        : location;
    } else {
      const base = state && state.base_config ? state.base_config : 'your SSH config';
      $('hostFormMeta').textContent = `Add a host to ${base}.`;
    }
    $('hostEditingBadge').classList.toggle('hidden', !host);
    $('hostDeleteBtn').classList.toggle('hidden', !host);
    $('hostFileField').classList.toggle('hidden', !!host);
    $('hostSaveBtn').textContent = host ? 'Save changes' : 'Add host';

    $('hostName').value = host ? host.name : '';
    $('hostHostname').value = host ? host.hostname : '';
    $('hostUser').value = host ? host.user : '';
    $('hostPort').value = host ? host.port : '';
    $('hostIdentity').value = host ? host.identity : '';
    const tags = host ? [...(host.tags || [])] : [];
    $('hostTags').value = tags.join(', ');
    $('hostIsJump').checked = tags.some((t) => ['jump', 'bastion'].includes(t.toLowerCase()));
    $('hostProxyJump').value = host ? host.proxy_jump : '';
    $('hostRequestTTY').value = host ? host.request_tty || '' : '';
    $('hostExtraIdentities').value = host ? (host.extra_identities || []).join('\n') : '';
    $('hostProxyCommand').value = host ? host.proxy_command : '';
    $('hostOptions').value = host ? host.options : '';
    $('hostRemoteCommand').value = host ? host.remote_command : '';
    if (state && state.base_config && (state.config_files || []).includes(state.base_config)) {
      $('hostFile').value = state.base_config;
    }
  }

  function collectHostPayload() {
    const tags = splitComma($('hostTags').value);
    const hasJumpTag = tags.some((t) => ['jump', 'bastion'].includes(t.toLowerCase()));
    if ($('hostIsJump').checked && !hasJumpTag) {
      tags.push('jump');
    } else if (!$('hostIsJump').checked && hasJumpTag) {
      for (let i = tags.length - 1; i >= 0; i--) {
        if (tags[i].toLowerCase() === 'jump') tags.splice(i, 1);
      }
    }
    return {
      name: $('hostName').value.trim(),
      hostname: $('hostHostname').value.trim(),
      user: $('hostUser').value.trim(),
      port: $('hostPort').value.trim(),
      identity: $('hostIdentity').value.trim(),
      extra_identities: splitLines($('hostExtraIdentities').value),
      proxy_jump: $('hostProxyJump').value.trim(),
      proxy_command: $('hostProxyCommand').value.trim(),
      options: $('hostOptions').value.trim(),
      remote_command: $('hostRemoteCommand').value.trim(),
      request_tty: $('hostRequestTTY').value,
      tags,
      file: $('hostFile').value,
    };
  }

  $('hostForm').addEventListener('submit', (event) => {
    event.preventDefault();
    hideError('hostError');
    const payload = collectHostPayload();
    if (!payload.name) {
      showError('hostError', 'Host alias is required.');
      $('hostName').focus();
      return;
    }
    if (!payload.hostname) {
      showError('hostError', 'Hostname or IP is required.');
      $('hostHostname').focus();
      return;
    }

    const editing = currentEditHost;
    if (editing) {
      payload.old_name = editing.name;
      payload.source_file = editing.source_file;
      payload.line_number = editing.line_number;
    }

    withBusy($('hostSaveBtn'), async () => {
      try {
        const data = await api(editing ? 'PUT' : 'POST', '/api/hosts', payload);
        applyState(data.state);
        const saved =
          data.state.hosts.find(
            (host) => host.name === payload.name && (!editing || host.source_file === editing.source_file)
          ) || data.state.hosts.find((host) => host.name === payload.name);
        selectHost(saved || null);
        toast(editing ? `Saved ${payload.name}` : `Added ${payload.name}`);
      } catch (err) {
        showError('hostError', err.message);
        toast(err.message, 'error');
      }
    });
  });

  $('newHostBtn').addEventListener('click', () => {
    selectHost(null);
    $('hostName').focus();
  });

  $('hostResetBtn').addEventListener('click', () => {
    hideError('hostError');
    resetHostForm();
  });

  $('hostDeleteBtn').addEventListener('click', () => {
    const host = currentEditHost;
    if (!host) return;
    const location = host.source_file || 'the SSH config';
    if (!window.confirm(`Delete host "${host.name}" from ${location}?`)) return;
    withBusy($('hostDeleteBtn'), async () => {
      try {
        const data = await api('DELETE', '/api/hosts', {
          name: host.name,
          source_file: host.source_file,
          line_number: host.line_number,
        });
        applyState(data.state);
        selectHost(data.state.hosts[0] || null);
        toast(`Deleted ${host.name}`);
      } catch (err) {
        showError('hostError', err.message);
        toast(err.message, 'error');
      }
    });
  });

  $('hostFilter').addEventListener('input', renderHostList);

  /* Groups */

  function renderGroupList() {
    const list = $('groupList');
    if (!state) {
      list.replaceChildren(h('div', { class: 'empty', text: 'Loading…' }));
      return;
    }
    const query = $('groupFilter').value.trim().toLowerCase();
    const groups = state.groups.filter((group) => {
      if (!query) return true;
      const haystack = [group.name, ...(group.hosts || [])].join(' ').toLowerCase();
      return query.split(/\s+/).filter(Boolean).every((term) => haystack.includes(term));
    });

    if (!groups.length) {
      const text = state.groups.length
        ? 'No groups match this filter.'
        : 'No saved groups yet. Create one to open several hosts in tmux.';
      list.replaceChildren(h('div', { class: 'empty', text }));
      return;
    }

    list.replaceChildren(
      ...groups.map((group) => {
        const selected = currentGroup && currentGroup.name.toLowerCase() === group.name.toLowerCase();
        const count = (group.hosts || []).length;
        const preview = (group.hosts || []).slice(0, 3).join(', ');
        const suffix = count > 3 ? ', …' : '';
        const sub = count
          ? `${count} host${count === 1 ? '' : 's'} · ${preview}${suffix}`
          : 'No hosts yet';
        return h(
          'button',
          {
            type: 'button',
            class: `item${selected ? ' is-selected' : ''}`,
            role: 'option',
            'aria-selected': selected ? 'true' : 'false',
            onclick: () => selectGroup(group),
          },
          h('span', { class: 'item-title', text: group.name }),
          h('span', { class: 'item-sub', text: sub })
        );
      })
    );
  }

  function selectGroup(group) {
    currentGroup = group ? { name: group.name, hosts: [...(group.hosts || [])] } : null;
    hideError('groupError');
    resetGroupForm();
    renderGroupList();
  }

  function resetGroupForm() {
    const group = currentGroup;
    $('groupFormTitle').textContent = group ? `Edit ${group.name}` : 'New group';
    $('groupEditingBadge').classList.toggle('hidden', !group);
    $('groupDeleteBtn').classList.toggle('hidden', !group);
    $('groupSaveBtn').textContent = group ? 'Save changes' : 'Create group';
    $('groupName').value = group ? group.name : '';
    $('groupHostFilter').value = '';
    groupChecked = new Set(group ? group.hosts : []);
    renderGroupHosts();
  }

  function updateGroupSelectedCount() {
    const count = groupChecked.size;
    $('groupSelectedCount').textContent = `${count} selected`;
  }

  function renderGroupHosts() {
    const container = $('groupHosts');
    if (!state) {
      container.replaceChildren(h('div', { class: 'empty', text: 'Loading…' }));
      return;
    }
    const query = $('groupHostFilter').value.trim().toLowerCase();
    const names = [];
    const seen = new Set();
    const addName = (name) => {
      if (!name || seen.has(name)) return;
      seen.add(name);
      names.push(name);
    };
    for (const host of state.hosts) addName(host.name);
    for (const name of groupChecked) addName(name);

    const visible = names.filter((name) => !query || name.toLowerCase().includes(query));
    if (!visible.length) {
      container.replaceChildren(
        h('div', {
          class: 'empty',
          text: names.length ? 'No hosts match this filter.' : 'No hosts in your SSH config yet.',
        })
      );
      updateGroupSelectedCount();
      return;
    }

    const rows = visible.map((name) => {
      const host = state.hosts.find((candidate) => candidate.name === name) || null;
      const checked = groupChecked.has(name);
      const checkbox = h('input', { type: 'checkbox', 'aria-label': `Include ${name}` });
      checkbox.checked = checked;
      const row = h(
        'label',
        {
          class: `check-row${checked ? ' is-checked' : ''}${host ? '' : ' is-missing'}`,
        },
        checkbox,
        h(
          'span',
          { class: 'check-main' },
          h('strong', { text: name }),
          h('small', { text: host ? hostSummary(host) : 'not in SSH config' })
        )
      );
      checkbox.addEventListener('change', () => {
        if (checkbox.checked) {
          groupChecked.add(name);
        } else {
          groupChecked.delete(name);
        }
        row.classList.toggle('is-checked', checkbox.checked);
        updateGroupSelectedCount();
      });
      return row;
    });
    container.replaceChildren(...rows);
    updateGroupSelectedCount();
  }

  $('groupForm').addEventListener('submit', (event) => {
    event.preventDefault();
    hideError('groupError');
    const name = $('groupName').value.trim();
    const hosts = Array.from(groupChecked);
    if (!name) {
      showError('groupError', 'Group name is required.');
      $('groupName').focus();
      return;
    }
    if (!hosts.length) {
      showError('groupError', 'Select at least one host for this group.');
      return;
    }
    const previous = currentGroup ? currentGroup.name : '';

    withBusy($('groupSaveBtn'), async () => {
      try {
        const data = await api('POST', '/api/groups', { previous, name, hosts });
        applyState(data.state);
        const saved = data.state.groups.find(
          (group) => group.name.toLowerCase() === name.toLowerCase()
        );
        selectGroup(saved || null);
        toast(previous ? `Saved ${name}` : `Created ${name}`);
      } catch (err) {
        showError('groupError', err.message);
        toast(err.message, 'error');
      }
    });
  });

  $('newGroupBtn').addEventListener('click', () => {
    selectGroup(null);
    $('groupName').focus();
  });

  $('groupResetBtn').addEventListener('click', () => {
    hideError('groupError');
    resetGroupForm();
  });

  $('groupDeleteBtn').addEventListener('click', () => {
    const group = currentGroup;
    if (!group) return;
    if (!window.confirm(`Delete group "${group.name}"?`)) return;
    withBusy($('groupDeleteBtn'), async () => {
      try {
        const data = await api('DELETE', '/api/groups', { name: group.name });
        applyState(data.state);
        selectGroup(data.state.groups[0] || null);
        toast(`Deleted ${group.name}`);
      } catch (err) {
        showError('groupError', err.message);
        toast(err.message, 'error');
      }
    });
  });

  $('groupFilter').addEventListener('input', renderGroupList);
  $('groupHostFilter').addEventListener('input', renderGroupHosts);

  /* Settings */

  function renderSettings() {
    if (!state || !state.settings) return;
    const settings = state.settings;
    $('settingUpdates').checked = !!settings.check_for_updates;
    $('settingFocusSearch').checked = !!settings.focus_search_on_start;
    $('settingPing').checked = !!settings.ping_on_start;
    $('settingRecent').value = String(settings.recent_tmux_sessions ?? 10);
    $('settingQuitKeys').value = (settings.quit_keys || []).join(', ');
    $('settingDisableEsc').checked = !!settings.disable_esc_quit;
    $('settingTravelJump').value = settings.travel_jump_host || '';
  }

  function renderSyncConfig() {
    if (!state || !state.github_sync) return;
    const gs = state.github_sync;
    $('syncRepo').value = gs.repo || '';
    $('syncBranch').value = gs.branch || 'main';
    $('syncPath').value = gs.path || 'ssh/config';
    $('syncTarget').value = gs.local_target || 'include';
    $('syncGroups').checked = !!gs.sync_groups;
    $('syncToken').value = '';
    if (gs.token_configured) {
      $('syncTokenInfo').textContent = gs.token_source === 'env'
        ? 'Using token from environment variable (SSHM_GITHUB_TOKEN / GITHUB_TOKEN).'
        : 'Token is saved in config.json (0600). Leave blank to keep existing.';
    } else {
      $('syncTokenInfo').textContent = 'No token configured yet. Save a PAT or set SSHM_GITHUB_TOKEN.';
    }
    if (gs.configured && gs.last_synced_at) {
      $('syncStatusSummary').textContent = `Configured (${gs.repo}) · Last synced: ${gs.last_synced_at}`;
    } else if (gs.configured) {
      $('syncStatusSummary').textContent = `Configured (${gs.repo})`;
    }
  }

  $('settingsForm').addEventListener('input', () => {
    settingsDirty = true;
  });
  $('settingsForm').addEventListener('change', () => {
    settingsDirty = true;
  });

  $('settingsForm').addEventListener('submit', (event) => {
    event.preventDefault();
    hideError('settingsError');
    const recentRaw = $('settingRecent').value.trim();
    const recent = Number(recentRaw);
    if (recentRaw === '' || !Number.isInteger(recent) || recent < 0 || recent > 1000) {
      showError('settingsError', 'Recent tmux sessions must be a whole number between 0 and 1000.');
      $('settingRecent').focus();
      return;
    }
    const quitKeys = splitComma($('settingQuitKeys').value);
    if (!quitKeys.length) {
      showError('settingsError', 'Add at least one quit key.');
      $('settingQuitKeys').focus();
      return;
    }
    const payload = {
      check_for_updates: $('settingUpdates').checked,
      focus_search_on_start: $('settingFocusSearch').checked,
      ping_on_start: $('settingPing').checked,
      recent_tmux_sessions: recent,
      travel_jump_host: $('settingTravelJump').value.trim(),
      quit_keys: quitKeys,
      disable_esc_quit: $('settingDisableEsc').checked,
    };
    withBusy($('settingsSaveBtn'), async () => {
      try {
        const data = await api('PUT', '/api/settings', payload);
        settingsDirty = false;
        applyState(data.state, true);
        toast('Settings saved');
      } catch (err) {
        showError('settingsError', err.message);
        toast(err.message, 'error');
      }
    });
  });

  $('settingsResetBtn').addEventListener('click', () => {
    hideError('settingsError');
    settingsDirty = false;
    renderSettings();
  });

  /* GitHub Sync */

  $('syncForm').addEventListener('submit', (event) => {
    event.preventDefault();
    hideError('syncError');
    const repo = $('syncRepo').value.trim();
    if (!repo) {
      showError('syncError', 'Repository (owner/repo) is required.');
      $('syncRepo').focus();
      return;
    }
    const payload = {
      repo,
      branch: $('syncBranch').value.trim(),
      path: $('syncPath').value.trim(),
      local_target: $('syncTarget').value,
      sync_groups: $('syncGroups').checked,
      token: $('syncToken').value.trim(),
    };
    withBusy($('syncSaveBtn'), async () => {
      try {
        const data = await api('PUT', '/api/sync/config', payload);
        applyState(data.state);
        toast('GitHub sync settings saved');
      } catch (err) {
        showError('syncError', err.message);
        toast(err.message, 'error');
      }
    });
  });

  $('syncCheckBtn').addEventListener('click', () => {
    hideError('syncError');
    withBusy($('syncCheckBtn'), async () => {
      try {
        const data = await api('GET', '/api/sync/status');
        const st = data.status;
        $('syncStatusSummary').textContent =
          `State: ${st.state} · Local: ${st.local_path || '—'} · Remote: ${st.repo || '—'}:${st.remote_path || '—'}`;
        toast(`Sync status: ${st.state}`);
      } catch (err) {
        showError('syncError', err.message);
        toast(err.message, 'error');
      }
    });
  });

  $('syncPullBtn').addEventListener('click', () => {
    hideError('syncError');
    withBusy($('syncPullBtn'), async () => {
      try {
        const data = await api('POST', '/api/sync/pull', { force: false });
        applyState(data.state);
        $('syncStatusSummary').textContent = data.result.message;
        toast(data.result.message);
      } catch (err) {
        showError('syncError', err.message);
        toast(err.message, 'error');
      }
    });
  });

  $('syncPushBtn').addEventListener('click', () => {
    hideError('syncError');
    withBusy($('syncPushBtn'), async () => {
      try {
        const data = await api('POST', '/api/sync/push', { force: false });
        applyState(data.state);
        $('syncStatusSummary').textContent = data.result.message;
        toast(data.result.message);
      } catch (err) {
        showError('syncError', err.message);
        toast(err.message, 'error');
      }
    });
  });

  /* Global actions */

  $('refreshBtn').addEventListener('click', () => {
    loadState(true);
  });

  loadState(false);
})();
