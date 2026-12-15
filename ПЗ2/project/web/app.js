// dApp client: MetaMask or local anvil RPC.

const FUNDING_ABI = [
  "function campaignCount() view returns (uint256)",
  "function feeBps() view returns (uint16)",
  "function treasury() view returns (address)",
  "function pendingFees() view returns (uint256)",
  "function createCampaign(uint128 goal, uint64 duration, string metadataURI) returns (uint256)",
  "function contribute(uint256 id) payable",
  "function withdraw(uint256 id)",
  "function claimRefund(uint256 id)",
  "function claimReward(uint256 id)",
  "function withdrawFees()",
  "function pause()",
  "function unpause()",
  "function setFeeBps(uint16 newFeeBps)",
  "function setTreasury(address newTreasury)",
  "function stateOf(uint256 id) view returns (uint8)",
  "function getCampaigns(uint256 offset, uint256 limit) view returns (tuple(uint256 id, address author, uint128 goal, uint128 pledged, uint64 deadline, uint64 createdAt, bool withdrawn, uint8 status, string metadataURI)[])",
  "function contributionOf(uint256 id, address account) view returns (uint256)",
  "function hasClaimedReward(uint256 id, address account) view returns (bool)",
  "function rewardPreview(uint256 id, address account) view returns (uint256)",
  "function hasRole(bytes32 role, address account) view returns (bool)",
  "function DEFAULT_ADMIN_ROLE() view returns (bytes32)",
  "function PAUSER_ROLE() view returns (bytes32)",
  "event CampaignCreated(uint256 indexed id, address indexed author, uint128 goal, uint64 deadline, string metadataURI)",
  "event Contribution(uint256 indexed id, address indexed contributor, uint256 amount, uint128 pledged)",
  "event FundsWithdrawn(uint256 indexed id, address indexed author, uint256 net, uint256 fee)",
  "event RefundClaimed(uint256 indexed id, address indexed contributor, uint256 amount)",
  "event RewardClaimed(uint256 indexed id, address indexed contributor, uint256 amount)",
  "event FeesWithdrawn(address indexed treasury, uint256 amount)",
  "event FeeUpdated(uint16 oldFeeBps, uint16 newFeeBps)",
  "event TreasuryUpdated(address indexed oldTreasury, address indexed newTreasury)",
  "event Paused(address account)",
  "event Unpaused(address account)",
  "error NotAuthor(address account)",
  "error CampaignNotFound(uint256 id)",
  "error InvalidGoal()",
  "error InvalidDuration()",
  "error EmptyMetadata()",
  "error CampaignInactive(uint256 id)",
  "error ZeroAmount()",
  "error AmountTooLarge()",
  "error NotCampaignAuthor(uint256 id, address account)",
  "error NothingToClaim(uint256 id, address account)",
  "error AlreadyClaimed(uint256 id, address account)",
  "error FeeTooHigh(uint16 feeBps)",
  "error ZeroAddress()",
  "error NotTreasury(address account)",
  "error NoFees()",
  "error TransferFailed(address to, uint256 amount)",
  "error EnforcedPause()",
  "error ExpectedPause()",
  "error ReentrancyGuardReentrantCall()",
  "error AccessControlUnauthorizedAccount(address account, bytes32 neededRole)",
];

const REGISTRY_ABI = [
  "function registerAuthor(address account, string name, string metadataURI)",
  "function isAuthor(address account) view returns (bool)",
  "function authorsCount() view returns (uint256)",
  "event AuthorRegistered(address indexed account, string name, string metadataURI, uint64 at)",
  "event AuthorRevoked(address indexed account)",
  "error ZeroAddress()",
  "error EmptyName()",
  "error AlreadyRegistered(address account)",
  "error NotRegistered(address account)",
  "error InvalidRange()",
  "error AccessControlUnauthorizedAccount(address account, bytes32 neededRole)",
];

const TOKEN_ABI = [
  "function balanceOf(address account) view returns (uint256)",
  "function symbol() view returns (string)",
  "event Transfer(address indexed from, address indexed to, uint256 value)",
];

