// SPDX-License-Identifier: MIT
pragma solidity 0.8.28;

import {Script, console2} from "forge-std/Script.sol";
import {RewardToken} from "../src/RewardToken.sol";
import {AuthorRegistry} from "../src/AuthorRegistry.sol";
import {Crowdfunding} from "../src/Crowdfunding.sol";
import {IAuthorRegistry} from "../src/interfaces/IAuthorRegistry.sol";
import {IRewardToken} from "../src/interfaces/IRewardToken.sol";

/// @notice Deploys contracts, wires roles and saves addresses to JSON.
/// @dev Reads PRIVATE_KEY, TREASURY and FEE_BPS from the environment.
contract Deploy is Script {
    function run()
        external
        returns (RewardToken token, AuthorRegistry registry, Crowdfunding funding)
    {
        uint256 privateKey = vm.envUint("PRIVATE_KEY");
        address deployer = vm.addr(privateKey);
        address treasury = vm.envOr("TREASURY", deployer);
        uint16 feeBps = uint16(vm.envOr("FEE_BPS", uint256(250)));

        vm.startBroadcast(privateKey);
        token = new RewardToken(deployer);
        registry = new AuthorRegistry(deployer);
        funding = new Crowdfunding(
            deployer,
            IAuthorRegistry(address(registry)),
            IRewardToken(address(token)),
            treasury,
            feeBps
        );
        token.grantRole(token.MINTER_ROLE(), address(funding));
        registry.grantRole(registry.VERIFIER_ROLE(), deployer);
        vm.stopBroadcast();

        console2.log("deployer", deployer);
        console2.log("treasury", treasury);
        console2.log("feeBps", feeBps);
        console2.log("RewardToken", address(token));
        console2.log("AuthorRegistry", address(registry));
        console2.log("Crowdfunding", address(funding));

        string memory obj = "deployment";
        vm.serializeUint(obj, "chainId", block.chainid);
        vm.serializeAddress(obj, "deployer", deployer);
        vm.serializeAddress(obj, "treasury", treasury);
        vm.serializeUint(obj, "feeBps", feeBps);
        vm.serializeAddress(obj, "token", address(token));
        vm.serializeAddress(obj, "registry", address(registry));
        string memory json = vm.serializeAddress(obj, "crowdfunding", address(funding));
        vm.writeJson(json, string.concat("./deployments/", vm.toString(block.chainid), ".json"));
    }
}
