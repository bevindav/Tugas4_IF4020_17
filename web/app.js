const $ = (q, el = document) => el.querySelector(q)
const $$ = (q, el = document) => [...el.querySelectorAll(q)]
const rp = v => new Intl.NumberFormat('id-ID', { style: 'currency', currency: 'IDR', minimumFractionDigits: 2 }).format(v)
const num = v => v.toLocaleString('id-ID')
const esc = s => String(s).replace(/[&<>"]/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c]))
const user = () => $('#account-select').value
const HEAD = { 'X-CKKS-Client': 'gui' }
let catalog = { products: [], discounts: [] }
let lastBalance = null

async function api(path, opts = {}) {
  const res = await fetch(path, { ...opts, headers: HEAD })
  if (path.endsWith('/export') && res.ok) return res.blob()
  const data = await res.json()
  if (!res.ok) throw data.error
  return data
}
const post = (path, body) => api(path, { method: 'POST', body: JSON.stringify(body) })
const fullCt = async ref => (await fetch('/local/ciphertexts/' + encodeURIComponent(ref), { headers: HEAD })).text()
const list = values => '[' + values.join(', ') + ']'

const ctCard = ({ label, ct }) => `<div class="ct">
  <div class="ct-head"><b>${esc(label)}</b><span>level ${esc(ct.level)} · scale 2^${esc(ct.log2_scale)}</span></div>
  <div class="ct-preview">${esc(ct.preview)}</div>
  <div class="ct-foot"><span>${num(ct.size_bytes)} byte · ${num(ct.base64_len)} karakter Base64</span>
    <div><button type="button" class="small" data-copy="${esc(ct.ref)}">Salin</button><button type="button" class="small" data-view="${esc(ct.ref)}">Lihat penuh</button></div></div>
</div>`

function valueCard(label, v, extra = '') {
  if (label.startsWith('Saldo')) lastBalance = v.raw
  const badge = v.negative ? '<span class="tag bad">Saldo negatif</span>' : ''
  return `<div class="value ${v.negative ? 'negative' : ''}">
  <div class="label">${esc(label)}${badge}</div>
  <div class="big">${rp(v.rounded)}</div>
  <div class="raw">mentah ${esc(v.raw)}</div>${extra}
</div>`
}

const kvRow = ([k, v]) => `<dt>${esc(k)}</dt><dd>${esc(v)}</dd>`
const kv = rows => '<dl class="kv">' + rows.map(kvRow).join('') + '</dl>'

const pair = (cts, right) => '<div class="pair"><div><p class="col-title">Ciphertext</p><div class="stack">' + cts.map(ctCard).join('') +
  '</div></div><div><p class="col-title">Hasil dekripsi</p><div class="stack">' + right + '</div></div></div>'

function showError(out, e) {
  const box = document.createElement('div')
  box.className = 'error'
  box.setAttribute('role', 'alert')
  const from = e.source === 'server' ? 'server' : 'klien'
  box.textContent = `${e.status || ''} ${e.code || 'error'} dari ${from}: ${e.message || e}`
  out.replaceChildren(box)
}

function bind(id, run, sel = 'form') {
  const section = $('#' + id)
  const form = $(sel, section)
  const out = $('.out', section)
  form.addEventListener('submit', async ev => {
    ev.preventDefault()
    const btn = $('button.primary', form)
    btn.disabled = true
    out.innerHTML = '<p class="status">Memproses…</p>'
    try {
      out.innerHTML = await run(Object.fromEntries(new FormData(form)), form)
    } catch (e) {
      showError(out, e)
    }
    btn.disabled = false
  })
}

bind('activate', async f => {
  const r = await post('/local/accounts', f)
  await loadAccounts(r.account.user_id)
  const info = kv([['keygen sk + pk', r.keygen_ms + ' ms'], ['keygen rk', r.relin_keygen_ms + ' ms'],
    ['parameter', num(r.sizes.parameters) + ' byte'], ['pk', num(r.sizes.public_key) + ' byte'], ['rk', num(r.sizes.relinearization_key) + ' byte']])
  return `<p class="notice"><span class="tag ok">Akun ${esc(r.account.user_id)} aktif</span></p>` + pair([...r.sent, ...r.received], valueCard('Saldo awal', r.balance, info))
})

bind('balance', async () => {
  const r = await api(`/local/accounts/${user()}/balance`)
  return pair(r.received, valueCard('Saldo', r.balance))
})

bind('topup', async f => {
  const r = await post(`/local/accounts/${user()}/topup`, { amount: Number(f.amount) })
  return pair([...r.sent, ...r.received], valueCard('Saldo baru', r.balance))
})

bind('transact', async f => {
  const r = await post(`/local/accounts/${user()}/transact`, { product_id: f.product_id, discount_id: f.discount_id, quantity: Number(f.quantity) })
  const info = kv([['acuan plaintext', rp(r.expected_total)], ['galat', Math.abs(r.total.raw - r.expected_total).toExponential(2)],
    ['metadata', list(r.metadata_plain)], ['transaction_id', r.transaction_id]])
  return pair([...r.sent, ...r.received], valueCard('Tagihan', r.total, info) + valueCard('Saldo baru', r.balance))
})

function idText(r, empty) {
  if (!r.clean) return 'tidak dapat dipulihkan (' + r.raw + ')'
  if (!r.known) return '#' + r.int + ' tidak ada di mapping'
  return r.id || empty
}
const mini = ct => `<button type="button" class="mini" data-view="${esc(ct.ref)}">…${esc(ct.preview.slice(-20))}</button>`

function historyRow(t) {
  const raw = list([t.product, t.quantity, t.discount].map(x => x.raw.toFixed(6)))
  return `<tr>
    <td>${esc(new Date(t.created_at).toLocaleString('id-ID'))}<small>${esc(t.transaction_id.slice(0, 8))}</small></td>
    <td>${mini(t.metadata_ct)}</td>
    <td>${esc(idText(t.product))} × ${esc(t.quantity.int)}<small>diskon ${esc(idText(t.discount, 'tidak ada'))}</small><small>${raw}</small></td>
    <td>${mini(t.total_ct)}</td>
    <td class="num">${rp(t.total.rounded)}<small>${esc(t.total.raw)}</small></td>
  </tr>`
}

bind('history', async () => {
  const rows = await api(`/local/accounts/${user()}/transactions`)
  if (!rows.length) return '<p class="status">Belum ada transaksi.</p>'
  return '<div class="table"><table><tr><th>Waktu</th><th>Metadata (ct)</th><th>Produk, qty, diskon</th><th>Tagihan (ct)</th><th class="num">Tagihan</th></tr>' +
    rows.map(historyRow).join('') + '</table></div>'
})

function addBatchRow() {
  const rows = $('#batch-rows')
  if (rows.children.length >= 8) return
  rows.insertAdjacentHTML('beforeend', '<div class="row"><span class="slot"></span>' +
    '<select name="p" aria-label="Produk">' + productOptions() + '</select>' +
    '<select name="d" aria-label="Diskon">' + discountOptions() + '</select>' +
    '<input name="q" type="number" min="1" step="1" value="1" required aria-label="Kuantitas">' +
    '<button type="button" data-remove aria-label="Hapus item">×</button></div>')
  renumber()
}
const renumber = () => $$('#batch-rows .slot').forEach((s, i) => { s.textContent = 'slot ' + i })

function batchRow(it, i, r) {
  return `<tr><td>${i}</td><td>${esc(it.product_id)} × ${esc(it.quantity)}<small>${esc(it.discount_id || 'tanpa diskon')}</small></td>
    <td class="num">${rp(r.values[i])}</td><td class="num">${rp(r.expected[i])}</td><td class="num">${Math.abs(r.values[i] - r.expected[i]).toExponential(1)}</td></tr>`
}

bind('batch', async (_, form) => {
  const items = $$('.row', form).map(row => ({ product_id: $('[name=p]', row).value, discount_id: $('[name=d]', row).value, quantity: Number($('[name=q]', row).value) }))
  const r = await post(`/local/accounts/${user()}/batch`, { items })
  const sum = items.reduce((a, _, i) => a + r.values[i], 0)
  const want = r.expected.reduce((a, b) => a + b, 0)
  const table = '<div class="table"><table><tr><th>Slot</th><th>Item</th><th class="num">SIMD</th><th class="num">Acuan</th><th class="num">Galat</th></tr>' +
    items.map((it, i) => batchRow(it, i, r)).join('') +
    `<tr><th colspan="2">Total</th><th class="num">${rp(sum)}</th><th class="num">${rp(want)}</th><th></th></tr></table></div>`
  return pair([...r.sent, ...r.received], table + kv([['vektor q', list(r.slots)]]))
})

bind('keys', async f => {
  const r = await post('/local/cross-decrypt', f)
  return pair(r.received, valueCard(`Saldo ${f.target} dibuka dengan sk ${f.key}`, r.balance))
}, '#cross-form')

$('#import-form').addEventListener('submit', async ev => {
  ev.preventDefault()
  const out = $('#keys .out')
  try {
    const meta = await api('/local/accounts/import', { method: 'POST', body: ev.target.file.files[0] })
    await loadAccounts(meta.user_id)
    out.innerHTML = `<p><span class="tag ok">Akun ${esc(meta.user_id)} berhasil diimpor</span></p>`
  } catch (e) {
    showError(out, e)
  }
})

$('#export-btn').addEventListener('click', async () => {
  try {
    const blob = await api(`/local/accounts/${user()}/export`)
    const a = Object.assign(document.createElement('a'), { href: URL.createObjectURL(blob), download: user() + '-keys.zip' })
    a.click()
    URL.revokeObjectURL(a.href)
  } catch (e) {
    showError($('#keys .out'), e)
  }
})

document.addEventListener('click', async ev => {
  const t = ev.target.closest('button')
  if (!t) return
  if (t.dataset.section) show(t.dataset.section)
  if (t.dataset.remove !== undefined && $$('#batch-rows .row').length > 1) {
    t.parentElement.remove()
    renumber()
  }
  if (t.dataset.copy) {
    await navigator.clipboard.writeText(await fullCt(t.dataset.copy))
    t.textContent = 'Tersalin'
    setTimeout(() => { t.textContent = 'Salin' }, 1500)
  }
  if (t.dataset.product) {
    $('#transact .product-select').value = t.dataset.product
    estimate()
  }
  if (t.dataset.view) {
    $('#ct-text').value = await fullCt(t.dataset.view)
    $('#ct-dialog').showModal()
  }
})
$('#batch-add').addEventListener('click', addBatchRow)

function show(id) {
  $$('.panel').forEach(p => p.classList.toggle('active', p.id === id))
  $$('.tabs button').forEach(b => b.toggleAttribute('aria-current', b.dataset.section === id))
  if (id === 'transact') estimate()
  try { localStorage.tab = id } catch {}
}

const inactive = x => x.active ? '' : ' (nonaktif)'
const productOption = p => `<option value="${esc(p.product_id)}">${esc(p.name)} · ${rp(p.price)}${inactive(p)}</option>`
const discountOption = d => `<option value="${esc(d.discount_id)}">${esc(d.discount_id)} · ${d.rate * 100}% − ${rp(d.fixed_amount)}${inactive(d)}</option>`
const productCard = p => `<button type="button" class="book" data-product="${esc(p.product_id)}"><span class="cover">${esc(p.name[0])}</span><span class="name">${esc(p.name)}</span><span class="price">${rp(p.price)}</span></button>`
const productOptions = () => catalog.products.map(productOption).join('')
const discountOptions = () => '<option value="">Tanpa diskon</option>' + catalog.discounts.map(discountOption).join('')

function estimate() {
  const f = Object.fromEntries(new FormData($('#transact form')))
  const p = catalog.products.find(x => x.product_id === f.product_id)
  if (!p) return
  $$('.book').forEach(b => b.setAttribute('aria-pressed', b.dataset.product === p.product_id))
  const d = catalog.discounts.find(x => x.discount_id === f.discount_id) || { rate: 0, fixed_amount: 0 }
  const total = p.price * Number(f.quantity) * (1 - d.rate) - d.fixed_amount
  const short = lastBalance !== null && total > lastBalance
  const warning = short ? ' Melebihi saldo terakhir ' + rp(lastBalance) + '.' : ''
  $('#estimate').className = short ? 'estimate warn' : 'estimate'
  $('#estimate').textContent = 'Perkiraan tagihan ' + rp(total) + '.' + warning
}
$('#transact form').addEventListener('input', estimate)

function pickAccount(list, selected) {
  if (selected) return selected
  let saved = null
  try { saved = localStorage.account } catch {}
  if (list.some(a => a.user_id === saved)) return saved
  return list[0]?.user_id || ''
}

async function loadAccounts(selected) {
  const accounts = await api('/local/accounts')
  const opts = accounts.map(a => `<option value="${esc(a.user_id)}">${esc(a.user_id)}</option>`).join('')
  $('#account-select').innerHTML = opts || '<option value="">Belum ada akun</option>'
  $$('.account-options').forEach(s => { s.innerHTML = opts })
  $('#account-select').value = pickAccount(accounts, selected)
  const a = accounts.find(x => x.user_id === user())
  $('#account-profile').textContent = a ? a.profile : '-'
  try { localStorage.account = user() } catch {}
  lastBalance = null
}
$('#account-select').addEventListener('change', () => loadAccounts(user()).catch(e => showError($('#activate .out'), e)))

const profileOption = x => `<option value="${esc(x.name)}">${esc(x.name)} · N = 2^${esc(x.log_n)} · ${num(x.max_slots)} slot</option>`

async function init() {
  let tab = 'activate'
  try { tab = localStorage.tab || tab } catch {}
  show(['activate', 'balance', 'topup', 'transact', 'history', 'batch', 'keys'].includes(tab) ? tab : 'activate')
  await loadAccounts().catch(() => {})
  try {
    const p = await api('/local/profiles')
    $('#profile-select').innerHTML = p.profiles.map(profileOption).join('')
    $('#profile-select').value = 'standard'
    catalog = await api('/local/catalog')
    $$('.product-select').forEach(s => { s.innerHTML = productOptions() })
    $('#products').innerHTML = catalog.products.filter(p => p.active).map(productCard).join('')
    $$('.discount-select').forEach(s => { s.innerHTML = discountOptions() })
    addBatchRow()
    estimate()
  } catch (e) {
    showError($('#activate .out'), e)
  }
}
await init()
