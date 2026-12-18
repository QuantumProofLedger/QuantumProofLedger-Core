// SPDX-License-Identifier: CC0-1.0
pragma solidity 0.8.30;

// Ksarovar's beacon-chain deposit contract for post-quantum validators
// (Phase 3b). It is the consensus-specs deposit contract with two sizes
// changed:
//
//   pubkey     1312 bytes   an ML-DSA-44 public key (was a 48-byte BLS key)
//   signature  2452 bytes   one signature entry: validator ID (32) ||
//                           ML-DSA-44 signature (2420) (was 96-byte BLS)
//
// so deposit_data_root is the SSZ hash tree root of
//   DepositData(pubkey: Bytes1312, withdrawal_credentials: Bytes32,
//               amount: uint64, signature: Bytes2452)
// and the DepositEvent (same signature as Ethereum's, so the same log topic)
// carries the longer values. The deposit tree, its storage layout (branch[32]
// at slots 0..31, deposit_count at 32, zero_hashes[32] at 33..64), the amount
// rules and the interface are unchanged. Ksarovar's execution client turns its
// logs into EIP-6110 deposit requests of 1312 + 32 + 8 + 2452 + 8 = 3812 bytes.

interface IDepositContract {
    event DepositEvent(bytes pubkey, bytes withdrawal_credentials, bytes amount, bytes signature, bytes index);

    function deposit(
        bytes calldata pubkey,
        bytes calldata withdrawal_credentials,
        bytes calldata signature,
        bytes32 deposit_data_root
    ) external payable;

    function get_deposit_root() external view returns (bytes32);

    function get_deposit_count() external view returns (bytes memory);
}

interface ERC165 {
    function supportsInterface(bytes4 interfaceId) external pure returns (bool);
}

