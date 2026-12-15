# Власний блокчейн на Go (ПЗ1)

Мінімальна криптовалюта з нуля: гаманці Ed25519, підписані транзакції, мемпул,
блоки з деревом Меркла, Proof of Work з автоматичним коригуванням складності,
три мережеві вузли й консольний клієнт. Лише стандартна бібліотека Go.

## Швидкий старт

```sh
go build -o bin/ ./cmd/...
./scripts/start_network.sh     # вузли: 127.0.0.1:7081-7083
./scripts/prepare_demo.sh      # переказ, майнінг, синхронізація
./scripts/stop_network.sh
```

## Команди

```sh
./bin/chainctl wallet new --seed alice
./bin/chainctl balance --address <addr>
./bin/chainctl send --seed demo --to <addr> --amount 10 --fee 1
./bin/chainctl mine
./bin/chainctl chain --limit 10
./bin/chainctl verify
./bin/chainctl peer add http://127.0.0.1:7082
./bin/chainctl sync
./bin/chainctl proof --height 2 --index 1 --out proof.json
./bin/chainctl lightverify --headers headers.json --proof proof.json
```

REST API вузла: `/status`, `/chain`, `/blocks`, `/account/{addr}`, `/txpool`,
`/tx`, `/mine`, `/verify`, `/peers`, `/sync`, `/proof`, `/headers`, `/explorer`.

## Перевірки

```sh
go test ./... -count=1          # 37 тестів
go test ./... -race -cover
./bin/bench -levels 2,3,4,5 -runs 20 -out results/mining.csv
./bin/attacks -node http://127.0.0.1:7081 -case 1   # 1..5
./scripts/fork_demo.sh
```

## Структура

```
cmd/node        HTTP-вузол
cmd/chainctl    консольний клієнт
cmd/bench       вимірювання часу майнінгу
cmd/attacks     демонстрація п'яти атак
internal/wallet       ключі Ed25519 та адреси
internal/blockchain   транзакції, блоки, дерево Меркла, мемпул, ланцюг
internal/node         REST API, синхронізація, майнінг
```
