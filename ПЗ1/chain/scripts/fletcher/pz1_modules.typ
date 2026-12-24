#import "@preview/fletcher:0.5.8" as fl: diagram, node, edge

#set page(width: auto, height: auto, margin: 16pt, fill: white)
#set text(font: "DejaVu Sans", size: 9pt, fill: rgb("#0f172a"))

#let mod-box(title, sub, fill-hex, stroke-hex, name: auto, pos, w: 39mm) = node(
  pos,
  align(center)[
    #text(weight: "bold", size: 9.2pt, fill: rgb("#0f172a"))[#title]
    #v(1.5pt)
    #text(size: 7.6pt, fill: rgb("#475569"))[#sub]
  ],
  fill: rgb(fill-hex),
  stroke: 1.25pt + rgb(stroke-hex),
  corner-radius: 6pt,
  inset: 7.5pt,
  width: w,
  name: name,
)

#diagram(
  spacing: (16mm, 14mm),
  edge-stroke: 1.1pt + rgb("#334155"),
  mark-scale: 85%,

  // Row 0: CLI & tools
  mod-box("cmd/chainctl", "консольний клієнт · proof / lightverify", "#f8fafc", "#475569", name: <cli>, (0, 0), w: 46mm),
  mod-box("cmd/bench & attacks", "бенчмарк PoW · 5 атак", "#f8fafc", "#475569", name: <tools>, (2, 0), w: 46mm),

  // Row 1: node
  mod-box("internal/node", "REST API · синхронізація · майнінг", "#eff6ff", "#2563eb", name: <node>, (1, 1), w: 50mm),

  // Row 2: Chain
  mod-box("blockchain.Chain", "стан · валідація · вибір гілки", "#eff6ff", "#2563eb", name: <chain>, (1, 2), w: 48mm),

  // Row 3: Mempool & Block
  mod-box("blockchain.Mempool", "4 перевірки · порядок nonce", "#fffbeb", "#d97706", name: <mempool>, (0, 3), w: 44mm),
  mod-box("blockchain.Block", "заголовок · SHA-256 · PoW", "#f8fafc", "#475569", name: <block>, (2, 3), w: 44mm),

  // Row 4: Transaction & Merkle
  mod-box("blockchain.Transaction", "канонічне кодування · підпис · ID", "#f8fafc", "#475569", name: <tx>, (0, 4), w: 46mm),
  mod-box("blockchain.Merkle", "префікси 0x00/0x01 · докази", "#f0fdf4", "#15803d", name: <merkle>, (2, 4), w: 46mm),

  // Row 5: Wallet
  mod-box("internal/wallet", "ключі Ed25519 · адреси (20 Б)", "#ecfdf5", "#047857", name: <wallet>, (1, 5), w: 48mm),

  // Subtle background grouping frame for internal/blockchain
  node(
    enclose: (<chain>, <mempool>, <block>, <tx>, <merkle>),
    inset: 10pt,
    fill: rgb("#f8fafc").transparentize(45%),
    stroke: (paint: rgb("#94a3b8"), thickness: 0.9pt, dash: "dashed"),
    corner-radius: 8pt,
    snap: false,
    label: align(right + top, pad(top: -12pt, right: 2pt,
      text(size: 7.4pt, fill: rgb("#64748b"), style: "italic")[пакет internal/blockchain])),
  ),

  // Dependency arrows (routed cleanly without crossing boxes)
  edge(<cli>, <node>, "->"),
  edge(<tools>, <node>, "->"),
  edge(<tools>, (2, 2), <chain>, "->", stroke: 0.95pt + rgb("#64748b")),
  edge(<node>, <chain>, "->"),
  edge(<node>, (0, 1), <mempool>, "->", stroke: 0.95pt + rgb("#d97706")),
  edge(<node>, (-0.75, 1), (-0.75, 5), <wallet>, "->",
    stroke: 0.95pt + rgb("#64748b")),

  edge(<chain>, <mempool>, "->", bend: -12deg),
  edge(<mempool>, <chain>, "->", bend: -12deg, stroke: 0.95pt + rgb("#64748b")),
  edge(<chain>, <block>, "->"),

  edge(<mempool>, <tx>, "->"),
  edge(<block>, <tx>, "->"),
  edge(<block>, <merkle>, "->"),
  edge(<tx>, <wallet>, "->"),
)
