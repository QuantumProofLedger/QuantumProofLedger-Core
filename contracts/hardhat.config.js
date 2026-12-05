// Hardhat 2 configuration for the Ksarovar devnet.
//
// POST-QUANTUM NOTE: Ksarovar accepts only ML-DSA-44 signed transactions
// (type 0x10). Hardhat/ethers sign with secp256k1, so Hardhat can compile,
// run local tests and make read-only calls (eth_call) against Ksarovar, but
// it cannot send transactions there: deploy with
//   ksr-wallet deploy --artifact <foundry artifact> --dev dev --keys-file ../secrets/devnet-private-keys.env
// DEV_PRIVATE_KEY (secp256k1) no longer exists in devnet-private-keys.env.
require("@nomicfoundation/hardhat-ethers");
const fs = require("fs");
const path = require("path");

function devKey() {
  if (process.env.DEV_PRIVATE_KEY) return process.env.DEV_PRIVATE_KEY;
  const f = path.join(__dirname, "../secrets/devnet-private-keys.env");
  if (!fs.existsSync(f)) return undefined;
  const m = fs.readFileSync(f, "utf8").match(/^DEV_PRIVATE_KEY=(0x[0-9a-fA-F]{64})$/m);
  return m ? m[1] : undefined;
}

module.exports = {
  solidity: { version: "0.8.30", settings: { evmVersion: "prague", optimizer: { enabled: true, runs: 200 } } },
  paths: { sources: "./src", tests: "./hardhat-test", artifacts: "./artifacts", cache: "./cache-hardhat" },
  networks: {
    ksarovar: {
      url: process.env.KSAROVAR_RPC || "http://127.0.0.1:8545",
      chainId: 8897,
      accounts: devKey() ? [devKey()] : [],
    },
  },
};
