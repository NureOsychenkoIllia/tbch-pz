# Краудфандинг із поверненням коштів (ПЗ2)

Сценарій A: контракти `RewardToken` (ERC-20), `AuthorRegistry` і `Crowdfunding`,
вебінтерфейс і тести. Для дослідження безпеки є навмисно вразлива версія
(`src/vulnerable/`) та базова версія для порівняння газу (`src/baseline/`).

## Швидкий старт

```sh
forge install                      # OpenZeppelin і forge-std
cp .env.example .env               # PRIVATE_KEY, TREASURY, FEE_BPS
anvil                              # локальна мережа на 127.0.0.1:8545
forge script script/Deploy.s.sol:Deploy --rpc-url http://127.0.0.1:8545 --broadcast
forge script script/Seed.s.sol:Seed --rpc-url http://127.0.0.1:8545 --broadcast
./scripts/demo_local.sh            # головний сценарій у консолі
python3 -m http.server 8000        # інтерфейс: /web/index.html
```

## Sepolia

| Контракт | Адреса |
|---|---|
| `RewardToken` | [`0x1Eb75c5aAf986d9E479fb1bd1474B82dd05AfABd`](https://sepolia.etherscan.io/address/0x1Eb75c5aAf986d9E479fb1bd1474B82dd05AfABd) |
| `AuthorRegistry` | [`0xB8B1884E5035BEA8cA4244F581deacF955250309`](https://sepolia.etherscan.io/address/0xB8B1884E5035BEA8cA4244F581deacF955250309) |
| `Crowdfunding` | [`0x3FaD3eF3721ae68730d636Ac67b51cdD5B0E027C`](https://sepolia.etherscan.io/address/0x3FaD3eF3721ae68730d636Ac67b51cdD5B0E027C) |

Мережа — Ethereum Sepolia (11155111); адреси також у `deployments/11155111.json`
і `web/config.json`. Ключів у репозиторії немає.

## Перевірки

```sh
forge test                          # 89 тестів, 5 інваріантів і 2 фазні
forge coverage --report summary     # Crowdfunding: 100 % рядків, 97 % гілок
forge test --gas-report
slither . --compile-force-framework foundry \
  --filter-paths "vulnerable|baseline|test|script"
```
