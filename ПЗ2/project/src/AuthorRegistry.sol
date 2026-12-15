// SPDX-License-Identifier: MIT
pragma solidity 0.8.28;

import {AccessControl} from "@openzeppelin/contracts/access/AccessControl.sol";
import {IAuthorRegistry} from "./interfaces/IAuthorRegistry.sol";

/// @title Campaign author registry
/// @notice Author profiles and roles; campaigns require an active AUTHOR_ROLE.
contract AuthorRegistry is AccessControl, IAuthorRegistry {
    /// @notice Role allowed to register and revoke authors
    bytes32 public constant VERIFIER_ROLE = keccak256("VERIFIER_ROLE");
    /// @notice Campaign author role
    bytes32 public constant AUTHOR_ROLE = keccak256("AUTHOR_ROLE");

    /// @notice Author profile
    struct Author {
        string name;
        string metadataURI;
        uint64 registeredAt;
        bool active;
    }

    /// @notice Paginated view of a profile
    struct AuthorView {
        address account;
        string name;
        string metadataURI;
        uint64 registeredAt;
        bool active;
    }

    mapping(address => Author) private _authors;
    address[] private _accounts;
    mapping(address => bool) private _known;

    event AuthorRegistered(address indexed account, string name, string metadataURI, uint64 at);
    event AuthorUpdated(address indexed account, string name, string metadataURI);
    event AuthorRevoked(address indexed account);

    error ZeroAddress();
    error EmptyName();
    error AlreadyRegistered(address account);
    error NotRegistered(address account);
    error InvalidRange();

    /// @param admin Role administrator
    constructor(address admin) {
        if (admin == address(0)) revert ZeroAddress();
        _grantRole(DEFAULT_ADMIN_ROLE, admin);
    }

    /// @notice Registers an author and grants AUTHOR_ROLE
    /// @param account Author address
    /// @param name Display name
    /// @param metadataURI Profile link or document hash
    function registerAuthor(address account, string calldata name, string calldata metadataURI)
        external
        onlyRole(VERIFIER_ROLE)
    {
        if (account == address(0)) revert ZeroAddress();
        if (bytes(name).length == 0) revert EmptyName();
        if (_authors[account].registeredAt != 0) revert AlreadyRegistered(account);

        _authors[account] = Author({
            name: name,
            metadataURI: metadataURI,
            registeredAt: uint64(block.timestamp),
            active: true
        });
        if (!_known[account]) {
            _known[account] = true;
            _accounts.push(account);
        }
        _grantRole(AUTHOR_ROLE, account);
        emit AuthorRegistered(account, name, metadataURI, uint64(block.timestamp));
    }

    /// @notice Updates an author profile
    function updateAuthor(address account, string calldata name, string calldata metadataURI)
        external
        onlyRole(VERIFIER_ROLE)
    {
        Author storage author = _authors[account];
        if (author.registeredAt == 0) revert NotRegistered(account);
        if (bytes(name).length == 0) revert EmptyName();
        author.name = name;
        author.metadataURI = metadataURI;
        emit AuthorUpdated(account, name, metadataURI);
    }

    /// @notice Revokes the author role
    function revokeAuthor(address account) external onlyRole(VERIFIER_ROLE) {
        Author storage author = _authors[account];
        if (author.registeredAt == 0) revert NotRegistered(account);
        author.active = false;
        _revokeRole(AUTHOR_ROLE, account);
        emit AuthorRevoked(account);
    }

    /// @notice Returns true for an active author
    function isAuthor(address account) external view returns (bool) {
        return _authors[account].active && hasRole(AUTHOR_ROLE, account);
    }

    /// @notice Returns an author profile
    function getAuthor(address account) external view returns (AuthorView memory) {
        Author storage author = _authors[account];
        if (author.registeredAt == 0) revert NotRegistered(account);
        return AuthorView({
            account: account,
            name: author.name,
            metadataURI: author.metadataURI,
            registeredAt: author.registeredAt,
            active: author.active
        });
    }

    /// @notice Number of registered authors
    function authorsCount() external view returns (uint256) {
        return _accounts.length;
    }

    /// @notice Paginated profiles: offset, then at most limit entries
    function getAuthors(uint256 offset, uint256 limit)
        external
        view
        returns (AuthorView[] memory page)
    {
        uint256 total = _accounts.length;
        if (offset > total) revert InvalidRange();
        uint256 end = offset + limit;
        if (end > total) end = total;
        page = new AuthorView[](end - offset);
        for (uint256 i = offset; i < end; i++) {
            address account = _accounts[i];
            Author storage author = _authors[account];
            page[i - offset] = AuthorView({
                account: account,
                name: author.name,
                metadataURI: author.metadataURI,
                registeredAt: author.registeredAt,
                active: author.active
            });
        }
    }
}
