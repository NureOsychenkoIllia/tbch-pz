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
with open(path) as f:
    for row in csv.DictReader(f):
        d = int(row["difficulty"])
        data.setdefault(d, []).append(float(row["milliseconds"]))

levels = sorted(data)
means = [statistics.mean(data[d]) for d in levels]
errors = [statistics.stdev(data[d]) for d in levels]

plt.figure(figsize=(7.2, 4.6))
plt.errorbar(levels, means, yerr=errors, fmt="o-", capsize=5, linewidth=1.6,
             label="вимірювання (середнє ± стандартне відхилення)")
theory = [16 ** d / 3_859_605 * 1000 for d in levels]
plt.plot(levels, theory, "s--", alpha=0.7, label="теорія: $16^d / H$, $H = 3{,}86\\cdot10^6$ хеш/с")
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
