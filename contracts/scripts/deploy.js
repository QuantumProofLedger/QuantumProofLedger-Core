// Deploys KsarovarGuestbook, signs it with a KSR tip, and reads the event back.
//
// NOTE: this script no longer works against Ksarovar. Hardhat signs with ECDSA
// (secp256k1) keys, and Ksarovar accepts only post-quantum ML-DSA-44
// transactions (docs/POST-QUANTUM.md). It still runs against Hardhat's local
// in-process network. To deploy on Ksarovar, compile and then use:
//   bin/ksr-wallet deploy --dev dev --artifact contracts/out/KsarovarGuestbook.sol/KsarovarGuestbook.json
// or a dapp connected to Ksarovar Wallet (QuantumProofLedger-Wallet; docs/WALLET.md).
const hre = require("hardhat");

async function main() {
  const [signer] = await hre.ethers.getSigners();
  const net = await hre.ethers.provider.getNetwork();
  if (net.chainId !== 8897n) throw new Error(`wrong chain ${net.chainId}`);
  console.log("network chainId:", net.chainId.toString(), "deployer:", signer.address);
  console.log("balance:", hre.ethers.formatEther(await hre.ethers.provider.getBalance(signer.address)), "KSR");

  const book = await hre.ethers.deployContract("KsarovarGuestbook");
  await book.waitForDeployment();
  console.log("deployed KsarovarGuestbook at", await book.getAddress());

  const tx = await book.sign("hello from hardhat", { value: hre.ethers.parseEther("0.1") });
  const rcpt = await tx.wait();
  const ev = rcpt.logs.map((l) => book.interface.parseLog(l)).find((e) => e && e.name === "Signed");
  console.log("Signed event:", ev.args.id.toString(), ev.args.author, ev.args.message, hre.ethers.formatEther(ev.args.tip), "KSR");
  console.log("count():", (await book.count()).toString(), "block:", rcpt.blockNumber, "gasUsed:", rcpt.gasUsed.toString());
  if ((await book.count()) !== 1n) throw new Error("unexpected count");
}

main().catch((e) => { console.error(e); process.exitCode = 1; });
