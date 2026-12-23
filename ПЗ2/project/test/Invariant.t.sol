// SPDX-License-Identifier: MIT
pragma solidity 0.8.28;

import {Test} from "forge-std/Test.sol";

import {Base} from "./Base.t.sol";
import {Crowdfunding} from "../src/Crowdfunding.sol";

/// @notice Bounded action handler for the Crowdfunding invariant tests.
contract FundingHandler is Test {
    Crowdfunding internal immutable funding;
    address internal immutable author;
    address internal immutable alice;
    address internal immutable bob;
    address internal immutable treasury;
    address internal immutable admin;

    uint256 public ethIn;
    uint256 public ethOut;
    mapping(uint256 => mapping(address => uint256)) public ledger;

    constructor(
        Crowdfunding funding_,
        address author_,
        address alice_,
        address bob_,
        address treasury_,
        address admin_
    ) {
        funding = funding_;
        author = author_;
        alice = alice_;
        bob = bob_;
        treasury = treasury_;
        admin = admin_;
    }

    function create(uint128 rawGoal, uint64 rawDuration, uint256 rawTag) external {
        uint128 goal = uint128(bound(uint256(rawGoal), 0.1 ether, 5 ether));
        uint64 duration = uint64(bound(uint256(rawDuration), 1 hours, 10 days));
        vm.prank(author);
        try funding.createCampaign(goal, duration, string.concat("ipfs://", vm.toString(rawTag % 10)))
        {}
        catch {}
    }

    function contribute(uint256 rawId, uint256 rawActor, uint128 rawAmount) external {
        uint256 count = funding.campaignCount();
        if (count == 0) return;
        uint256 id = bound(rawId, 0, count - 1);
        address actor = rawActor % 2 == 0 ? alice : bob;
        uint128 amount = uint128(bound(uint256(rawAmount), 0.01 ether, 2 ether));
        vm.prank(actor);
        try funding.contribute{value: amount}(id) {
            ethIn += amount;
            ledger[id][actor] += amount;
        } catch {}
    }

    function withdraw(uint256 rawId) external {
        uint256 count = funding.campaignCount();
        if (count == 0) return;
        uint256 id = bound(rawId, 0, count - 1);
        vm.prank(author);
        uint256 before = address(funding).balance;
        try funding.withdraw(id) {
            ethOut += before - address(funding).balance;
        } catch {}
    }

    function refund(uint256 rawId, uint256 rawActor) external {
        uint256 count = funding.campaignCount();
        if (count == 0) return;
        uint256 id = bound(rawId, 0, count - 1);
        address actor = rawActor % 2 == 0 ? alice : bob;
        uint256 owed = funding.contributionOf(id, actor);
        if (owed == 0) return;
        vm.prank(actor);
        uint256 before = address(funding).balance;
        try funding.claimRefund(id) {
            ethOut += before - address(funding).balance;
            ledger[id][actor] -= owed;
        } catch {}
    }

    function claimReward(uint256 rawId, uint256 rawActor) external {
        uint256 count = funding.campaignCount();
        if (count == 0) return;
        uint256 id = bound(rawId, 0, count - 1);
        address actor = rawActor % 2 == 0 ? alice : bob;
        vm.prank(actor);
        try funding.claimReward(id) {} catch {}
    }

    function withdrawFees() external {
        if (funding.pendingFees() == 0) return;
        vm.prank(treasury);
        uint256 before = address(funding).balance;
        try funding.withdrawFees() {
            ethOut += before - address(funding).balance;
        } catch {}
    }

    function setFee(uint16 rawFee) external {
        uint16 fee = uint16(bound(uint256(rawFee), 0, 1_000));
        vm.prank(admin);
        try funding.setFeeBps(fee) {} catch {}
    }

    function warp(uint64 rawSeconds) external {
        vm.warp(block.timestamp + bound(uint256(rawSeconds), 0, 3 days));
    }
}

/// @notice Invariants for balance accounting, state machine and reward eligibility.
/// forge-config: default.invariant.runs = 64
/// forge-config: default.invariant.depth = 32
contract InvariantTest is Base {
    FundingHandler internal handler;
    address internal carol;

    function setUp() public override {
        super.setUp();
        carol = makeAddr("carol");
        handler = new FundingHandler(funding, author, alice, bob, treasury, admin);
        vm.deal(address(handler), 1e30);
        targetContract(address(handler));
    }

    function invariant_balanceMatchesLedger() public view {
        assertEq(address(funding).balance, handler.ethIn() - handler.ethOut());
    }

    function invariant_pendingFeesCoveredByBalance() public view {
        assertTrue(address(funding).balance >= funding.pendingFees());
    }

    function invariant_stateMatchesData() public view {
        uint256 count = funding.campaignCount();
        for (uint256 id = 0; id < count; id++) {
            Crowdfunding.Campaign memory campaign = funding.getCampaign(id);
            Crowdfunding.Status status = funding.stateOf(id);
            if (status == Crowdfunding.Status.Paid) {
                assertTrue(campaign.withdrawn);
                assertTrue(campaign.pledged >= campaign.goal);
            } else if (status == Crowdfunding.Status.Successful) {
                assertTrue(!campaign.withdrawn);
                assertTrue(campaign.pledged >= campaign.goal);
            } else if (status == Crowdfunding.Status.Failed) {
                assertTrue(!campaign.withdrawn);
                assertTrue(campaign.pledged < campaign.goal);
                assertTrue(block.timestamp >= campaign.deadline);
            } else {
                assertTrue(!campaign.withdrawn);
                assertTrue(campaign.pledged < campaign.goal);
                assertTrue(block.timestamp < campaign.deadline);
            }
        }
    }

    function invariant_contributionsMatchLedger() public view {
        uint256 count = funding.campaignCount();
        for (uint256 id = 0; id < count; id++) {
            assertEq(funding.contributionOf(id, alice), handler.ledger(id, alice));
            assertEq(funding.contributionOf(id, bob), handler.ledger(id, bob));
        }
    }

    function invariant_rewardOnlyAfterSuccess() public view {
        uint256 count = funding.campaignCount();
        for (uint256 id = 0; id < count; id++) {
            address[2] memory actors = [alice, bob];
            for (uint256 i = 0; i < 2; i++) {
                if (!funding.hasClaimedReward(id, actors[i])) continue;
                Crowdfunding.Status status = funding.stateOf(id);
                assertTrue(status == Crowdfunding.Status.Successful || status == Crowdfunding.Status.Paid);
                assertTrue(funding.contributionOf(id, actors[i]) > 0);
            }
        }
    }
}
