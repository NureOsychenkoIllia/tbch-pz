// SPDX-License-Identifier: MIT
pragma solidity 0.8.28;

import {IAccessControl} from "@openzeppelin/contracts/access/IAccessControl.sol";
import {Base} from "./Base.t.sol";
import {AuthorRegistry} from "../src/AuthorRegistry.sol";

contract AuthorRegistryTest is Base {
    event AuthorRegistered(address indexed account, string name, string metadataURI, uint64 at);
    event AuthorUpdated(address indexed account, string name, string metadataURI);
    event AuthorRevoked(address indexed account);

    function testRegisterAuthorStoresProfileAndRole() public {
        address newAuthor = makeAddr("newAuthor");
        vm.expectEmit(true, false, false, true, address(registry));
        emit AuthorRegistered(newAuthor, unicode"Іван", "ipfs://ivan", uint64(block.timestamp));
        vm.prank(verifier);
        registry.registerAuthor(newAuthor, unicode"Іван", "ipfs://ivan");

        AuthorRegistry.AuthorView memory view_ = registry.getAuthor(newAuthor);
        assertEq(view_.account, newAuthor);
        assertEq(view_.name, unicode"Іван");
        assertEq(view_.metadataURI, "ipfs://ivan");
        assertEq(view_.registeredAt, block.timestamp);
        assertTrue(view_.active);
        assertTrue(registry.isAuthor(newAuthor));
        assertTrue(registry.hasRole(registry.AUTHOR_ROLE(), newAuthor));
        assertEq(registry.authorsCount(), 2);
    }

    function testRegisterByNonVerifierReverts() public {
        vm.expectRevert(
            abi.encodeWithSelector(
                IAccessControl.AccessControlUnauthorizedAccount.selector,
                alice,
                registry.VERIFIER_ROLE()
            )
        );
        vm.prank(alice);
        registry.registerAuthor(alice, "Alice", "ipfs://a");
    }

    function testRegisterZeroAddressReverts() public {
        vm.prank(verifier);
        vm.expectRevert(AuthorRegistry.ZeroAddress.selector);
        registry.registerAuthor(address(0), "Nobody", "ipfs://0");
    }

    function testRegisterEmptyNameReverts() public {
        vm.prank(verifier);
        vm.expectRevert(AuthorRegistry.EmptyName.selector);
        registry.registerAuthor(alice, "", "ipfs://a");
    }

    function testRegisterTwiceReverts() public {
        vm.prank(verifier);
        vm.expectRevert(abi.encodeWithSelector(AuthorRegistry.AlreadyRegistered.selector, author));
        registry.registerAuthor(author, "Duplicate", "ipfs://d");
    }

    function testUpdateAuthor() public {
        vm.expectEmit(true, false, false, true, address(registry));
        emit AuthorUpdated(author, unicode"Нове ім'я", "ipfs://new");
        vm.prank(verifier);
        registry.updateAuthor(author, unicode"Нове ім'я", "ipfs://new");

        AuthorRegistry.AuthorView memory view_ = registry.getAuthor(author);
        assertEq(view_.name, unicode"Нове ім'я");
        assertEq(view_.metadataURI, "ipfs://new");
    }

    function testUpdateUnknownAuthorReverts() public {
        vm.prank(verifier);
        vm.expectRevert(abi.encodeWithSelector(AuthorRegistry.NotRegistered.selector, alice));
        registry.updateAuthor(alice, "Ghost", "ipfs://g");
    }

    function testUpdateWithEmptyNameReverts() public {
        vm.prank(verifier);
        vm.expectRevert(AuthorRegistry.EmptyName.selector);
        registry.updateAuthor(author, "", "ipfs://x");
    }

    function testRevokeAuthorRemovesRoleAndKeepsRecord() public {
        vm.expectEmit(true, false, false, false, address(registry));
        emit AuthorRevoked(author);
        vm.prank(verifier);
        registry.revokeAuthor(author);

        assertFalse(registry.isAuthor(author));
        assertFalse(registry.hasRole(registry.AUTHOR_ROLE(), author));
        AuthorRegistry.AuthorView memory view_ = registry.getAuthor(author);
        assertFalse(view_.active);
        assertEq(view_.name, unicode"Олена Автор");
    }

    function testRevokeUnknownAuthorReverts() public {
        vm.prank(verifier);
        vm.expectRevert(abi.encodeWithSelector(AuthorRegistry.NotRegistered.selector, alice));
        registry.revokeAuthor(alice);
    }

    function testUnknownAuthorProfileReverts() public {
        vm.expectRevert(abi.encodeWithSelector(AuthorRegistry.NotRegistered.selector, alice));
        registry.getAuthor(alice);
    }

    function testIsAuthorFalseForStranger() public view {
        assertFalse(registry.isAuthor(alice));
    }

    function testPagination() public {
        for (uint256 i = 0; i < 3; i++) {
            address extra = address(uint160(1000 + i));
            vm.prank(verifier);
            registry.registerAuthor(extra, "Author", "ipfs://x");
        }
        assertEq(registry.authorsCount(), 4);

        AuthorRegistry.AuthorView[] memory page = registry.getAuthors(1, 2);
        assertEq(page.length, 2);
        assertEq(page[0].account, address(uint160(1000)));
        assertEq(page[1].account, address(uint160(1001)));

        AuthorRegistry.AuthorView[] memory tail = registry.getAuthors(3, 10);
        assertEq(tail.length, 1);

        AuthorRegistry.AuthorView[] memory empty = registry.getAuthors(4, 1);
        assertEq(empty.length, 0);
    }

    function testPaginationOutOfRangeReverts() public {
        vm.expectRevert(AuthorRegistry.InvalidRange.selector);
        registry.getAuthors(5, 1);
    }

    function testConstructorRejectsZeroAdmin() public {
        vm.expectRevert(AuthorRegistry.ZeroAddress.selector);
        new AuthorRegistry(address(0));
    }
}