const STATE = ["Немає", "Активна", "Успішна", "Провалена", "Виплачена"];
const STATE_CLASS = ["badge-muted", "badge-active", "badge-success", "badge-failed", "badge-paid"];
const EVENT_LABEL = {
  CampaignCreated: "Створено кампанію",
  Contribution: "Новий внесок",
  FundsWithdrawn: "Автор забрав кошти",
  RefundClaimed: "Повернено внесок",
  RewardClaimed: "Отримано винагороду",
  FeesWithdrawn: "Знято комісію платформи",
  FeeUpdated: "Змінено комісію",
  TreasuryUpdated: "Змінено скарбницю",
  AuthorRegistered: "Зареєстровано автора",
  AuthorRevoked: "Відкликано автора",
  Paused: "Контракт зупинено",
  Unpaused: "Контракт відновлено",
};

const ERRORS = {
  AlreadyRegistered: "Автора з такою адресою вже зареєстровано",
  NotRegistered: "Адресу не знайдено в реєстрі авторів",
  EmptyName: "Ім’я не може бути порожнім",
  InvalidRange: "Некоректний діапазон посторінкового читання",
  ReentrancyGuardReentrantCall: "Повторний вхід заблоковано",
  ExpectedPause: "Контракт не перебуває на паузі",
  ZeroAddress: "Адреса не може бути нульовою",
  NotAuthor: "Ця адреса не має статусу автора",
  CampaignNotFound: "Кампанію не знайдено",
  InvalidGoal: "Ціль має бути більшою за нуль",
  InvalidDuration: "Некоректна тривалість кампанії",
  EmptyMetadata: "Додайте опис кампанії",
  CampaignInactive: "Кампанія вже не в активному стані",
  ZeroAmount: "Сума внеску має бути більшою за нуль",
  AmountTooLarge: "Сума завелика",
  NotCampaignAuthor: "Забрати кошти може лише автор кампанії",
  NothingToClaim: "Немає коштів або внеску для цієї дії",
  AlreadyClaimed: "Винагороду вже отримано",
  FeeTooHigh: "Комісія перевищує 10 %",
  NotTreasury: "Дію може виконати лише скарбниця",
  NoFees: "Немає накопичених комісій",
  TransferFailed: "Переказ коштів не вдався",
  EnforcedPause: "Контракт зупинено адміністратором",
  AccessControlUnauthorizedAccount: "Недостатньо прав для цієї дії",
};

let config, provider, signer, account, mode = "none";
let funding, registry, token;
let campaigns = [];
let refreshTimer = null;
let toastSeq = 0;

const $ = (id) => document.getElementById(id);
const short = (a) => (a ? a.slice(0, 6) + "…" + a.slice(-4) : "");
const eth = (v) => Number(ethers.formatEther(v)).toLocaleString("uk-UA", { maximumFractionDigits: 4 });
const esc = (s) => String(s ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));

async function init() {
  config = await (await fetch("config.json")).json();
  funding = new ethers.Contract(config.crowdfunding, FUNDING_ABI);
  registry = new ethers.Contract(config.registry, REGISTRY_ABI);
  token = new ethers.Contract(config.token, TOKEN_ABI);

  $("connect").addEventListener("click", connect);
  $("refresh").addEventListener("click", refresh);
  $("account-select").addEventListener("change", switchAccount);
  $("create-form").addEventListener("submit", onCreate);
  $("author-form").addEventListener("submit", onRegisterAuthor);
  $("fee-form").addEventListener("submit", onSetFee);
  $("pause").addEventListener("click", () => sendTx("Зупинка контракту", () => funding.pause()));
  $("unpause").addEventListener("click", () => sendTx("Відновлення контракту", () => funding.unpause()));
  $("modal-close").addEventListener("click", closeModal);
  $("modal").addEventListener("click", (e) => { if (e.target.id === "modal") closeModal(); });
  $("treasury").textContent = short(config.treasury);

  fillAccounts();

  if (!window.ethereum) {
    $("banner").classList.remove("hidden");
    $("banner").textContent =
      "MetaMask не знайдено. Увімкнено локальний демонстраційний гаманець anvil: транзакції підписує сам вузол.";
    await connectDev();
  } else {
    $("connect").classList.remove("hidden");
    $("network").textContent = "MetaMask не підключено";
    const accounts = await window.ethereum.request({ method: "eth_accounts" }).catch(() => []);
    if (accounts.length) await connect();
  }
  clearInterval(refreshTimer);
  refreshTimer = setInterval(() => { if (account) refresh(); }, 5000);
}

