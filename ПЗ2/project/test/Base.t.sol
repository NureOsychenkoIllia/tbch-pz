// SPDX-License-Identifier: MIT
pragma solidity 0.8.28;

import {Test} from "forge-std/Test.sol";

import {RewardToken} from "../src/RewardToken.sol";
import {AuthorRegistry} from "../src/AuthorRegistry.sol";
import {Crowdfunding} from "../src/Crowdfunding.sol";
import {IAuthorRegistry} from "../src/interfaces/IAuthorRegistry.sol";
import {IRewardToken} from "../src/interfaces/IRewardToken.sol";

/// @notice Shared setup for all contract tests.
abstract contract Base is Test {
    RewardToken internal token;
    AuthorRegistry internal registry;
    Crowdfunding internal funding;

    address internal admin = makeAddr("admin");
    address internal verifier = makeAddr("verifier");
    address internal treasury = makeAddr("treasury");
    address internal author = makeAddr("author");
    address internal alice = makeAddr("alice");
    address internal bob = makeAddr("bob");

    uint16 internal constant FEE_BPS = 250; // 2,5 %
    uint128 internal constant GOAL = 10 ether;
    uint64 internal constant DURATION = 7 days;

    function setUp() public virtual {
        vm.startPrank(admin);
        token = new RewardToken(admin);
        registry = new AuthorRegistry(admin);
        funding = new Crowdfunding(
            admin,
            IAuthorRegistry(address(registry)),
            IRewardToken(address(token)),
            treasury,
            FEE_BPS
        );
        registry.grantRole(registry.VERIFIER_ROLE(), verifier);
        token.grantRole(token.MINTER_ROLE(), address(funding));
        vm.stopPrank();

        vm.prank(verifier);
        registry.registerAuthor(author, unicode"Олена Автор", "ipfs://author");

        vm.deal(alice, 100 ether);
        vm.deal(bob, 100 ether);
    }

    function createCampaign() internal returns (uint256 id) {
        vm.prank(author);
        id = funding.createCampaign(GOAL, DURATION, "ipfs://campaign");
    }

    function contribute(uint256 id, address who, uint256 amount) internal {
        vm.prank(who);
        funding.contribute{value: amount}(id);
    }
}
