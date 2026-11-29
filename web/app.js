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
const fullCt = async ref => (await fetch(`/local/ciphertexts/${ref}`, { headers: HEAD })).text()

const ctCard = ({ label, ct }) => `<div class="ct">
  <div class="ct-head"><b>${esc(label)}</b><span>level ${ct.level} · scale 2^${ct.log2_scale}</span></div>
  <div class="ct-preview">${esc(ct.preview)}</div>
  <div class="ct-foot"><span>${num(ct.size_bytes)} byte · ${num(ct.base64_len)} karakter Base64</span>
    <div><button type="button" class="small" data-copy="${ct.ref}">Salin</button><button type="button" class="small" data-view="${ct.ref}">Lihat penuh</button></div></div>
</div>`

function valueCard(label, v, extra = '') {
  if (/^Saldo/.test(label)) lastBalance = v.raw
  return `<div class="value ${v.negative ? 'negative' : ''}">
  <div class="label">${label}${v.negative ? '<span class="tag bad">Saldo negatif</span>' : ''}</div>
  <div class="big">${rp(v.rounded)}</div>
  <div class="raw">mentah ${v.raw}</div>${extra}
</div>`
}

const kv = rows => `<dl class="kv">${rows.map(([k, v]) => `<dt>${k}</dt><dd>${v}</dd>`).join('')}</dl>`

const pair = (cts, right) => `<div class="pair">
  <div><p class="col-title">Ciphertext</p><div class="stack">${cts.map(ctCard).join('')}</div></div>
  <div><p class="col-title">Hasil dekripsi</p><div class="stack">${right}</div></div>
</div>`

const errorBox = e => `<div class="error" role="alert"><code>${e.status || ''} ${esc(e.code || 'error')}</code> dari ${e.source === 'server' ? 'server' : 'klien'}: ${esc(e.message || e)}</div>`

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
      out.innerHTML = errorBox(e)
    }
    btn.disabled = false
  })
}

bind('activate', async f => {
  const r = await post('/local/accounts', f)
  await loadAccounts(r.account.user_id)
  const info = kv([['keygen sk + pk', `${r.keygen_ms} ms`], ['keygen rk', `${r.relin_keygen_ms} ms`],
    ['parameter', `${num(r.sizes.parameters)} byte`], ['pk', `${num(r.sizes.public_key)} byte`], ['rk', `${num(r.sizes.relinearization_key)} byte`]])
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
    ['metadata', `[${r.metadata_plain.join(', ')}]`], ['transaction_id', esc(r.transaction_id)]])
  return pair([...r.sent, ...r.received], valueCard('Tagihan', r.total, info) + valueCard('Saldo baru', r.balance))
})

const idText = (r, empty) => r.clean ? (r.known ? esc(r.id || empty) : `#${r.int} tidak ada di mapping`) : `tidak dapat dipulihkan (${r.raw})`
const mini = ct => `<button type="button" class="mini" data-view="${ct.ref}">…${esc(ct.preview.slice(-20))}</button>`

bind('history', async () => {
  const rows = await api(`/local/accounts/${user()}/transactions`)
  if (!rows.length) return '<p class="status">Belum ada transaksi.</p>'
  return `<div class="table"><table>
    <tr><th>Waktu</th><th>Metadata (ct)</th><th>Produk, qty, diskon</th><th>Tagihan (ct)</th><th class="num">Tagihan</th></tr>
    ${rows.map(t => `<tr>
      <td>${new Date(t.created_at).toLocaleString('id-ID')}<small>${esc(t.transaction_id.slice(0, 8))}</small></td>
      <td>${mini(t.metadata_ct)}</td>
      <td>${idText(t.product)} × ${t.quantity.int}<small>diskon ${idText(t.discount, 'tidak ada')}</small><small>[${[t.product, t.quantity, t.discount].map(x => x.raw.toFixed(6)).join(', ')}]</small></td>
      <td>${mini(t.total_ct)}</td>
      <td class="num">${rp(t.total.rounded)}<small>${t.total.raw}</small></td>
    </tr>`).join('')}</table></div>`
})

function addBatchRow() {
  const rows = $('#batch-rows')
  if (rows.children.length >= 8) return
  rows.insertAdjacentHTML('beforeend', `<div class="row">
    <span class="slot">slot ${rows.children.length}</span>
    <select name="p" aria-label="Produk">${productOptions()}</select>
    <select name="d" aria-label="Diskon">${discountOptions()}</select>
    <input name="q" type="number" min="1" step="1" value="1" required aria-label="Kuantitas">
    <button type="button" data-remove aria-label="Hapus item">×</button></div>`)
  renumber()
}
const renumber = () => $$('#batch-rows .slot').forEach((s, i) => { s.textContent = `slot ${i}` })

