// SPDX-License-Identifier: MIT
pragma solidity 0.8.28;

import {Script, console2} from "forge-std/Script.sol";
import {RewardToken} from "../src/RewardToken.sol";
import {AuthorRegistry} from "../src/AuthorRegistry.sol";
import {Crowdfunding} from "../src/Crowdfunding.sol";

/// @notice Seeds demo authors and campaigns.
contract Seed is Script {
    function _load() internal view returns (AuthorRegistry registry, Crowdfunding funding) {
        string memory path = string.concat("./deployments/", vm.toString(block.chainid), ".json");
        string memory json = vm.readFile(path);
        registry = AuthorRegistry(vm.parseJsonAddress(json, ".registry"));
        funding = Crowdfunding(payable(vm.parseJsonAddress(json, ".crowdfunding")));
    }

    function run() external {
        uint256 privateKey = vm.envUint("PRIVATE_KEY");
        address deployer = vm.addr(privateKey);
        address author = vm.envOr("AUTHOR", deployer);

        (AuthorRegistry registry, Crowdfunding funding) = _load();

        vm.startBroadcast(privateKey);
        if (!registry.isAuthor(author)) {
            registry.registerAuthor(author, "Demo Author", "ipfs://demo-author");
        }
        if (!registry.isAuthor(deployer)) {
            registry.registerAuthor(deployer, "Platform", "ipfs://platform");
        }
        vm.stopBroadcast();

        console2.log("author", author);
        console2.log("registry", address(registry));
        console2.log("funding", address(funding));
    }
}
