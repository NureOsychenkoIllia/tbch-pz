// SPDX-License-Identifier: MIT
pragma solidity 0.8.28;

import {Pausable} from "@openzeppelin/contracts/utils/Pausable.sol";
import {console2} from "forge-std/Test.sol";
import {Base} from "./Base.t.sol";
import {Crowdfunding} from "../src/Crowdfunding.sol";

contract CrowdfundingTest is Base {
    event CampaignCreated(
        uint256 indexed id,
        address indexed author,
        uint128 goal,
        uint64 deadline,
        string metadataURI
    );
    event Contribution(
        uint256 indexed id, address indexed contributor, uint256 amount, uint128 pledged
    );
    event FundsWithdrawn(uint256 indexed id, address indexed author, uint256 net, uint256 fee);
    event RefundClaimed(uint256 indexed id, address indexed contributor, uint256 amount);
    event RewardClaimed(uint256 indexed id, address indexed contributor, uint256 amount);
    event FeesWithdrawn(address indexed treasury, uint256 amount);
    event FeeUpdated(uint16 oldFeeBps, uint16 newFeeBps);
    event TreasuryUpdated(address indexed oldTreasury, address indexed newTreasury);

    function testCreateCampaign() public {
        vm.expectEmit(true, true, true, true, address(funding));
        emit CampaignCreated(0, author, GOAL, uint64(block.timestamp + DURATION), "ipfs://campaign");
        uint256 id = createCampaign();

        assertEq(id, 0);
        assertEq(funding.campaignCount(), 1);
        Crowdfunding.Campaign memory campaign = funding.getCampaign(id);
        assertEq(campaign.author, author);
        assertEq(campaign.goal, GOAL);
        assertEq(campaign.pledged, 0);
        assertEq(campaign.deadline, block.timestamp + DURATION);
        assertEq(campaign.createdAt, block.timestamp);
        assertFalse(campaign.withdrawn);
        assertEq(funding.campaignMetadata(id), "ipfs://campaign");
        assertEq(uint256(funding.stateOf(id)), uint256(Crowdfunding.Status.Active));
    }

    function testContribute() public {
        uint256 id = createCampaign();
        vm.expectEmit(true, true, true, true, address(funding));
        emit Contribution(id, alice, 4 ether, 4 ether);
        contribute(id, alice, 4 ether);

        assertEq(funding.getCampaign(id).pledged, 4 ether);
        assertEq(funding.contributionOf(id, alice), 4 ether);
        assertEq(funding.rewardPreview(id, alice), 400 ether);
        assertEq(uint256(funding.stateOf(id)), uint256(Crowdfunding.Status.Active));
    }

    function testSeveralContributorsReachGoal() public {
        uint256 id = createCampaign();
        contribute(id, alice, 6 ether);
        contribute(id, bob, 4 ether);

        assertEq(funding.getCampaign(id).pledged, 10 ether);
        assertEq(uint256(funding.stateOf(id)), uint256(Crowdfunding.Status.Successful));
        assertEq(address(funding).balance, 10 ether);
    }

    function testCampaignFailsAfterDeadline() public {
        uint256 id = createCampaign();
        contribute(id, alice, 3 ether);
        vm.warp(block.timestamp + DURATION);

        assertEq(uint256(funding.stateOf(id)), uint256(Crowdfunding.Status.Failed));
    }

    function testWithdrawTransfersNetAndAccruesFee() public {
        uint256 id = createCampaign();
        contribute(id, alice, 10 ether);

        uint256 before = author.balance;
        vm.expectEmit(true, true, true, true, address(funding));
        emit FundsWithdrawn(id, author, 9.75 ether, 0.25 ether);
        vm.prank(author);
        funding.withdraw(id);

        assertEq(author.balance - before, 9.75 ether);
        assertEq(funding.pendingFees(), 0.25 ether);
        assertEq(uint256(funding.stateOf(id)), uint256(Crowdfunding.Status.Paid));
        assertTrue(funding.getCampaign(id).withdrawn);
    }

    function testClaimRewardAfterSuccess() public {
        uint256 id = createCampaign();
        contribute(id, alice, 10 ether);

        vm.expectEmit(true, true, true, true, address(funding));
        emit RewardClaimed(id, alice, 1000 ether);
        vm.prank(alice);
        funding.claimReward(id);

        assertEq(token.balanceOf(alice), 1000 ether);
        assertTrue(funding.hasClaimedReward(id, alice));
    }

    function testClaimRewardStillWorksAfterWithdrawal() public {
        uint256 id = createCampaign();
        contribute(id, alice, 10 ether);
        vm.prank(author);
        funding.withdraw(id);

        vm.prank(alice);
        funding.claimReward(id);
        assertEq(token.balanceOf(alice), 1000 ether);
    }

    function testRefundAfterFailure() public {
        uint256 id = createCampaign();
        contribute(id, alice, 4 ether);
        vm.warp(block.timestamp + DURATION);

        uint256 before = alice.balance;
        vm.expectEmit(true, true, true, true, address(funding));
        emit RefundClaimed(id, alice, 4 ether);
        vm.prank(alice);
        funding.claimRefund(id);

        assertEq(alice.balance - before, 4 ether);
        assertEq(funding.contributionOf(id, alice), 0);
    }

    function testTwoContributorsRefund() public {
        uint256 id = createCampaign();
        contribute(id, alice, 2 ether);
        contribute(id, bob, 3 ether);
        vm.warp(block.timestamp + DURATION);

        uint256 aliceBefore = alice.balance;
        uint256 bobBefore = bob.balance;
        vm.prank(alice);
        funding.claimRefund(id);
        vm.prank(bob);
        funding.claimRefund(id);

        assertEq(alice.balance - aliceBefore, 2 ether);
        assertEq(bob.balance - bobBefore, 3 ether);
        assertEq(address(funding).balance, 0);
    }

    function testWithdrawFees() public {
        uint256 id = createCampaign();
        contribute(id, alice, 10 ether);
        vm.prank(author);
        funding.withdraw(id);

        uint256 before = treasury.balance;
        vm.expectEmit(true, true, true, true, address(funding));
        emit FeesWithdrawn(treasury, 0.25 ether);
        vm.prank(treasury);
        funding.withdrawFees();

        assertEq(treasury.balance - before, 0.25 ether);
        assertEq(funding.pendingFees(), 0);
    }

    function testFeeRoundsDownForTinyAmounts() public {
        vm.prank(author);
        uint256 id = funding.createCampaign(1, DURATION, "ipfs://tiny");
        contribute(id, alice, 1);

        vm.prank(author);
        funding.withdraw(id);

        assertEq(funding.pendingFees(), 0);
        assertEq(author.balance, 1);
    }

    function testSetFeeBps() public {
        vm.expectEmit(true, true, true, true, address(funding));
        emit FeeUpdated(FEE_BPS, 500);
        vm.prank(admin);
        funding.setFeeBps(500);
        assertEq(funding.feeBps(), 500);
    }

    function testSetTreasury() public {
        address newTreasury = makeAddr("newTreasury");
        vm.expectEmit(true, true, true, true, address(funding));
        emit TreasuryUpdated(treasury, newTreasury);
        vm.prank(admin);
        funding.setTreasury(newTreasury);
        assertEq(funding.treasury(), newTreasury);
    }

    function testPauseBlocksMoneyFunctions() public {
        uint256 id = createCampaign();
        vm.prank(admin);
        funding.pause();

        vm.expectRevert(Pausable.EnforcedPause.selector);
        vm.prank(alice);
        funding.contribute{value: 1 ether}(id);

        vm.prank(admin);
        funding.unpause();
        contribute(id, alice, 1 ether);
        assertEq(funding.getCampaign(id).pledged, 1 ether);
    }

    function testPaginationOfCampaigns() public {
        vm.startPrank(author);
        funding.createCampaign(1 ether, 1 days, "ipfs://1");
        funding.createCampaign(2 ether, 2 days, "ipfs://2");
        funding.createCampaign(3 ether, 3 days, "ipfs://3");
        vm.stopPrank();

        Crowdfunding.CampaignView[] memory page = funding.getCampaigns(1, 2);
        assertEq(page.length, 2);
        assertEq(page[0].id, 1);
        assertEq(page[0].goal, 2 ether);
        assertEq(page[0].metadataURI, "ipfs://2");
        assertEq(page[1].id, 2);

        Crowdfunding.CampaignView[] memory tail = funding.getCampaigns(2, 10);
        assertEq(tail.length, 1);

        Crowdfunding.CampaignView[] memory empty = funding.getCampaigns(3, 5);
        assertEq(empty.length, 0);
    }

    function testFuzzContributionKeepsPledged(uint96 rawAmount) public {
        uint256 amount = bound(uint256(rawAmount), 1, 9 ether);
        uint256 id = createCampaign();
        contribute(id, alice, amount);

        assertEq(funding.getCampaign(id).pledged, amount);
        assertEq(funding.contributionOf(id, alice), amount);
    }

    function testFuzzFeeNeverExceedsCap(uint16 rawFee) public {
        uint16 newFee = uint16(bound(uint256(rawFee), 0, 1000));
        vm.prank(admin);
        funding.setFeeBps(newFee);

        uint256 id = createCampaign();
        contribute(id, alice, 10 ether);
        uint256 before = author.balance;
        vm.prank(author);
        funding.withdraw(id);

        uint256 fee = (10 ether * uint256(newFee)) / 10_000;
        console2.log("newFee", newFee);
        console2.log("before", before);
        console2.log("balance", author.balance);
        console2.log("fee", fee);
        assertEq(author.balance, before + 10 ether - fee);
        assertEq(funding.pendingFees(), fee);
    }
}
