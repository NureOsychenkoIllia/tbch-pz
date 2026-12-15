// SPDX-License-Identifier: MIT
pragma solidity 0.8.28;

/// @title Reward token interface
/// @notice Minimal surface used by the crowdfunding contract.
interface IRewardToken {
    /// @notice Mints reward tokens
    /// @param to Recipient
    /// @param amount Amount in base units
    function mint(address to, uint256 amount) external;
}