bind('batch', async (_, form) => {
  const items = $$('.row', form).map(row => ({ product_id: $('[name=p]', row).value, discount_id: $('[name=d]', row).value, quantity: Number($('[name=q]', row).value) }))
  const r = await post(`/local/accounts/${user()}/batch`, { items })
  const sum = items.reduce((a, _, i) => a + r.values[i], 0)
  const want = r.expected.reduce((a, b) => a + b, 0)
  const table = `<div class="table"><table>
    <tr><th>Slot</th><th>Item</th><th class="num">SIMD</th><th class="num">Acuan</th><th class="num">Galat</th></tr>
    ${items.map((it, i) => `<tr><td>${i}</td><td>${esc(it.product_id)} × ${it.quantity}<small>${esc(it.discount_id || 'tanpa diskon')}</small></td>
      <td class="num">${rp(r.values[i])}</td><td class="num">${rp(r.expected[i])}</td><td class="num">${Math.abs(r.values[i] - r.expected[i]).toExponential(1)}</td></tr>`).join('')}
    <tr><th colspan="2">Total</th><th class="num">${rp(sum)}</th><th class="num">${rp(want)}</th><th></th></tr></table></div>`
  return pair([...r.sent, ...r.received], table + kv([['vektor q', `[${r.slots.join(', ')}]`]]))
})

bind('keys', async f => {
  const r = await post('/local/cross-decrypt', f)
  return pair(r.received, valueCard(`Saldo ${esc(f.target)} dibuka dengan sk ${esc(f.key)}`, r.balance))
}, '#cross-form')

$('#import-form').addEventListener('submit', async ev => {
  ev.preventDefault()
  const out = $('#keys .out')
  try {
    const meta = await api('/local/accounts/import', { method: 'POST', body: ev.target.file.files[0] })
    await loadAccounts(meta.user_id)
    out.innerHTML = `<p><span class="tag ok">Akun ${esc(meta.user_id)} berhasil diimpor</span></p>`
  } catch (e) {
    out.innerHTML = errorBox(e)
  }
})

$('#export-btn').addEventListener('click', async () => {
  try {
    const blob = await api(`/local/accounts/${user()}/export`)
    const a = Object.assign(document.createElement('a'), { href: URL.createObjectURL(blob), download: `${user()}-keys.zip` })
    a.click()
    URL.revokeObjectURL(a.href)
  } catch (e) {
    $('#keys .out').innerHTML = errorBox(e)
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

const productOptions = () => catalog.products.map(p => `<option value="${esc(p.product_id)}">${esc(p.name)} · ${rp(p.price)}${p.active ? '' : ' (nonaktif)'}</option>`).join('')
const discountOptions = () => '<option value="">Tanpa diskon</option>' + catalog.discounts.map(d => `<option value="${esc(d.discount_id)}">${esc(d.discount_id)} · ${d.rate * 100}% − ${rp(d.fixed_amount)}${d.active ? '' : ' (nonaktif)'}</option>`).join('')

function estimate() {
  const f = Object.fromEntries(new FormData($('#transact form')))
  const p = catalog.products.find(x => x.product_id === f.product_id)
  if (!p) return
  const d = catalog.discounts.find(x => x.discount_id === f.discount_id) || { rate: 0, fixed_amount: 0 }
  const total = p.price * Number(f.quantity) * (1 - d.rate) - d.fixed_amount
  const short = lastBalance !== null && total > lastBalance
  $('#estimate').className = 'estimate' + (short ? ' warn' : '')
  $('#estimate').textContent = `Perkiraan tagihan ${rp(total)}` + (short ? `. Melebihi saldo terakhir ${rp(lastBalance)}, saldo akan negatif.` : '')
}
$('#transact form').addEventListener('input', estimate)

async function loadAccounts(selected) {
  const list = await api('/local/accounts')
  const opts = list.map(a => `<option value="${esc(a.user_id)}">${esc(a.user_id)}</option>`).join('')
  $('#account-select').innerHTML = opts || '<option value="">Belum ada akun</option>'
  $$('.account-options').forEach(s => { s.innerHTML = opts })
  let saved = null
  try { saved = localStorage.account } catch {}
  $('#account-select').value = selected || (list.some(a => a.user_id === saved) ? saved : list[0]?.user_id || '')
  const a = list.find(x => x.user_id === user())
  $('#account-profile').textContent = a ? a.profile : '-'
  try { localStorage.account = user() } catch {}
  lastBalance = null
}
$('#account-select').addEventListener('change', () => loadAccounts(user()))

async function init() {
  let tab = 'activate'
  try { tab = localStorage.tab || tab } catch {}
  show($('#' + tab) ? tab : 'activate')
  await loadAccounts().catch(() => {})
  try {
    const p = await api('/local/profiles')
    $('#profile-select').innerHTML = p.profiles.map(x => `<option value="${x.name}">${x.name} · N = 2^${x.log_n} · ${num(x.max_slots)} slot</option>`).join('')
    $('#profile-select').value = 'standard'
    catalog = await api('/local/catalog')
    $$('.product-select').forEach(s => { s.innerHTML = productOptions() })
    $$('.discount-select').forEach(s => { s.innerHTML = discountOptions() })
    addBatchRow()
    estimate()
  } catch (e) {
    $('#activate .out').innerHTML = errorBox(e)
  }
}
init()