function fillAccounts() {
  const select = $("account-select");
  select.innerHTML = "";
  for (const item of config.accounts || []) {
    const opt = document.createElement("option");
    opt.value = item.address;
    opt.textContent = `${item.label} · ${short(item.address)}`;
    select.appendChild(opt);
  }
}

async function connect() {
  try {
    if (window.ethereum) {
      provider = new ethers.BrowserProvider(window.ethereum);
      await provider.send("eth_requestAccounts", []);
      mode = "metamask";
      $("account-select").classList.add("hidden");
      window.ethereum.on?.("accountsChanged", () => location.reload());
      window.ethereum.on?.("chainChanged", () => location.reload());
    } else {
      await connectDev();
      return;
    }
    const net = await provider.getNetwork();
    const expected = BigInt(config.chainId);
    if (net.chainId !== expected) {
      $("network").textContent = `мережа ${net.chainId} (очікується ${expected})`;
      $("network").className = "badge badge-failed";
      const banner = $("banner");
      banner.classList.remove("hidden");
      banner.classList.add("error");
      banner.innerHTML =
        `Гаманець підключено до мережі ${net.chainId}, а контракти розгорнуто в ${expected}. ` +
        `<button id="switch-net" class="btn btn-sm" style="margin-left:.5rem">Перемкнути</button>`;
      $("switch-net").onclick = switchNetwork;
      return;
    }
    $("network").textContent = `мережа ${net.chainId}`;
    $("network").className = "badge badge-active";
    $("banner").classList.add("hidden");
    await setSigner(await provider.getSigner());
  } catch (e) {
    toast("error", errorMessage(e));
  }
}

async function connectDev() {
  provider = new ethers.JsonRpcProvider(config.rpcUrl);
  mode = "dev";
  const accounts = await provider.send("eth_accounts", []);
  const address = accounts[0] || config.accounts[0].address;
  $("account-select").classList.remove("hidden");
  $("connect").classList.add("hidden");
  $("network").textContent = `локальна мережа ${config.chainId}`;
  $("network").className = "badge badge-success";
  await setSigner(await provider.getSigner(address));
}

async function switchAccount(e) {
  try {
    await setSigner(await provider.getSigner(e.target.value));
    await refresh();
  } catch (err) {
    toast("error", errorMessage(err));
  }
}

async function setSigner(s) {
  signer = s;
  account = await s.getAddress();
  $("account").textContent = short(account);
  $("account").classList.remove("hidden");
  funding = funding.connect(provider);
  registry = registry.connect(provider);
  token = token.connect(provider);
  await refresh();
}

function switchNetwork() {
  const hex = "0x" + Number(config.chainId).toString(16);
  window.ethereum
    .request({ method: "wallet_switchEthereumChain", params: [{ chainId: hex }] })
    .catch(() => window.ethereum.request({
      method: "wallet_addEthereumChain",
      params: [{ chainId: hex, chainName: "Anvil Local", rpcUrls: [config.rpcUrl], nativeCurrency: { name: "ETH", symbol: "ETH", decimals: 18 } }],
    }))
    .then(() => location.reload());
}

