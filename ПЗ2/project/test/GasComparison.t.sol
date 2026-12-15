// SPDX-License-Identifier: MIT
pragma solidity 0.8.28;

import {Test, console2} from "forge-std/Test.sol";

import {RewardToken} from "../src/RewardToken.sol";
import {AuthorRegistry} from "../src/AuthorRegistry.sol";
import {Crowdfunding} from "../src/Crowdfunding.sol";
import {CrowdfundingBaseline} from "../src/baseline/CrowdfundingBaseline.sol";
import {IAuthorRegistry} from "../src/interfaces/IAuthorRegistry.sol";
import {IRewardToken} from "../src/interfaces/IRewardToken.sol";

/// @notice Measures gas for optimized and baseline contracts.
contract GasComparisonTest is Test {
    address internal admin = makeAddr("admin");
    address internal verifier = makeAddr("verifier");
    address internal treasury = makeAddr("treasury");
    address internal author = makeAddr("author");
    address internal alice = makeAddr("alice");

    RewardToken internal token;
    AuthorRegistry internal registry;
    Crowdfunding internal optimized;
    CrowdfundingBaseline internal baseline;

    uint256 internal optimizedId;
    uint256 internal baselineId;

    function setUp() public {
        vm.startPrank(admin);
        token = new RewardToken(admin);
        registry = new AuthorRegistry(admin);
        optimized = new Crowdfunding(
            admin, IAuthorRegistry(address(registry)), IRewardToken(address(token)), treasury, 250
        );
        baseline = new CrowdfundingBaseline(address(registry), treasury, 250);
        registry.grantRole(registry.VERIFIER_ROLE(), verifier);
        token.grantRole(token.MINTER_ROLE(), address(optimized));
        vm.stopPrank();

        vm.prank(verifier);
        registry.registerAuthor(author, "Author", "ipfs://author");
        vm.deal(alice, 100 ether);
    }

    function testDeploymentGas() public {
        uint256 g = gasleft();
        RewardToken t = new RewardToken(admin);
        console2.log("deploy RewardToken", g - gasleft());

        g = gasleft();
        AuthorRegistry r = new AuthorRegistry(admin);
        console2.log("deploy AuthorRegistry", g - gasleft());

        g = gasleft();
        new Crowdfunding(
            admin, IAuthorRegistry(address(r)), IRewardToken(address(t)), treasury, 250
        );
        console2.log("deploy Crowdfunding", g - gasleft());
    }

    function testGasCreateCampaign() public {
        vm.startPrank(author);
        uint256 g0 = gasleft();
        optimizedId = optimized.createCampaign(10 ether, 7 days, "ipfs://campaign");
        uint256 optimizedGas = g0 - gasleft();

        g0 = gasleft();
        baselineId = baseline.createCampaign(10 ether, 7 days, "ipfs://campaign");
        uint256 baselineGas = g0 - gasleft();
        vm.stopPrank();

        console2.log("createCampaign optimized:", optimizedGas);
        console2.log("createCampaign baseline: ", baselineGas);
        assertLt(optimizedGas, baselineGas, "packed storage must be cheaper");
    }

    function testGasContribute() public {
        vm.startPrank(author);
        optimizedId = optimized.createCampaign(10 ether, 7 days, "ipfs://campaign");
        baselineId = baseline.createCampaign(10 ether, 7 days, "ipfs://campaign");
        vm.stopPrank();

        vm.startPrank(alice);
        uint256 g0 = gasleft();
        optimized.contribute{value: 1 ether}(optimizedId);
        uint256 optimizedGas = g0 - gasleft();

        g0 = gasleft();
        baseline.contribute{value: 1 ether}(baselineId);
        uint256 baselineGas = g0 - gasleft();
        vm.stopPrank();

        console2.log("contribute optimized:", optimizedGas);
        console2.log("contribute baseline: ", baselineGas);
        assertLt(optimizedGas, baselineGas, "custom errors and packing must be cheaper");
    }

    function testGasWithdraw() public {
        vm.startPrank(author);
        optimizedId = optimized.createCampaign(10 ether, 7 days, "ipfs://campaign");
        baselineId = baseline.createCampaign(10 ether, 7 days, "ipfs://campaign");
        vm.stopPrank();

        vm.startPrank(alice);
        optimized.contribute{value: 10 ether}(optimizedId);
        baseline.contribute{value: 10 ether}(baselineId);
        vm.stopPrank();

        vm.startPrank(author);
        uint256 g0 = gasleft();
        optimized.withdraw(optimizedId);
        uint256 optimizedGas = g0 - gasleft();

        g0 = gasleft();
        baseline.withdraw(baselineId);
        uint256 baselineGas = g0 - gasleft();
        vm.stopPrank();

        console2.log("withdraw optimized:", optimizedGas);
        console2.log("withdraw baseline: ", baselineGas);
        assertLt(optimizedGas, baselineGas, "immutable variables must be cheaper");
    }
}
