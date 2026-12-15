// SPDX-License-Identifier: MIT
pragma solidity 0.8.28;

import {ERC20} from "@openzeppelin/contracts/token/ERC20/ERC20.sol";
import {AccessControl} from "@openzeppelin/contracts/access/AccessControl.sol";
import {IRewardToken} from "./interfaces/IRewardToken.sol";

/// @title Reward token for contributors
/// @notice ERC-20 with no initial supply; only the crowdfunding contract can mint.
contract RewardToken is ERC20, AccessControl, IRewardToken {
    /// @notice Role allowed to mint
    bytes32 public constant MINTER_ROLE = keccak256("MINTER_ROLE");

    error ZeroAddress();

    /// @param admin Receives DEFAULT_ADMIN_ROLE
    constructor(address admin) ERC20("Crowdfund Reward Token", "CFR") {
        if (admin == address(0)) revert ZeroAddress();
        _grantRole(DEFAULT_ADMIN_ROLE, admin);
    }

    /// @notice Mints reward tokens
    /// @dev Only the crowdfunding contract calls this
    /// @param to Recipient
    /// @param amount Token amount
    function mint(address to, uint256 amount) external onlyRole(MINTER_ROLE) {
        if (to == address(0)) revert ZeroAddress();
        _mint(to, amount);
    }
}