async function refresh() {
  if (!account) return;
  try {
    const count = Number(await funding.campaignCount());
    campaigns = count ? await funding.getCampaigns(0, Math.min(count, 100)) : [];

    const details = [];
    let raised = 0n;
    let active = 0;
    for (const c of campaigns) {
      const status = Number(c.status);
      if (status === 1) active++;
      raised += c.pledged;
      const [contribution, claimed, reward] = await Promise.all([
        funding.contributionOf(c.id, account),
        funding.hasClaimedReward(c.id, account),
        funding.rewardPreview(c.id, account),
      ]);
      details.push({ contribution, claimed, reward });
    }

    const [adminRole, pauserRole, feeBps, treasury, pending, tokenBalance, authors] = await Promise.all([
      funding.DEFAULT_ADMIN_ROLE(),
      funding.PAUSER_ROLE(),
      funding.feeBps(),
      funding.treasury(),
      funding.pendingFees(),
      token.balanceOf(account),
      registry.authorsCount(),
    ]);
    const [isAdmin, isPauser, isAuthor] = await Promise.all([
      funding.hasRole(adminRole, account),
      funding.hasRole(pauserRole, account),
      registry.isAuthor(account),
    ]);

    renderStats(count, active, raised, tokenBalance);
    renderCampaigns(details);
    renderAdmin(isAdmin, isPauser, isAuthor, feeBps, treasury, pending, authors);
    await renderEvents();
    if (!isAuthor) $("create-panel").classList.add("hidden");
  } catch (e) {
    console.error(e);
    toast("error", errorMessage(e));
  }
}

function renderStats(count, active, raised, tokenBalance) {
  $("stat-campaigns").textContent = count;
  $("stat-active").textContent = active;
  $("stat-raised").textContent = eth(raised);
  $("stat-tokens").textContent = eth(tokenBalance);
}

function renderCampaigns(details) {
  const host = $("campaigns");
  if (!campaigns.length) {
    host.innerHTML = '<div class="empty">Кампаній ще немає. Автор може створити першу.</div>';
    return;
  }
  host.innerHTML = campaigns
    .map((c, i) => {
      const d = details[i];
      const status = Number(c.status);
      const goal = Number(ethers.formatEther(c.goal));
      const pledged = Number(ethers.formatEther(c.pledged));
      const percent = goal > 0 ? Math.min(100, (pledged / goal) * 100) : 0;
      const deadline = new Date(Number(c.deadline) * 1000);
      const isAuthor = c.author.toLowerCase() === account.toLowerCase();
      const canWithdraw = status === 2 && isAuthor && !c.withdrawn;
      const canRefund = status === 3 && d.contribution > 0n;
      const canReward = (status === 2 || status === 4) && d.contribution > 0n && !d.claimed;
      const actions = [
        `<button class="btn btn-sm" data-detail="${c.id}">Деталі</button>`,
        status === 1 ? `<button class="btn btn-sm btn-primary" data-contribute="${c.id}">Підтримати</button>` : "",
        canWithdraw ? `<button class="btn btn-sm btn-primary" data-withdraw="${c.id}">Забрати кошти</button>` : "",
        canRefund ? `<button class="btn btn-sm" data-refund="${c.id}">Повернути внесок</button>` : "",
        canReward ? `<button class="btn btn-sm" data-reward="${c.id}">Отримати CFR</button>` : "",
      ]
        .filter(Boolean)
        .join("");
      return `
      <article class="card">
        <div class="card-top">
          <h3>Кампанія №${c.id}</h3>
          <span class="badge ${STATE_CLASS[status]}">${STATE[status]}</span>
        </div>
        <div class="meta">${esc(c.metadataURI)}</div>
        <div class="progress"><div style="width:${percent.toFixed(1)}%"></div></div>
        <div class="card-stats">
          <span><b>${eth(c.pledged)}</b> / ${eth(c.goal)} ETH</span>
          <span class="muted">${percent.toFixed(0)} %</span>
        </div>
        <div class="muted small">Автор ${short(c.author)} · до ${deadline.toLocaleString("uk-UA", { day: "2-digit", month: "2-digit", hour: "2-digit", minute: "2-digit" })}</div>
        ${d.contribution > 0n ? `<div class="muted small">Ваш внесок: ${eth(d.contribution)} ETH · винагорода ${eth(d.reward)} CFR</div>` : ""}
        <div class="card-actions">${actions}</div>
      </article>`;
    })
    .join("");

  host.querySelectorAll("[data-detail]").forEach((b) => b.addEventListener("click", () => openDetails(Number(b.dataset.detail))));
  host.querySelectorAll("[data-contribute]").forEach((b) => b.addEventListener("click", () => openDetails(Number(b.dataset.contribute), true)));
  host.querySelectorAll("[data-withdraw]").forEach((b) => b.addEventListener("click", () => sendTx("Виведення коштів", () => funding.connect(signer).withdraw(b.dataset.withdraw))));
  host.querySelectorAll("[data-refund]").forEach((b) => b.addEventListener("click", () => sendTx("Повернення внеску", () => funding.connect(signer).claimRefund(b.dataset.refund))));
  host.querySelectorAll("[data-reward]").forEach((b) => b.addEventListener("click", () => sendTx("Отримання винагороди", () => funding.connect(signer).claimReward(b.dataset.reward))));
}

