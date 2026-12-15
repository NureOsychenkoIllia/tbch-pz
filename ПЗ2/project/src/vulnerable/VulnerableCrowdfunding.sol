// SPDX-License-Identifier: MIT
pragma solidity 0.8.28;

/// @title Intentionally vulnerable crowdfunding contract
/// @notice Test-only contract demonstrating a reentrancy attack.
contract VulnerableCrowdfunding {
    struct Campaign {
        uint256 goal;
        uint256 deadline;
        uint256 pledged;
    }

    mapping(uint256 => Campaign) public campaigns;
    mapping(uint256 => mapping(address => uint256)) public contributions;
    uint256 public campaignCount;

    event CampaignCreated(uint256 indexed id, uint256 goal, uint256 deadline);
    event Contribution(uint256 indexed id, address indexed contributor, uint256 amount);
    event RefundClaimed(uint256 indexed id, address indexed contributor, uint256 amount);

    function createCampaign(uint256 goal, uint256 duration) external returns (uint256 id) {
        require(goal > 0, "goal");
        require(duration > 0, "duration");
        id = campaignCount++;
        campaigns[id] = Campaign({goal: goal, deadline: block.timestamp + duration, pledged: 0});
        emit CampaignCreated(id, goal, block.timestamp + duration);
    }

    function contribute(uint256 id) external payable {
        Campaign storage campaign = campaigns[id];
        require(block.timestamp < campaign.deadline, "deadline");
        require(campaign.pledged < campaign.goal, "funded");
        require(msg.value > 0, "amount");
        campaign.pledged += msg.value;
        contributions[id][msg.sender] += msg.value;
        emit Contribution(id, msg.sender, msg.value);
    }

    /// @notice Vulnerable refund: transfer first, zero afterwards
    function claimRefund(uint256 id) external {
        Campaign storage campaign = campaigns[id];
        require(block.timestamp >= campaign.deadline, "not finished");
        require(campaign.pledged < campaign.goal, "goal reached");
        uint256 amount = contributions[id][msg.sender];
        require(amount > 0, "nothing to claim");

        (bool ok,) = msg.sender.call{value: amount}("");
        require(ok, "transfer failed");

        contributions[id][msg.sender] = 0;
        emit RefundClaimed(id, msg.sender, amount);
    }
}
