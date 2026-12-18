// SPDX-License-Identifier: MIT
pragma solidity ^0.8.24;

import {KsarovarSignatureVerifier} from "../src/KsarovarSignatures.sol";

interface Vm {
    function etch(address, bytes calldata) external;
}

/// Local tests of the wiring. Foundry's EVM has no ML-DSA precompile, so 0x12 is
/// replaced by a stub; real signatures are verified against the devnet by
/// tests/e2e/pq-verifier.sh.
contract KsarovarSignaturesTest {
    Vm constant vm = Vm(address(uint160(uint256(keccak256("hevm cheat code")))));
    KsarovarSignatureVerifier v;
    bytes pk;
    bytes sig;

    // Runtime code that returns the 32-byte word 1 / 0 for any input.
    bytes constant RETURNS_ONE = hex"600160005260206000f3";
    bytes constant RETURNS_ZERO = hex"600060005260206000f3";

    function setUp() public {
        v = new KsarovarSignatureVerifier();
        pk = new bytes(1312);
        sig = new bytes(2420);
        pk[0] = 0x42;
    }

    function test_PersonalMessagePrefix() public view {
        require(keccak256(v.personalMessage("hello")) == keccak256("\x19Ksarovar Signed Message:\n5hello"), "prefix");
        require(keccak256(v.personalMessage("")) == keccak256("\x19Ksarovar Signed Message:\n0"), "empty");
        bytes memory big = new bytes(1234);
        bytes memory m = v.personalMessage(big);
        require(m.length == 26 + 4 + 1234, "length digits");
        require(m[26] == "1" && m[27] == "2" && m[28] == "3" && m[29] == "4", "decimal length");
    }

    function test_AddressOfIsLast20BytesOfKeccak() public view {
        require(v.addressOf(pk) == address(uint160(uint256(keccak256(pk)))), "address");
    }

    function test_ValidWhenPrecompileSaysOne() public {
        vm.etch(address(0x12), RETURNS_ONE);
        require(v.isValidPersonalSignature(v.addressOf(pk), pk, sig, "msg"), "should be valid");
    }

    function test_InvalidWhenPrecompileSaysZero() public {
        vm.etch(address(0x12), RETURNS_ZERO);
        require(!v.isValidPersonalSignature(v.addressOf(pk), pk, sig, "msg"), "should be invalid");
    }

    function test_InvalidForOtherSigner() public {
        vm.etch(address(0x12), RETURNS_ONE);
        require(!v.isValidPersonalSignature(address(0xBEEF), pk, sig, "msg"), "wrong signer accepted");
    }

    function test_InvalidLengths() public {
        vm.etch(address(0x12), RETURNS_ONE);
        bytes memory shortPk = new bytes(1311);
        bytes memory longSig = new bytes(2421);
        require(!v.isValidPersonalSignature(v.addressOf(shortPk), shortPk, sig, "msg"), "short key accepted");
        require(!v.isValidPersonalSignature(v.addressOf(pk), pk, longSig, "msg"), "long signature accepted");
    }

    function test_InvalidWithoutPrecompile() public view {
        // No code at 0x12 (as on a chain without the fork): the call returns no data.
        require(!v.isValidPersonalSignature(v.addressOf(pk), pk, sig, "msg"), "accepted without precompile");
    }
}