function renderAdmin(isAdmin, isPauser, isAuthor, feeBps, treasury, pending, authors) {
  $("create-panel").classList.toggle("hidden", !isAuthor);
  const panel = $("admin-panel");
  panel.classList.toggle("hidden", !(isAdmin || isPauser || isAuthor));
  $("admin-role").textContent = isAdmin ? "адміністратор" : isPauser ? "пауза" : "автор";
  $("author-form").classList.toggle("hidden", !isAdmin);
  $("fee-form").classList.toggle("hidden", !isAdmin);
  $("pause").classList.toggle("hidden", !isPauser);
  $("unpause").classList.toggle("hidden", !isPauser);
  $("fee").value = (Number(feeBps) / 100).toString();
  $("treasury").textContent = short(treasury);
  $("admin-role").title = `авторів: ${authors}; накопичено комісій: ${eth(pending)} ETH`;
}

function openDetails(id, focusContribution = false) {
  const c = campaigns.find((x) => Number(x.id) === id);
  if (!c) return;
  const status = Number(c.status);
  $("modal-title").textContent = `Кампанія №${c.id}`;
  const rows = [
    ["Опис", esc(c.metadataURI)],
    ["Автор", short(c.author)],
    ["Стан", `<span class="badge ${STATE_CLASS[status]}">${STATE[status]}</span>`],
    ["Ціль", `${eth(c.goal)} ETH`],
    ["Зібрано", `${eth(c.pledged)} ETH`],
    ["Дедлайн", new Date(Number(c.deadline) * 1000).toLocaleString("uk-UA")],
  ]
    .map(([k, v]) => `<div class="kv"><span>${k}</span><span>${v}</span></div>`)
    .join("");

  let form = "";
  if (status === 1) {
    form = `
      <form id="contribute-form" class="grid-form">
        <label class="wide">Сума внеску, ETH<input id="amount" type="number" min="0.0001" step="any" value="1" required autofocus></label>
        <button class="btn btn-primary" type="submit">Надіслати внесок</button>
      </form>`;
  }
  $("modal-body").innerHTML = rows + form;
  $("modal").classList.remove("hidden");
  const f = $("contribute-form");
  if (f) {
    f.addEventListener("submit", (e) => {
      e.preventDefault();
      const value = ethers.parseEther($("amount").value);
      closeModal();
      sendTx("Внесок", () => funding.connect(signer).contribute(id, { value }));
    });
  }
}

function closeModal() {
  $("modal").classList.add("hidden");
}

async function onCreate(e) {
  e.preventDefault();
  const goal = ethers.parseEther($("goal").value);
  const days = Number($("duration").value);
  const meta = $("metadata").value.trim();
  await sendTx("Створення кампанії", () =>
    funding.connect(signer).createCampaign(goal, days * 86400, meta)
  );
}

async function onRegisterAuthor(e) {
  e.preventDefault();
  const addr = $("author-address").value.trim();
  const name = $("author-name").value.trim();
  await sendTx("Реєстрація автора", () => registry.connect(signer).registerAuthor(addr, name, "ipfs://author"));
}

async function onSetFee(e) {
  e.preventDefault();
  const bps = Math.round(Number($("fee").value) * 100);
  await sendTx("Зміна комісії", () => funding.connect(signer).setFeeBps(bps));
}

