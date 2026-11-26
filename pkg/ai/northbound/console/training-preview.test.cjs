const {test} = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');

function app(respond) {
  const nodes = new Map(), listeners = {}, calls = [];
  function node() {
    return {
      innerHTML: '', textContent: '', hidden: false, isConnected: true, listeners: {},
      classList: {add() {}, remove() {}}, setAttribute() {},
      addEventListener(type, fn) { this.listeners[type] = fn; },
      querySelector(selector) { return this.children[selector]; },
      showModal() {
        for (const child of Object.values(this.children || {})) child.isConnected = false;
        const form = new FormData();
        form.listeners = {};
        form.addEventListener = function(type, fn) { this.listeners[type] = fn; };
        for (const match of this.innerHTML.matchAll(/name="([^"]+)"[^>]*value="([^"]*)"/g)) form.set(match[1], match[2]);
        this.children = {'#modal-form': form, '[type="submit"]': node()};
        for (const match of this.innerHTML.matchAll(/id="([^"]+)"/g)) {
          if (match[1] !== 'modal-form') this.children['#' + match[1]] = node();
        }
        if (this.children['#sft-preview-result']) this.children['#sft-preview-result'].hidden = true;
        this.open = true;
      },
      close() { this.open = false; }
    };
  }
  const getNode = id => {
    if (!nodes.has(id)) nodes.set(id, node());
    return nodes.get(id);
  };
  const context = vm.createContext({
    ConsoleState: {escape: value => String(value ?? '').replaceAll('<', '&lt;'), route: () => ({section: 'jobs'})},
    ConsoleAPI: {create: () => ({request: async (...args) => { calls.push(args); return respond(...args); }})},
    document: {
      body: {dataset: {accountNamespace: 'ai-tenant-a', accountTenant: 'tenant-a', accountUsername: 'admin'}},
      getElementById: getNode, addEventListener(type, fn) { listeners[type] = fn; }
    },
    location: {search: '?demo=local', hash: '#/jobs'}, window: {addEventListener() {}},
    URLSearchParams, setTimeout: () => 0, clearTimeout,
    FormData: class extends FormData {
      constructor(form) { super(); if (form) for (const [key, value] of form) this.set(key, value); }
    }
  });
  vm.runInContext(fs.readFileSync(__dirname + '/ui.js', 'utf8'), context);
  const source = fs.readFileSync(__dirname + '/app.js', 'utf8');
  vm.runInContext(source.replace('  loadRoute();icons();', '  globalThis.testApp = {expired,showModal};'), context);
  const modal = getNode('modal');
  return {
    calls, modal, api: context.testApp,
    get: selector => modal.querySelector(selector),
    open: () => listeners.click({target: {closest: selector => selector === '[data-action]' ? {dataset: {action: 'sft-preview'}} : null}}),
    submit: () => modal.listeners.submit({preventDefault() {}, target: modal.querySelector('#modal-form')})
  };
}

const result = {
  previewOnly: true, pathsResolved: false,
  trainYaml: 'stage: sft\nnum_train_epochs: 2\n# <script>unsafe</script>',
  datasetInfo: {sft_train: {file_name: 'alpaca.json'}},
  note: '仅预览，路径尚未准备。'
};

test('SFT form submits numeric choices with the pinned baseline and renders a persistent text preview', async () => {
  const h = app(async () => result);
  await h.open();
  const form = h.get('#modal-form');
  form.set('epochs', '2'); form.set('learningRate', '0.0002');
  form.set('batchSize', '2'); form.set('maxSequenceLength', '128');
  await h.submit();
  assert.equal(h.calls.length, 1);
  assert.equal(h.calls[0][0], '/api/v1/ai/training/preview');
  assert.equal(h.calls[0][1].method, 'POST');
  const sent = JSON.parse(h.calls[0][1].body);
  const baseline = JSON.parse(fs.readFileSync(__dirname + '/../../training/examples/qwen25-smoke/config.json', 'utf8'));
  Object.assign(baseline.parameters, {epochs: 2, learningRate: 0.0002, batchSize: 2, maxSequenceLength: 128});
  baseline.output.uri = 'artifact://preview/sft';
  assert.deepEqual(sent, baseline);
  assert.equal(h.modal.open, true);
  assert.equal(h.get('#sft-preview-result').hidden, false);
  assert.equal(h.get('#sft-preview-yaml').textContent, result.trainYaml);
  assert.equal(h.get('#sft-preview-yaml').innerHTML, '');
  assert.deepEqual(JSON.parse(h.get('#sft-preview-dataset').textContent), result.datasetInfo);
  assert.equal(h.get('#sft-fields').disabled, false);
  assert.equal(h.get('[type="submit"]').disabled, false);
  form.listeners.input();
  assert.equal(h.get('#sft-preview-result').hidden, true);
  assert.match(h.get('#sft-preview-status').textContent, /重新预览/);
});

test('backend rejection keeps SFT inputs, hides old results and allows a corrected retry', async () => {
  const h = app(async (_, init) => {
    if (JSON.parse(init.body).parameters.batchSize === 0) {
      throw Object.assign(new Error('parameters.batchSize: must be positive'), {status: 400});
    }
    return result;
  });
  await h.open();
  await h.submit();
  h.get('#modal-form').set('batchSize', '0');
  await h.submit();
  assert.equal(h.modal.open, true);
  assert.equal(h.get('#sft-preview-result').hidden, true);
  assert.match(h.get('#modal-error').innerHTML, /parameters.batchSize/);
  assert.equal(h.get('#modal-form').get('batchSize'), '0');
  assert.equal(h.get('#sft-fields').disabled, false);
  assert.equal(h.get('[type="submit"]').disabled, false);
  h.get('#modal-form').set('batchSize', '1');
  await h.submit();
  assert.equal(h.get('#sft-preview-result').hidden, false);
  assert.equal(h.get('#modal-error').textContent, '');
});

test('pending preview locks inputs, prevents duplicate submits and ignores results after session expiry', async () => {
  let finish;
  const h = app(() => new Promise(resolve => { finish = resolve; }));
  await h.open();
  const fields = h.get('#sft-fields'), output = h.get('#sft-preview-result');
  const pending = h.submit();
  assert.equal(fields.disabled, true);
  assert.equal(h.get('[type="submit"]').disabled, true);
  await h.submit();
  await h.open();
  assert.equal(h.calls.length, 1);
  h.api.expired();
  finish(result);
  await pending;
  assert.equal(h.modal.open, false);
  assert.equal(output.hidden, true);
  assert.equal(h.get('#sft-preview-yaml').textContent, '');
});

test('malformed previews show an error; ordinary modal actions still close on success', async () => {
  const h = app(async () => ({trainYaml: 'incomplete'}));
  await h.open();
  await h.submit();
  assert.equal(h.get('#sft-preview-result').hidden, true);
  assert.match(h.get('#modal-error').innerHTML, /不完整/);
  h.api.showModal('Ordinary action', '', async () => {});
  await h.submit();
  assert.equal(h.modal.open, false);
});
