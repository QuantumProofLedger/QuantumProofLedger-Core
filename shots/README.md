# Ksarovar Core: screenshots

Screenshots of Ksarovar Core in use: the node network, its checks and its tests. Core is command-line software, so these show real terminal output.

## How they were made

* Each command was run on 2026-12-24 and its output saved; the shot shows that output verbatim in a terminal window (colour and layout only).
* Text is scaled to fit each ratio; nothing is retyped.
* Network identifiers (chain ID, fork version, IP addresses, local endpoints) are blurred in the page before the capture, so the images can be published. Nothing else is edited.
* Captured 2026-12-24. Regenerate them after visible changes; old ones then no longer match the product.

## Folders

| Folder | Ratio | Use | Size |
|---|---|---|---|
| `1x1/` | 1:1 | square posts | 1200×1200 at 2× → 2400×2400 |
| `4x5/` | 4:5 | Instagram and social feed posts | 1080×1350 at 2× → 2160×2700 |
| `9x16/` | 9:16 | Reels, Shorts and Stories | 432×768 at 3×, mobile emulation → 1296×2304 |
| `16x9/` | 16:9 | YouTube, presentations | 1920×1080 CSS px at 2× → 3840×2160 |
| `3x2/` | 3:2 | promotional and website content | 1800×1200 at 2× → 3600×2400 |

File names: `<subject>-<ratio>.png`, the same subject in every folder.

## Files

| Subject | Shows | 1x1 | 4x5 | 9x16 | 16x9 | 3x2 |
|---|---|---|---|---|---|---|
| `core-contract-tests` | `forge test` of the deposit, signature and guestbook contracts (14/14) | ✓ | ✓ | ✓ | ✓ | ✓ |
| `core-genesis-check` | `bin/ksr-check`: genesis and chain-rule cross-validation of both layers (25/25) | ✓ | ✓ | ✓ | ✓ | ✓ |
| `core-go-tests` | `go test` of the post-quantum execution-layer packages | ✓ | ✓ | ✓ | ✓ | ✓ |
| `core-network-status` | The 4-node Docker network: peers, blocks, justified and finalized epochs, and all 16 containers healthy | ✓ | ✓ | ✓ | ✓ | ✓ |

20 images.