async function sendTx(label, fn) {
  if (!signer) {
    toast("error", "Спочатку підключіть гаманець");
    return;
  }
  const id = toast("pending", `${label}: надсилання…`);
  try {
    const tx = await fn();
    updateToast(id, "pending", `${label}: транзакцію надіслано ${short(tx.hash)}`);
    const receipt = await tx.wait();
    updateToast(id, "ok", `${label}: підтверджено у блоці ${receipt.blockNumber} · ${short(tx.hash)}`);
    await refresh();
  } catch (err) {
    updateToast(id, "error", errorMessage(err));
  }
}

function errorMessage(err) {
  if (err?.code === "ACTION_REJECTED" || err?.code === 4001) return "Транзакцію скасовано в гаманці";
  const data = err?.data || err?.info?.error?.data || err?.error?.data || err?.revert?.data;
  for (const contract of [funding, registry, token]) {
    if (!contract || !data) continue;
    try {
      const parsed = contract.interface.parseError(data);
      if (parsed) {
        const text = ERRORS[parsed.name];
        return text ? `${text} (${parsed.name})` : `${parsed.name}(${parsed.args.join(", ")})`;
      }
    } catch (_) {
    }
  }
  return err?.shortMessage || err?.message || String(err);
}

async function renderEvents() {
  const host = $("events");
  const sources = [
    [funding, config.crowdfunding],
    [registry, config.registry],
    [token, config.token],
  ];
  const all = [];
  for (const [contract, address] of sources) {
    try {
      const logs = await provider.getLogs({ address, fromBlock: 0, toBlock: "latest" });
      for (const log of logs) {
        try {
          const parsed = contract.interface.parseLog(log);
          if (!parsed || parsed.name === "Transfer") continue;
          all.push({
            name: parsed.name,
            args: parsed.args,
            block: log.blockNumber,
            index: log.index,
          });
        } catch (_) {
        }
      }
    } catch (_) {
    }
  }
  all.sort((a, b) => b.block - a.block || b.index - a.index);
  if (!all.length) {
    host.innerHTML = '<div class="empty">подій ще немає</div>';
    return;
  }
  host.innerHTML = all
    .slice(0, 12)
    .map((e) => {
      const label = EVENT_LABEL[e.name] || e.name;
      const info = describeEvent(e);
      return `<div class="event"><b>${label}</b><span class="muted">${info}</span><div class="muted">блок ${e.block}</div></div>`;
    })
    .join("");
}

function describeEvent(e) {
  const a = e.args;
  switch (e.name) {
    case "CampaignCreated": return `№${a.id} · ціль ${eth(a.goal)} ETH`;
    case "Contribution": return `№${a.id} · ${short(a.contributor)} · ${eth(a.amount)} ETH`;
    case "FundsWithdrawn": return `№${a.id} · автору ${eth(a.net)} ETH, комісія ${eth(a.fee)} ETH`;
    case "RefundClaimed": return `№${a.id} · ${short(a.contributor)} · ${eth(a.amount)} ETH`;
    case "RewardClaimed": return `№${a.id} · ${short(a.contributor)} · ${eth(a.amount)} CFR`;
    case "FeesWithdrawn": return `${short(a.treasury)} · ${eth(a.amount)} ETH`;
    case "FeeUpdated": return `${Number(a.oldFeeBps) / 100} % → ${Number(a.newFeeBps) / 100} %`;
    case "AuthorRegistered": return `${short(a.account)} · ${a.name}`;
    case "Paused": return `ініціатор ${short(a.account)}`;
    case "Unpaused": return `ініціатор ${short(a.account)}`;
    case "Transfer": return null;
    default: return "";
  }
}

function toast(kind, text) {
  const id = "t" + ++toastSeq;
  const el = document.createElement("div");
  el.className = `toast ${kind}`;
  el.id = id;
  el.textContent = text;
  $("toasts").appendChild(el);
  setTimeout(() => el.remove(), 9000);
  return id;
}

function updateToast(id, kind, text) {
  const el = document.getElementById(id);
  if (!el) return toast(kind, text);
  el.className = `toast ${kind}`;
  el.textContent = text;
  setTimeout(() => el.remove(), 9000);
}

init();
