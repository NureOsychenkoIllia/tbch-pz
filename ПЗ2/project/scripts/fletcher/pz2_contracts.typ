#import "@preview/fletcher:0.5.8" as fl: diagram, node, edge

#set page(width: auto, height: auto, margin: 16pt, fill: white)
#set text(font: "DejaVu Sans", size: 9pt, fill: rgb("#0f172a"))

#let actor-pill(title, sub, name: auto, pos) = node(
  pos,
  align(center)[
    #text(weight: "bold", size: 9pt, fill: rgb("#0f172a"))[#title]
    #v(1.2pt)
    #text(size: 7.5pt, fill: rgb("#475569"))[#sub]
  ],
  fill: rgb("#ffffff"),
  stroke: 1.25pt + rgb("#475569"),
  corner-radius: 16pt,
  inset: 8pt,
  width: 48mm,
  name: name,
)

#let contract-box(title, sub, fill-hex, stroke-hex, name: auto, pos, w: 46mm) = node(
  pos,
  align(center)[
    #text(weight: "bold", size: 9.5pt, fill: rgb("#0f172a"))[#title]
    #v(1.5pt)
    #text(size: 7.6pt, fill: rgb("#475569"))[#sub]
  ],
  fill: rgb(fill-hex),
  stroke: 1.3pt + rgb(stroke-hex),
  corner-radius: 6pt,
  inset: 7.5pt,
  width: w,
  name: name,
)

#let lbl(txt) = box(
  fill: white,
  inset: (x: 3pt, y: 1.5pt),
  radius: 2pt,
  text(size: 7.4pt, fill: rgb("#1e293b"))[#txt],
)

#diagram(
  spacing: (16mm, 15mm),
  edge-stroke: 1.1pt + rgb("#334155"),
  mark-scale: 85%,

  // Row 0: actors
  actor-pill("Користувач", "автор або вкладник", name: <user>, (0, 0)),
  actor-pill("Адміністратор / ролі", "верифікатор · паузер · скарбниця", name: <admin>, (2, 0)),

  // Row 1: main contract
  contract-box("Crowdfunding", "кампанії · внески · виплати · повернення · пауза", "#eff6ff", "#2563eb", name: <cf>, (1, 1), w: 58mm),

  // Row 2: supporting contracts
  contract-box("RewardToken", "ERC-20 CFR · MINTER_ROLE", "#f0fdf4", "#15803d", name: <token>, (0, 2), w: 44mm),
  contract-box("AuthorRegistry", "профілі · VERIFIER / AUTHOR", "#fffbeb", "#d97706", name: <reg>, (2, 2), w: 44mm),

  // Row 3: OpenZeppelin
  contract-box("OpenZeppelin 5.1", "AccessControl · Pausable · ReentrancyGuard · ERC20", "#f1f5f9", "#64748b", name: <oz>, (1, 3), w: 72mm),

  // Actor interactions
  edge(<user>, <cf>, "->",
    stroke: 1.1pt + rgb("#2563eb"),
    label: lbl[`createCampaign`, `contribute`,\ `withdraw`, `claimRefund`],
    label-side: left, label-pos: 0.45),

  edge(<admin>, <cf>, "->",
    stroke: 1.1pt + rgb("#475569"),
    label: lbl[`setFeeBps`,\ `setTreasury`, `pause`],
    label-side: center, label-pos: 0.48),

  edge(<admin>, <reg>, "->",
    stroke: 1.1pt + rgb("#d97706"),
    label: lbl[`registerAuthor`,\ `revokeAuthor`],
    label-side: right, label-pos: 0.48),

  // Inter-contract calls
  edge(<cf>, <token>, "->",
    stroke: 1.1pt + rgb("#15803d"),
    label: lbl[`mint()`], label-side: left, label-pos: 0.48),
  edge(<cf>, <reg>, "->",
    stroke: 1.1pt + rgb("#d97706"),
    label: lbl[`isAuthor()`], label-side: right, label-pos: 0.48),

  // Inheritance edges (dashed)
  edge(<cf>, <oz>, "-->", stroke: 1.0pt + rgb("#64748b"), label: lbl[успадкування], label-side: center),
  edge(<token>, <oz>, "-->", stroke: 1.0pt + rgb("#64748b")),
  edge(<reg>, <oz>, "-->", stroke: 1.0pt + rgb("#64748b")),
)
