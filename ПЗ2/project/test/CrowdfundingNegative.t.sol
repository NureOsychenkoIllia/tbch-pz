// SPDX-License-Identifier: MIT
pragma solidity 0.8.28;

import {IAccessControl} from "@openzeppelin/contracts/access/IAccessControl.sol";
import {Base} from "./Base.t.sol";
import {Crowdfunding} from "../src/Crowdfunding.sol";
import {AuthorRegistry} from "../src/AuthorRegistry.sol";
import {RewardToken} from "../src/RewardToken.sol";
import {IAuthorRegistry} from "../src/interfaces/IAuthorRegistry.sol";
import {IRewardToken} from "../src/interfaces/IRewardToken.sol";

contract CrowdfundingNegativeTest is Base {
    function testCreateByStrangerReverts() public {
        vm.expectRevert(abi.encodeWithSelector(Crowdfunding.NotAuthor.selector, alice));
        vm.prank(alice);
        funding.createCampaign(GOAL, DURATION, "ipfs://x");
    }

    function testCreateWithZeroGoalReverts() public {
        vm.expectRevert(Crowdfunding.InvalidGoal.selector);
        vm.prank(author);
        funding.createCampaign(0, DURATION, "ipfs://x");
    }

    function testCreateWithZeroDurationReverts() public {
        vm.expectRevert(Crowdfunding.InvalidDuration.selector);
        vm.prank(author);
        funding.createCampaign(GOAL, 0, "ipfs://x");
    }

    function testCreateWithTooLongDurationReverts() public {
        vm.expectRevert(Crowdfunding.InvalidDuration.selector);
        vm.prank(author);
        funding.createCampaign(GOAL, 366 days, "ipfs://x");
    }

    function testCreateWithEmptyMetadataReverts() public {
        vm.expectRevert(Crowdfunding.EmptyMetadata.selector);
        vm.prank(author);
        funding.createCampaign(GOAL, DURATION, "");
    }

    function testCreateAfterAuthorWasRevokedReverts() public {
        vm.prank(verifier);
        registry.revokeAuthor(author);
        vm.expectRevert(abi.encodeWithSelector(Crowdfunding.NotAuthor.selector, author));
        vm.prank(author);
        funding.createCampaign(GOAL, DURATION, "ipfs://x");
    }

    function testContributeToUnknownCampaignReverts() public {
        vm.expectRevert(abi.encodeWithSelector(Crowdfunding.CampaignNotFound.selector, 0));
        vm.prank(alice);
        funding.contribute{value: 1 ether}(0);
    }

    function testContributeZeroReverts() public {
        uint256 id = createCampaign();
        vm.expectRevert(Crowdfunding.ZeroAmount.selector);
        vm.prank(alice);
        funding.contribute{value: 0}(id);
    }

    function testContributeAfterGoalReverts() public {
        uint256 id = createCampaign();
        contribute(id, alice, GOAL);
        vm.expectRevert(abi.encodeWithSelector(Crowdfunding.CampaignInactive.selector, id));
        vm.prank(bob);
        funding.contribute{value: 1 ether}(id);
    }

    function testContributeAfterDeadlineReverts() public {
        uint256 id = createCampaign();
        vm.warp(block.timestamp + DURATION);
        vm.expectRevert(abi.encodeWithSelector(Crowdfunding.CampaignInactive.selector, id));
        vm.prank(alice);
        funding.contribute{value: 1 ether}(id);
    }

    function testWithdrawByStrangerReverts() public {
        uint256 id = createCampaign();
        contribute(id, alice, GOAL);
        vm.expectRevert(abi.encodeWithSelector(Crowdfunding.NotCampaignAuthor.selector, id, alice));
        vm.prank(alice);
        funding.withdraw(id);
    }

    function testWithdrawBeforeGoalReverts() public {
        uint256 id = createCampaign();
        contribute(id, alice, 1 ether);
        vm.expectRevert(abi.encodeWithSelector(Crowdfunding.CampaignInactive.selector, id));
        vm.prank(author);
        funding.withdraw(id);
    }

    function testWithdrawAfterFailureReverts() public {
        uint256 id = createCampaign();
        contribute(id, alice, 1 ether);
        vm.warp(block.timestamp + DURATION);
        vm.expectRevert(abi.encodeWithSelector(Crowdfunding.CampaignInactive.selector, id));
        vm.prank(author);
        funding.withdraw(id);
    }

    function testWithdrawTwiceReverts() public {
        uint256 id = createCampaign();
        contribute(id, alice, GOAL);
        vm.prank(author);
        funding.withdraw(id);
        vm.expectRevert(abi.encodeWithSelector(Crowdfunding.CampaignInactive.selector, id));
        vm.prank(author);
        funding.withdraw(id);
    }

    function testWithdrawUnknownCampaignReverts() public {
        vm.expectRevert(abi.encodeWithSelector(Crowdfunding.CampaignNotFound.selector, 7));
        vm.prank(author);
        funding.withdraw(7);
    }

    function testRefundWhileActiveReverts() public {
        uint256 id = createCampaign();
        contribute(id, alice, 1 ether);
        vm.expectRevert(abi.encodeWithSelector(Crowdfunding.CampaignInactive.selector, id));
        vm.prank(alice);
        funding.claimRefund(id);
    }

    function testRefundAfterSuccessReverts() public {
        uint256 id = createCampaign();
        contribute(id, alice, GOAL);
        vm.expectRevert(abi.encodeWithSelector(Crowdfunding.CampaignInactive.selector, id));
        vm.prank(alice);
        funding.claimRefund(id);
    }

    function testRefundWithoutContributionReverts() public {
        uint256 id = createCampaign();
        vm.warp(block.timestamp + DURATION);
        vm.expectRevert(abi.encodeWithSelector(Crowdfunding.NothingToClaim.selector, id, bob));
        vm.prank(bob);
        funding.claimRefund(id);
    }

    function testRefundTwiceReverts() public {
        uint256 id = createCampaign();
        contribute(id, alice, 1 ether);
        vm.warp(block.timestamp + DURATION);
        vm.prank(alice);
        funding.claimRefund(id);
        vm.expectRevert(abi.encodeWithSelector(Crowdfunding.NothingToClaim.selector, id, alice));
        vm.prank(alice);
        funding.claimRefund(id);
    }

    function testRefundUnknownCampaignReverts() public {
        vm.expectRevert(abi.encodeWithSelector(Crowdfunding.CampaignNotFound.selector, 3));
        vm.prank(alice);
        funding.claimRefund(3);
    }

    function testRewardWhileActiveReverts() public {
        uint256 id = createCampaign();
        contribute(id, alice, 1 ether);
        vm.expectRevert(abi.encodeWithSelector(Crowdfunding.CampaignInactive.selector, id));
        vm.prank(alice);
        funding.claimReward(id);
    }

    function testRewardAfterFailureReverts() public {
        uint256 id = createCampaign();
        contribute(id, alice, 1 ether);
        vm.warp(block.timestamp + DURATION);
        vm.expectRevert(abi.encodeWithSelector(Crowdfunding.CampaignInactive.selector, id));
        vm.prank(alice);
        funding.claimReward(id);
    }

    function testRewardWithoutContributionReverts() public {
        uint256 id = createCampaign();
        contribute(id, alice, GOAL);
        vm.expectRevert(abi.encodeWithSelector(Crowdfunding.NothingToClaim.selector, id, bob));
        vm.prank(bob);
        funding.claimReward(id);
    }

    function testRewardTwiceReverts() public {
        uint256 id = createCampaign();
        contribute(id, alice, GOAL);
        vm.prank(alice);
        funding.claimReward(id);
        vm.expectRevert(abi.encodeWithSelector(Crowdfunding.AlreadyClaimed.selector, id, alice));
        vm.prank(alice);
        funding.claimReward(id);
    }

    function testWithdrawFeesByStrangerReverts() public {
        vm.expectRevert(abi.encodeWithSelector(Crowdfunding.NotTreasury.selector, alice));
        vm.prank(alice);
        funding.withdrawFees();
    }

    function testWithdrawFeesWhenEmptyReverts() public {
        vm.expectRevert(Crowdfunding.NoFees.selector);
        vm.prank(treasury);
        funding.withdrawFees();
    }

    function testSetFeeByStrangerReverts() public {
        vm.expectRevert(
            abi.encodeWithSelector(
                IAccessControl.AccessControlUnauthorizedAccount.selector,
                alice,
                funding.DEFAULT_ADMIN_ROLE()
            )
        );
        vm.prank(alice);
        funding.setFeeBps(100);
    }

    function testSetFeeTooHighReverts() public {
        vm.expectRevert(abi.encodeWithSelector(Crowdfunding.FeeTooHigh.selector, 1001));
        vm.prank(admin);
        funding.setFeeBps(1001);
    }

    function testSetTreasuryByStrangerReverts() public {
        vm.expectRevert(
            abi.encodeWithSelector(
                IAccessControl.AccessControlUnauthorizedAccount.selector,
                alice,
                funding.DEFAULT_ADMIN_ROLE()
            )
        );
        vm.prank(alice);
        funding.setTreasury(alice);
    }

    function testSetTreasuryToZeroReverts() public {
        vm.expectRevert(Crowdfunding.ZeroAddress.selector);
        vm.prank(admin);
        funding.setTreasury(address(0));
    }

    function testPauseByStrangerReverts() public {
        vm.expectRevert(
            abi.encodeWithSelector(
                IAccessControl.AccessControlUnauthorizedAccount.selector,
                alice,
                funding.PAUSER_ROLE()
            )
        );
        vm.prank(alice);
        funding.pause();
    }

    function testUnpauseByStrangerReverts() public {
        vm.expectRevert(
            abi.encodeWithSelector(
                IAccessControl.AccessControlUnauthorizedAccount.selector,
                alice,
                funding.PAUSER_ROLE()
            )
        );
        vm.prank(alice);
        funding.unpause();
    }

    function testViewsRejectUnknownCampaign() public {
        vm.expectRevert(abi.encodeWithSelector(Crowdfunding.CampaignNotFound.selector, 0));
        funding.stateOf(0);
        vm.expectRevert(abi.encodeWithSelector(Crowdfunding.CampaignNotFound.selector, 0));
        funding.getCampaign(0);
        vm.expectRevert(abi.encodeWithSelector(Crowdfunding.CampaignNotFound.selector, 0));
        funding.campaignMetadata(0);
        vm.expectRevert(abi.encodeWithSelector(Crowdfunding.CampaignNotFound.selector, 0));
        funding.contributionOf(0, alice);
        vm.expectRevert(abi.encodeWithSelector(Crowdfunding.CampaignNotFound.selector, 0));
        funding.rewardPreview(0, alice);
    }

    function testConstructorRejectsZeroAdmin() public {
        vm.expectRevert(Crowdfunding.ZeroAddress.selector);
        new Crowdfunding(
            address(0),
            IAuthorRegistry(address(registry)),
            IRewardToken(address(token)),
            treasury,
            0
        );
    }

    function testConstructorRejectsZeroRegistry() public {
        vm.expectRevert(Crowdfunding.ZeroAddress.selector);
        new Crowdfunding(
            admin, IAuthorRegistry(address(0)), IRewardToken(address(token)), treasury, 0
        );
    }

    function testConstructorRejectsZeroToken() public {
        vm.expectRevert(Crowdfunding.ZeroAddress.selector);
        new Crowdfunding(
            admin, IAuthorRegistry(address(registry)), IRewardToken(address(0)), treasury, 0
        );
    }

    function testConstructorRejectsZeroTreasury() public {
        vm.expectRevert(Crowdfunding.ZeroAddress.selector);
        new Crowdfunding(
            admin, IAuthorRegistry(address(registry)), IRewardToken(address(token)), address(0), 0
        );
    }

    function testConstructorRejectsHighFee() public {
        vm.expectRevert(abi.encodeWithSelector(Crowdfunding.FeeTooHigh.selector, 1001));
        new Crowdfunding(
            admin, IAuthorRegistry(address(registry)), IRewardToken(address(token)), treasury, 1001
        );
    }

    function testRegistryInterfacesAreWired() public view {
        assertEq(address(funding.REGISTRY()), address(registry));
        assertEq(address(funding.REWARD_TOKEN()), address(token));
        assertTrue(registry.isAuthor(author));
        assertFalse(registry.isAuthor(alice));
        assertEq(registry.authorsCount(), 1);
    }
}

