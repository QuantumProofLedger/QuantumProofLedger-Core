// SPDX-License-Identifier: MIT
pragma solidity ^0.8.24;

import {KsarovarGuestbook} from "../src/KsarovarGuestbook.sol";

interface Vm {
    function prank(address) external;
    function deal(address, uint256) external;
    function expectRevert(bytes4) external;
}

contract KsarovarGuestbookTest {
    Vm constant vm = Vm(address(uint160(uint256(keccak256("hevm cheat code")))));
    KsarovarGuestbook book;
    address alice = address(0xA11CE);

    receive() external payable {}

    function setUp() public {
        book = new KsarovarGuestbook();
    }

    function test_SignStoresEntryAndTip() public {
        vm.deal(alice, 2 ether);
        vm.prank(alice);
        uint256 id = book.sign{value: 1 ether}("hello ksarovar");
        require(id == 0 && book.count() == 1, "count");
        KsarovarGuestbook.Entry memory e = book.entry(0);
        require(e.author == alice && e.tip == 1 ether, "entry");
        require(address(book).balance == 1 ether, "balance");
    }

    function test_RevertOnEmptyMessage() public {
        vm.expectRevert(KsarovarGuestbook.EmptyMessage.selector);
        book.sign("");
    }

    function test_OnlyOwnerWithdraws() public {
        vm.deal(alice, 1 ether);
        vm.prank(alice);
        book.sign{value: 1 ether}("tip");
        vm.prank(alice);
        vm.expectRevert(KsarovarGuestbook.NotOwner.selector);
        book.withdraw();
        uint256 before = address(this).balance;
        book.withdraw();
        require(address(this).balance == before + 1 ether, "withdraw");
    }
}
