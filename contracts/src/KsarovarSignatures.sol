// SPDX-License-Identifier: MIT
pragma solidity ^0.8.24;

/// @title KsarovarSignatures
/// @notice Verifies ML-DSA-44 signatures made by Ksarovar accounts, using the
///         VERIFY_MLDSA44 precompile at address 0x12 (EIP-8355 interface:
///         input = publicKey ‖ signature ‖ message, output = 32-byte 1 or 0).
/// @dev    A Ksarovar address is keccak256(publicKey)[12:], so a signature is
///         only meaningful together with the public key, which the caller
///         supplies and this library checks against the expected address.
///         See docs/POST-QUANTUM.md §6 and docs/WALLET.md §5.
library KsarovarSignatures {
    address internal constant VERIFY_MLDSA44 = address(0x12);
    uint256 internal constant PUBLIC_KEY_BYTES = 1312;
    uint256 internal constant SIGNATURE_BYTES = 2420;

    /// @notice The Ksarovar address controlled by an ML-DSA-44 public key.
    function addressOf(bytes memory publicKey) internal pure returns (address) {
        // forge-lint: disable-next-line(unsafe-typecast) -- an address is the low 20 bytes of the hash, by definition
        return address(uint160(uint256(keccak256(publicKey))));
    }

    /// @notice Raw FIPS 204 verification with the empty context string.
    function verify(bytes memory publicKey, bytes memory signature, bytes memory message)
        internal
        view
        returns (bool)
    {
        if (publicKey.length != PUBLIC_KEY_BYTES || signature.length != SIGNATURE_BYTES) return false;
        // Packed encoding is the EIP-8355 input format; key and signature lengths are fixed and checked above.
        // forge-lint: disable-next-line(encode-packed-collision)
        (bool ok, bytes memory out) = VERIFY_MLDSA44.staticcall(abi.encodePacked(publicKey, signature, message));
        // forge-lint: disable-next-line(unsafe-typecast) -- out.length == 32 is checked first
        return ok && out.length == 32 && uint256(bytes32(out)) == 1;
    }

    /// @notice The bytes the Ksarovar Wallet signs for ksr_signPersonalMessage(message).
    function personalMessage(bytes memory message) internal pure returns (bytes memory) {
        // The decimal length makes the packed encoding unambiguous (same format as the wallet).
        // forge-lint: disable-next-line(encode-packed-collision)
        return abi.encodePacked("\x19Ksarovar Signed Message:\n", _decimal(message.length), message);
    }

    /// @notice True if `signer` signed `message` with ksr_signPersonalMessage.
    function isValidPersonalSignature(
        address signer,
        bytes memory publicKey,
        bytes memory signature,
        bytes memory message
    ) internal view returns (bool) {
        return addressOf(publicKey) == signer && verify(publicKey, signature, personalMessage(message));
    }

    function _decimal(uint256 v) private pure returns (bytes memory) {
        if (v == 0) return "0";
        uint256 len = 0;
        for (uint256 t = v; t != 0; t /= 10) len++;
        bytes memory b = new bytes(len);
        while (v != 0) {
            // forge-lint: disable-next-line(unsafe-typecast) -- 48 + (v % 10) is an ASCII digit
            b[--len] = bytes1(uint8(48 + (v % 10)));
            v /= 10;
        }
        return b;
    }
}

/// @notice Deployable wrapper, e.g. for off-chain checks with eth_call.
contract KsarovarSignatureVerifier {
    function isValidPersonalSignature(
        address signer,
        bytes calldata publicKey,
        bytes calldata signature,
        bytes calldata message
    ) external view returns (bool) {
        return KsarovarSignatures.isValidPersonalSignature(signer, publicKey, signature, message);
    }

    function addressOf(bytes calldata publicKey) external pure returns (address) {
        return KsarovarSignatures.addressOf(publicKey);
    }

    function personalMessage(bytes calldata message) external pure returns (bytes memory) {
        return KsarovarSignatures.personalMessage(message);
    }
}