/// @notice Rejects ETH; used to cover failed-transfer branches.
contract RejectingReceiver {
    receive() external payable {
        revert("no ether accepted");
    }

    function execute(address target, uint256 value, bytes calldata data)
        external
        returns (bool ok)
    {
        (ok,) = target.call{value: value}(data);
    }
}

contract TransferFailureTest is Base {
    RejectingReceiver internal rejector;

    function setUp() public override {
        super.setUp();
        rejector = new RejectingReceiver();
        vm.deal(address(rejector), 10 ether);
        vm.prank(verifier);
        registry.registerAuthor(address(rejector), "Rejector", "ipfs://rejector");
    }

    function testWithdrawRevertsWhenAuthorRejectsEther() public {
        vm.prank(address(rejector));
        uint256 id = funding.createCampaign(GOAL, DURATION, "ipfs://campaign");
        contribute(id, alice, GOAL);

        vm.expectRevert(
            abi.encodeWithSelector(
                Crowdfunding.TransferFailed.selector, address(rejector), 9.75 ether
            )
        );
        vm.prank(address(rejector));
        funding.withdraw(id);
    }

    function testRefundRevertsWhenContributorRejectsEther() public {
        uint256 id = createCampaign();
        vm.prank(address(rejector));
        funding.contribute{value: 1 ether}(id);
        vm.warp(block.timestamp + DURATION);

        vm.expectRevert(
            abi.encodeWithSelector(Crowdfunding.TransferFailed.selector, address(rejector), 1 ether)
        );
        vm.prank(address(rejector));
        funding.claimRefund(id);
    }

    function testWithdrawFeesRevertsWhenTreasuryRejectsEther() public {
        vm.prank(admin);
        funding.setTreasury(address(rejector));

        uint256 id = createCampaign();
        contribute(id, alice, GOAL);
        vm.prank(author);
        funding.withdraw(id);

        vm.expectRevert(
            abi.encodeWithSelector(
                Crowdfunding.TransferFailed.selector, address(rejector), 0.25 ether
            )
        );
        vm.prank(address(rejector));
        funding.withdrawFees();
    }

    function testContributeRejectsValueAboveUint128() public {
        vm.prank(author);
        uint256 id = funding.createCampaign(type(uint128).max, DURATION, "ipfs://huge");

        uint256 tooMuch = uint256(type(uint128).max) + 1;
        vm.deal(alice, tooMuch);
        vm.expectRevert(Crowdfunding.AmountTooLarge.selector);
        vm.prank(alice);
        funding.contribute{value: tooMuch}(id);
    }

    function testContributeRejectsPledgedOverflow() public {
        vm.prank(author);
        uint256 id = funding.createCampaign(type(uint128).max, DURATION, "ipfs://huge");

        uint256 almost = uint256(type(uint128).max) - 1;
        vm.deal(alice, almost + 2);
        vm.prank(alice);
        funding.contribute{value: almost}(id);

        vm.expectRevert(Crowdfunding.AmountTooLarge.selector);
        vm.prank(alice);
        funding.contribute{value: 2}(id);
    }
}
