#import "@preview/fletcher:0.5.8" as fl: diagram, node, edge

#set page(width: auto, height: auto, margin: 16pt, fill: white)
#set text(font: "DejaVu Sans", size: 9.2pt, fill: rgb("#0f172a"))

#let state-box(title, sub, fill-hex, stroke-hex, name: auto, pos, w: 42mm) = node(
  pos,
  align(center)[
    #text(weight: "bold", size: 9.8pt, fill: rgb("#0f172a"))[#title]
    #v(1.5pt)
    #text(size: 7.8pt, fill: rgb("#475569"))[#sub]
  ],
  fill: rgb(fill-hex),
  stroke: 1.3pt + rgb(stroke-hex),
  corner-radius: 6pt,
  inset: 8pt,
  width: w,
  name: name,
)

#let lbl(txt) = box(
  fill: white,
  inset: (x: 3pt, y: 1.5pt),
  radius: 2pt,
  text(size: 7.7pt, fill: rgb("#1e293b"))[#txt],
)

#diagram(
  spacing: (18mm, 14mm),
  edge-stroke: 1.1pt + rgb("#334155"),
  mark-scale: 85%,

  // Start
  node((1, 0), [], shape: circle, radius: 3.2mm, fill: rgb("#0f172a"), stroke: none, name: <start>),

  // Active
  state-box("Active", "збір коштів триває", "#eff6ff", "#2563eb", name: <active>, (1, 1)),

  // Successful / Failed
  state-box("Successful", "ціль досягнуто", "#f0fdf4", "#15803d", name: <ok>, (0, 2)),
  state-box("Failed", "дедлайн минув", "#fef2f2", "#dc2626", name: <fail>, (2, 2)),

  // Paid / Refunded
  state-box("Paid", "кошти виплачено автору", "#ecfdf5", "#047857", name: <paid>, (0, 3)),
  state-box("Внесок повернено", "стан кампанії: Failed", "#f8fafc", "#64748b", name: <refunded>, (2, 3), w: 46mm),

  // Reward note
  state-box("Винагороду видано", "токени CFR · стан не змінюється", "#fffbeb", "#d97706", name: <reward>, (0.85, 4), w: 50mm),

  // Transitions
  edge(<start>, <active>, "->", label: lbl[`createCampaign()`], label-side: right),

  edge(<active>, <ok>, "->",
    stroke: 1.1pt + rgb("#15803d"),
    label: lbl[pledged ≥ goal], label-side: left, label-pos: 0.45),

  edge(<active>, <fail>, "->",
    stroke: 1.1pt + rgb("#dc2626"),
    label: lbl[now ≥ deadline\ і pledged < goal], label-side: right, label-pos: 0.45),

  edge(<ok>, <paid>, "->",
    stroke: 1.1pt + rgb("#047857"),
    label: lbl[`withdraw()`\ лише автор], label-side: left),

  edge(<fail>, <refunded>, "->",
    stroke: 1.1pt + rgb("#64748b"),
    label: lbl[`claimRefund()`\ кожен вкладник], label-side: right),

  edge(<ok>, (0.85, 2.75), <reward>, "->",
    stroke: 1.05pt + rgb("#d97706"),
    label: lbl[`claimReward()`\ один раз], label-side: left, label-pos: 0.58),

  edge(<paid>, <reward>, "-->",
    stroke: 1.0pt + rgb("#d97706"),
    label: lbl[`claimReward()`\ один раз], label-side: left, label-pos: 0.55),
)