contract KsarovarDepositContract is IDepositContract, ERC165 {
    uint256 constant DEPOSIT_CONTRACT_TREE_DEPTH = 32;
    uint256 constant MAX_DEPOSIT_COUNT = 2 ** DEPOSIT_CONTRACT_TREE_DEPTH - 1;

    uint256 constant PUBKEY_LENGTH = 1312; // ML-DSA-44 public key
    uint256 constant PUBKEY_DEPTH = 6; // 41 chunks -> 64 leaves
    uint256 constant SIGNATURE_LENGTH = 2452; // validator ID || ML-DSA-44 signature
    uint256 constant SIGNATURE_DEPTH = 7; // 77 chunks -> 128 leaves

    bytes32[DEPOSIT_CONTRACT_TREE_DEPTH] branch;
    uint256 deposit_count;

    bytes32[DEPOSIT_CONTRACT_TREE_DEPTH] zero_hashes;

    constructor() {
        for (uint256 height = 0; height < DEPOSIT_CONTRACT_TREE_DEPTH - 1; height++) {
            zero_hashes[height + 1] = sha256(abi.encodePacked(zero_hashes[height], zero_hashes[height]));
        }
    }

    function get_deposit_root() external view override returns (bytes32) {
        bytes32 node;
        uint256 size = deposit_count;
        for (uint256 height = 0; height < DEPOSIT_CONTRACT_TREE_DEPTH; height++) {
            if ((size & 1) == 1) {
                node = sha256(abi.encodePacked(branch[height], node));
            } else {
                node = sha256(abi.encodePacked(node, zero_hashes[height]));
            }
            size /= 2;
        }
        return sha256(abi.encodePacked(node, to_little_endian_64(uint64(deposit_count)), bytes24(0)));
    }

    function get_deposit_count() external view override returns (bytes memory) {
        return to_little_endian_64(uint64(deposit_count));
    }

    function deposit(
        bytes calldata pubkey,
        bytes calldata withdrawal_credentials,
        bytes calldata signature,
        bytes32 deposit_data_root
    ) external payable override {
        require(pubkey.length == PUBKEY_LENGTH, "DepositContract: invalid pubkey length");
        require(withdrawal_credentials.length == 32, "DepositContract: invalid withdrawal_credentials length");
        require(signature.length == SIGNATURE_LENGTH, "DepositContract: invalid signature length");

        require(msg.value >= 1 ether, "DepositContract: deposit value too low");
        require(msg.value % 1 gwei == 0, "DepositContract: deposit value not multiple of gwei");
        uint256 deposit_amount = msg.value / 1 gwei;
        require(deposit_amount <= type(uint64).max, "DepositContract: deposit value too high");

        bytes memory amount = to_little_endian_64(uint64(deposit_amount));
        emit DepositEvent(pubkey, withdrawal_credentials, amount, signature, to_little_endian_64(uint64(deposit_count)));

        bytes32 node = sha256(
            abi.encodePacked(
                sha256(abi.encodePacked(merkleize(pubkey, PUBKEY_DEPTH), withdrawal_credentials)),
                sha256(abi.encodePacked(amount, bytes24(0), merkleize(signature, SIGNATURE_DEPTH)))
            )
        );
        require(
            node == deposit_data_root,
            "DepositContract: reconstructed DepositData does not match supplied deposit_data_root"
        );

        require(deposit_count < MAX_DEPOSIT_COUNT, "DepositContract: merkle tree full");
        deposit_count += 1;
        uint256 size = deposit_count;
        for (uint256 height = 0; height < DEPOSIT_CONTRACT_TREE_DEPTH; height++) {
            if ((size & 1) == 1) {
                branch[height] = node;
                return;
            }
            node = sha256(abi.encodePacked(branch[height], node));
            size /= 2;
        }
        // As the loop should always end prematurely with the `return` statement,
        // this code should be unreachable. We assert `false` just to be safe.
        assert(false);
    }

    function supportsInterface(bytes4 interfaceId) external pure override returns (bool) {
        return interfaceId == type(ERC165).interfaceId || interfaceId == type(IDepositContract).interfaceId;
    }

    // SSZ root of a byte vector: 32-byte chunks (the last one zero-padded),
    // zero leaves up to 2**depth, then pairwise sha256 up to the root.
    function merkleize(bytes calldata data, uint256 depth) internal view returns (bytes32) {
        uint256 width = 1 << depth;
        bytes32[] memory layer = new bytes32[](width);
        uint256 n = (data.length + 31) / 32;
        for (uint256 i = 0; i < n; i++) {
            bytes32 chunk;
            uint256 off = i * 32;
            assembly {
                chunk := calldataload(add(data.offset, off))
            }
            uint256 left = data.length - off;
            if (left < 32) {
                // calldataload reads past the end of `data`: keep its first `left` bytes only.
                chunk &= bytes32(type(uint256).max << (8 * (32 - left)));
            }
            layer[i] = chunk;
        }
        // Level by level, in place. Past `used` every node is the root of an
        // all-zero subtree of that level, i.e. zero_hashes[level].
        uint256 used = n;
        for (uint256 level = 0; level < depth; level++) {
            uint256 half = width >> 1;
            for (uint256 j = 0; j < half; j++) {
                if (2 * j >= used) {
                    layer[j] = zero_hashes[level + 1];
                } else {
                    bytes32 right = 2 * j + 1 < used ? layer[2 * j + 1] : zero_hashes[level];
                    layer[j] = sha256(abi.encodePacked(layer[2 * j], right));
                }
            }
            width = half;
            used = (used + 1) / 2;
        }
        return layer[0];
    }

    function to_little_endian_64(uint64 value) internal pure returns (bytes memory ret) {
        ret = new bytes(8);
        bytes8 bytesValue = bytes8(value);
        // Byteswapping during copying to bytes.
        ret[0] = bytesValue[7];
        ret[1] = bytesValue[6];
        ret[2] = bytesValue[5];
        ret[3] = bytesValue[4];
        ret[4] = bytesValue[3];
        ret[5] = bytesValue[2];
        ret[6] = bytesValue[1];
        ret[7] = bytesValue[0];
    }
}
