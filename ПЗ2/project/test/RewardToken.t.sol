// SPDX-License-Identifier: MIT
pragma solidity 0.8.28;

import {IAccessControl} from "@openzeppelin/contracts/access/IAccessControl.sol";
import {Base} from "./Base.t.sol";
import {RewardToken} from "../src/RewardToken.sol";

contract RewardTokenTest is Base {
    event Transfer(address indexed from, address indexed to, uint256 value);

    function testMetadata() public view {
        assertEq(token.name(), "Crowdfund Reward Token");
        assertEq(token.symbol(), "CFR");
        assertEq(token.totalSupply(), 0);
    }

    function testAdminCanMintThroughRole() public {
        bytes32 minter = token.MINTER_ROLE();
        vm.prank(admin);
        token.grantRole(minter, admin);

        vm.expectEmit(address(token));
        emit Transfer(address(0), alice, 5 ether);
        vm.prank(admin);
        token.mint(alice, 5 ether);

        assertEq(token.balanceOf(alice), 5 ether);
        assertEq(token.totalSupply(), 5 ether);
    }

    function testMintWithoutRoleReverts() public {
        bytes32 minter = token.MINTER_ROLE();
        vm.expectRevert(
            abi.encodeWithSelector(
                IAccessControl.AccessControlUnauthorizedAccount.selector, alice, minter
            )
        );
        vm.prank(alice);
        token.mint(alice, 1);
    }

    function testMintToZeroAddressReverts() public {
        bytes32 minter = token.MINTER_ROLE();
        vm.prank(admin);
        token.grantRole(minter, admin);
        vm.expectRevert(RewardToken.ZeroAddress.selector);
        vm.prank(admin);
        token.mint(address(0), 1);
    }

    function testConstructorRejectsZeroAdmin() public {
        vm.expectRevert(RewardToken.ZeroAddress.selector);
        new RewardToken(address(0));
    }
}
