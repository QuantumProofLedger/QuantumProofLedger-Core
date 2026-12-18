// SPDX-License-Identifier: MIT
pragma solidity ^0.8.24;

/// @title KsarovarGuestbook
/// @notice Example contract for the Ksarovar devnet: stores messages, emits
///         events, and accepts native KSR tips (exercises state, logs, value
///         transfer and receipts end to end).
contract KsarovarGuestbook {
    struct Entry {
        address author;
        string message;
        uint256 tip;
        uint256 timestamp;
    }

    address public immutable owner;
    Entry[] private entries;

    event Signed(uint256 indexed id, address indexed author, string message, uint256 tip);
    event Withdrawn(address indexed to, uint256 amount);

    error EmptyMessage();
    error NotOwner();

    constructor() {
        owner = msg.sender;
    }

    /// @notice Sign the guestbook, optionally tipping in KSR.
    function sign(string calldata message) external payable returns (uint256 id) {
        if (bytes(message).length == 0) revert EmptyMessage();
        id = entries.length;
        entries.push(Entry(msg.sender, message, msg.value, block.timestamp));
        emit Signed(id, msg.sender, message, msg.value);
    }

    function count() external view returns (uint256) {
        return entries.length;
    }

    function entry(uint256 id) external view returns (Entry memory) {
        return entries[id];
    }

    /// @notice Owner withdraws accumulated tips.
    function withdraw() external {
        if (msg.sender != owner) revert NotOwner();
        uint256 amount = address(this).balance;
        emit Withdrawn(owner, amount);
        (bool ok,) = owner.call{value: amount}("");
        require(ok, "transfer failed");
    }
}
