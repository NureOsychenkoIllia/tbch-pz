// SPDX-License-Identifier: MIT
pragma solidity 0.8.28;

/// @title Author registry interface
/// @notice Campaign creation rights are checked through this interface.
interface IAuthorRegistry {
    /// @notice True if the account is an active author
    function isAuthor(address account) external view returns (bool);
}
