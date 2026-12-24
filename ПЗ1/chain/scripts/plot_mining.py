"""Побудова графіка залежності часу майнінгу від складності."""

import csv
import statistics
import sys

import matplotlib

matplotlib.use("Agg")
import matplotlib.pyplot as plt

path = sys.argv[1] if len(sys.argv) > 1 else "results/mining.csv"
out = sys.argv[2] if len(sys.argv) > 2 else "../image/pz1_mining.png"

data = {}
total_attempts = 0
total_ms = 0.0
with open(path) as f:
    for row in csv.DictReader(f):
        d = int(row["difficulty"])
        data.setdefault(d, []).append(float(row["milliseconds"]))
        total_attempts += int(row["attempts"])
        total_ms += float(row["milliseconds"])

levels = sorted(data)
means = [statistics.mean(data[d]) for d in levels]
errors = [statistics.stdev(data[d]) for d in levels]
hash_rate = total_attempts / (total_ms / 1000)

plt.figure(figsize=(7.2, 4.6))
plt.errorbar(levels, means, yerr=errors, fmt="o-", capsize=5, linewidth=1.6,
             label="вимірювання (середнє ± стандартне відхилення)")
theory = [16 ** d / hash_rate * 1000 for d in levels]
plt.plot(levels, theory, "s--", alpha=0.7,
         label=f"теорія: $16^d / H$, $H = {hash_rate/1e6:.2f}\\cdot10^6$ хеш/с")
plt.yscale("log")
plt.xticks(levels)
plt.xlabel("складність $d$ (кількість шістнадцяткових нулів)")
plt.ylabel("час майнінгу, мс (логарифмічна шкала)")
plt.grid(True, which="both", alpha=0.25)
plt.legend()
plt.tight_layout()
plt.savefig(out, dpi=160)
print(f"written {out}")

for d, m, s in zip(levels, means, errors):
    print(f"d={d}: {m:.2f} ± {s:.2f} ms")
print(f"hash rate: {hash_rate:.0f} hashes/s")
