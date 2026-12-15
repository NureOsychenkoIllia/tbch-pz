// SPDX-License-Identifier: MIT
pragma solidity 0.8.28;

import {Test} from "forge-std/Test.sol";

import {RewardToken} from "../src/RewardToken.sol";
import {AuthorRegistry} from "../src/AuthorRegistry.sol";
import {Crowdfunding} from "../src/Crowdfunding.sol";
import {VulnerableCrowdfunding} from "../src/vulnerable/VulnerableCrowdfunding.sol";
import {ReentrancyAttacker, FixedAttacker} from "../src/vulnerable/ReentrancyAttacker.sol";
import {IAuthorRegistry} from "../src/interfaces/IAuthorRegistry.sol";
import {IRewardToken} from "../src/interfaces/IRewardToken.sol";

contract ReentrancyTest is Test {
    address internal admin = makeAddr("admin");
    address internal verifier = makeAddr("verifier");
    address internal treasury = makeAddr("treasury");
    address internal author = makeAddr("author");

    RewardToken internal token;
    AuthorRegistry internal registry;
    Crowdfunding internal funding;
    VulnerableCrowdfunding internal vault;

    receive() external payable {}

    function setUp() public {
        vm.startPrank(admin);
        token = new RewardToken(admin);
        registry = new AuthorRegistry(admin);
        funding = new Crowdfunding(
            admin, IAuthorRegistry(address(registry)), IRewardToken(address(token)), treasury, 250
        );
        registry.grantRole(registry.VERIFIER_ROLE(), verifier);
        token.grantRole(token.MINTER_ROLE(), address(funding));
        vm.stopPrank();

        vm.prank(verifier);
        registry.registerAuthor(author, "Author", "ipfs://author");

        vault = new VulnerableCrowdfunding();
        vm.deal(address(this), 100 ether);
    }

    /// @notice Vulnerable version: contribution zeroed after the external call.
    function testVulnerableContractIsDrained() public {
        vault.createCampaign(10 ether, 1 days);
        vault.contribute{value: 5 ether}(0);
        ReentrancyAttacker attacker = new ReentrancyAttacker(address(vault));
        attacker.join{value: 1 ether}(0);
        vm.warp(block.timestamp + 1 days);
        attacker.attack(0);

        assertGt(attacker.reentries(), 0, "reentrancy did not happen");
        assertEq(address(vault).balance, 0, "vault still holds funds");
        assertEq(address(attacker).balance, 6 ether, "attacker did not drain the vault");
    }

    /// @notice Fixed version: contribution zeroed before the call, so re-entry fails.
    function testFixedContractRejectsReentrancy() public {
        vm.prank(author);
        uint256 id = funding.createCampaign(10 ether, 1 days, "ipfs://campaign");
        vm.prank(address(this));
        funding.contribute{value: 5 ether}(id);
        FixedAttacker attacker = new FixedAttacker(address(funding));
        attacker.join{value: 1 ether}(id);
        vm.warp(block.timestamp + 1 days);
        attacker.attack(id);

        assertEq(attacker.reentryAttempts(), 1, "attacker did not try to reenter");
        assertEq(address(attacker).balance, 1 ether, "attacker made a profit");
        assertEq(address(funding).balance, 5 ether, "victim funds were stolen");
        assertEq(funding.contributionOf(id, address(this)), 5 ether, "victim record was damaged");
    }

    function testFixedContractRefundStillWorksForHonestUser() public {
        vm.prank(author);
        uint256 id = funding.createCampaign(10 ether, 1 days, "ipfs://campaign");
        vm.prank(address(this));
        funding.contribute{value: 5 ether}(id);
        vm.warp(block.timestamp + 1 days);

        uint256 before = address(this).balance;
        funding.claimRefund(id);
        assertEq(address(this).balance - before, 5 ether);
    }
}
