# plakar-filecoin (spike)

A Plakar storage plugin that keeps a Kloset repository on Filecoin warm storage (calibration network).
Go plugin (`store.go`) talks to a local Node sidecar (`sidecar/sidecar.mjs`) that uploads with synapse-sdk.

## Run

```sh
brew install plakar            # 1.1.8
cd sidecar && npm install
PRIVATE_KEY=0x... node sidecar.mjs      # calibration wallet with USDFC deposited; listens on 127.0.0.1:7878

cd .. && go build -o filecoin-storage ./plugin
plakar pkg create ./manifest.yaml v0.0.1
plakar pkg add -allow-unsigned ./filecoin_v0.0.1_darwin_arm64.ptar

export PLAKAR_PASSPHRASE=...
plakar at filecoin://spike create
plakar at filecoin://spike backup /some/folder
plakar at filecoin://spike restore -to /tmp/out <snapshot>
```

## Measured 2026-12-03 (1.9 MB folder, one provider, data set 60211)

- Backup: 140 s. 6 packfiles uploaded in 1.4 to 4.3 s each, then one shared on-chain add (79 s); state Put 59 s.
- Restore: 4 s, 20 reads (18 byte-range), files identical. `plakar check` passes.

## Not done

- The key to piece index is a local file (`sidecar/index.json`). Lose it and List returns nothing.
- Locks are ignored: one writer per repository.
- Delete only drops the index entry; the piece stays stored and paid for.
- One copy on one provider. No tests.
