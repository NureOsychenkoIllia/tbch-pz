// SPDX-License-Identifier: MIT
pragma solidity 0.8.28;

import {ReentrancyGuard} from "@openzeppelin/contracts/utils/ReentrancyGuard.sol";
import {IAuthorRegistry} from "../interfaces/IAuthorRegistry.sol";

/// @title Unoptimized baseline for gas comparison
/// @notice Used only to measure gas before optimizations.
contract CrowdfundingBaseline is ReentrancyGuard {
    IAuthorRegistry public registry;
    address public treasury;
    uint256 public feeBps;
    uint256 public campaignCount;
    uint256 public pendingFees;

    event FundsWithdrawn(uint256 indexed id, address indexed author, uint256 net, uint256 fee);

    struct Campaign {
        address author;
        uint256 goal;
        uint256 pledged;
        uint256 deadline;
        uint256 createdAt;
        bool withdrawn;
    }

    mapping(uint256 => Campaign) public campaigns;
    mapping(uint256 => string) public metadata;
    mapping(uint256 => mapping(address => uint256)) public contributions;

    constructor(address registry_, address treasury_, uint256 feeBps_) {
        registry = IAuthorRegistry(registry_);
        treasury = treasury_;
        feeBps = feeBps_;
    }

    function createCampaign(uint256 goal, uint256 duration, string calldata uri)
        external
        returns (uint256 id)
    {
        require(registry.isAuthor(msg.sender), "not an author");
        require(goal > 0, "goal must be positive");
        require(duration > 0, "duration must be positive");
        require(bytes(uri).length > 0, "metadata is empty");
        id = campaignCount;
        campaignCount = campaignCount + 1;
        campaigns[id] = Campaign({
            author: msg.sender,
            goal: goal,
            pledged: 0,
            deadline: block.timestamp + duration,
            createdAt: block.timestamp,
            withdrawn: false
        });
        metadata[id] = uri;
    }

    function contribute(uint256 id) external payable {
        require(msg.value > 0, "amount must be positive");
        require(block.timestamp < campaigns[id].deadline, "campaign is over");
        require(campaigns[id].pledged < campaigns[id].goal, "goal already reached");
        campaigns[id].pledged = campaigns[id].pledged + msg.value;
        contributions[id][msg.sender] = contributions[id][msg.sender] + msg.value;
    }

    function withdraw(uint256 id) external nonReentrant {
        require(campaigns[id].author == msg.sender, "not the author");
        require(campaigns[id].pledged >= campaigns[id].goal, "goal not reached");
        require(!campaigns[id].withdrawn, "already withdrawn");
        uint256 amount = campaigns[id].pledged;
        uint256 fee = (amount * feeBps) / 10_000;
        campaigns[id].withdrawn = true;
        pendingFees = pendingFees + fee;
        (bool ok,) = payable(msg.sender).call{value: amount - fee}("");
        require(ok, "transfer failed");
        emit FundsWithdrawn(id, msg.sender, amount - fee, fee);
    }

    function claimRefund(uint256 id) external nonReentrant {
        require(block.timestamp >= campaigns[id].deadline, "campaign is active");
        require(campaigns[id].pledged < campaigns[id].goal, "goal reached");
        uint256 amount = contributions[id][msg.sender];
        require(amount > 0, "nothing to claim");
        contributions[id][msg.sender] = 0;
        (bool ok,) = payable(msg.sender).call{value: amount}("");
        require(ok, "transfer failed");
    }
}
