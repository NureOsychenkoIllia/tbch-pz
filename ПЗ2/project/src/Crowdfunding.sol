// SPDX-License-Identifier: MIT
pragma solidity 0.8.28;

import {AccessControl} from "@openzeppelin/contracts/access/AccessControl.sol";
import {Pausable} from "@openzeppelin/contracts/utils/Pausable.sol";
import {ReentrancyGuard} from "@openzeppelin/contracts/utils/ReentrancyGuard.sol";

import {IAuthorRegistry} from "./interfaces/IAuthorRegistry.sol";
import {IRewardToken} from "./interfaces/IRewardToken.sol";

/// @title Crowdfunding with refunds
/// @notice Verified authors create campaigns; contributors send ETH.
contract Crowdfunding is AccessControl, Pausable, ReentrancyGuard {
    /// @notice Role allowed to pause critical functions
    bytes32 public constant PAUSER_ROLE = keccak256("PAUSER_ROLE");

    /// @notice Fee denominator
    uint256 public constant BPS_DENOMINATOR = 10_000;
    /// @notice Maximum platform fee (10%)
    uint16 public constant MAX_FEE_BPS = 1_000;
    /// @notice Reward tokens per 1 ETH
    uint256 public constant REWARD_PER_ETH = 100e18;
    /// @notice Maximum campaign duration (one year)
    uint64 public constant MAX_DURATION = 365 days;

    /// @notice Campaign state
    enum Status {
        None,
        Active,
        Successful,
        Failed,
        Paid
    }

    /// @notice Campaign data
    /// @dev Fields are packed into three storage slots
    struct Campaign {
        uint128 goal;
        uint128 pledged;
        address author;
        uint64 deadline;
        bool withdrawn;
        uint64 createdAt;
    }

    /// @notice Paginated campaign view
    struct CampaignView {
        uint256 id;
        address author;
        uint128 goal;
        uint128 pledged;
        uint64 deadline;
        uint64 createdAt;
        bool withdrawn;
        Status status;
        string metadataURI;
    }

    IAuthorRegistry public immutable REGISTRY;
    IRewardToken public immutable REWARD_TOKEN;

    address public treasury;
    uint16 public feeBps;
    uint256 public campaignCount;
    uint256 public pendingFees;

    mapping(uint256 => Campaign) private _campaigns;
    mapping(uint256 => string) private _metadata;
    mapping(uint256 => mapping(address => uint256)) private _contributions;
    mapping(uint256 => mapping(address => bool)) private _rewardClaimed;

    event CampaignCreated(
        uint256 indexed id,
        address indexed author,
        uint128 goal,
        uint64 deadline,
        string metadataURI
    );
    event Contribution(
        uint256 indexed id, address indexed contributor, uint256 amount, uint128 pledged
    );
    event FundsWithdrawn(uint256 indexed id, address indexed author, uint256 net, uint256 fee);
    event RefundClaimed(uint256 indexed id, address indexed contributor, uint256 amount);
    event RewardClaimed(uint256 indexed id, address indexed contributor, uint256 amount);
    event FeesWithdrawn(address indexed treasury, uint256 amount);
    event FeeUpdated(uint16 oldFeeBps, uint16 newFeeBps);
    event TreasuryUpdated(address indexed oldTreasury, address indexed newTreasury);

    error NotAuthor(address account);
    error CampaignNotFound(uint256 id);
    error InvalidGoal();
    error InvalidDuration();
    error EmptyMetadata();
    error CampaignInactive(uint256 id);
    error ZeroAmount();
    error AmountTooLarge();
    error NotCampaignAuthor(uint256 id, address account);
    error NothingToClaim(uint256 id, address account);
    error AlreadyClaimed(uint256 id, address account);
    error FeeTooHigh(uint16 feeBps);
    error ZeroAddress();
    error NotTreasury(address account);
    error NoFees();
    error TransferFailed(address to, uint256 amount);

    /// @param admin Fee and treasury administrator
    /// @param registry Author registry
    /// @param rewardToken Reward token
    /// @param initialTreasury Platform treasury
    /// @param initialFeeBps Initial fee in basis points
    constructor(
        address admin,
        IAuthorRegistry registry,
        IRewardToken rewardToken,
        address initialTreasury,
        uint16 initialFeeBps
    ) {
        if (
            admin == address(0) || address(registry) == address(0)
                || address(rewardToken) == address(0) || initialTreasury == address(0)
        ) revert ZeroAddress();
        if (initialFeeBps > MAX_FEE_BPS) revert FeeTooHigh(initialFeeBps);
        _grantRole(DEFAULT_ADMIN_ROLE, admin);
        _grantRole(PAUSER_ROLE, admin);
        REGISTRY = registry;
        REWARD_TOKEN = rewardToken;
        treasury = initialTreasury;
        feeBps = initialFeeBps;
    }

    /// @notice Creates a campaign
    /// @dev Only an active registered author
    /// @param goal Funding goal in wei
    /// @param duration Duration in seconds, at most one year
    /// @param metadataURI Campaign description link or hash
    /// @return id Campaign identifier
    function createCampaign(uint128 goal, uint64 duration, string calldata metadataURI)
        external
        returns (uint256 id)
    {
        if (!REGISTRY.isAuthor(msg.sender)) revert NotAuthor(msg.sender);
        if (goal == 0) revert InvalidGoal();
        if (duration == 0 || duration > MAX_DURATION) revert InvalidDuration();
        if (bytes(metadataURI).length == 0) revert EmptyMetadata();

        id = campaignCount++;
        uint64 deadline = uint64(block.timestamp) + duration;
        _campaigns[id] = Campaign({
            goal: goal,
            pledged: 0,
            author: msg.sender,
            deadline: deadline,
            withdrawn: false,
            createdAt: uint64(block.timestamp)
        });
        _metadata[id] = metadataURI;
        emit CampaignCreated(id, msg.sender, goal, deadline, metadataURI);
    }

    /// @notice Contributes to an active campaign
    /// @param id Campaign identifier
    function contribute(uint256 id) external payable nonReentrant whenNotPaused {
        Campaign storage campaign = _activeCampaign(id);
        if (msg.value == 0) revert ZeroAmount();
        if (msg.value > type(uint128).max) revert AmountTooLarge();

        uint256 newPledged = uint256(campaign.pledged) + msg.value;
        if (newPledged > type(uint128).max) revert AmountTooLarge();
        campaign.pledged = uint128(newPledged);
        _contributions[id][msg.sender] += msg.value;

        emit Contribution(id, msg.sender, msg.value, campaign.pledged);
    }

    /// @notice Withdraws funds to the author after the goal is reached
    /// @dev The fee accrues in pendingFees
    /// @param id Campaign identifier
    function withdraw(uint256 id) external nonReentrant whenNotPaused {
        Campaign storage campaign = _campaigns[id];
        if (id >= campaignCount) revert CampaignNotFound(id);
        if (campaign.author != msg.sender) revert NotCampaignAuthor(id, msg.sender);
        if (stateOf(id) != Status.Successful) revert CampaignInactive(id);

        uint256 amount = campaign.pledged;
        uint256 fee = (amount * feeBps) / BPS_DENOMINATOR;
        uint256 net = amount - fee;

        campaign.withdrawn = true;
        pendingFees += fee;

        (bool ok,) = payable(msg.sender).call{value: net}("");
        if (!ok) revert TransferFailed(msg.sender, net);
        emit FundsWithdrawn(id, msg.sender, net, fee);
    }

    /// @notice Refunds a contribution if the campaign failed
    /// @dev Contribution is zeroed before the call
    /// @param id Campaign identifier
    function claimRefund(uint256 id) external nonReentrant whenNotPaused {
        if (id >= campaignCount) revert CampaignNotFound(id);
        if (stateOf(id) != Status.Failed) revert CampaignInactive(id);
        uint256 amount = _contributions[id][msg.sender];
        if (amount == 0) revert NothingToClaim(id, msg.sender);

        _contributions[id][msg.sender] = 0;
        (bool ok,) = payable(msg.sender).call{value: amount}("");
        if (!ok) revert TransferFailed(msg.sender, amount);
        emit RefundClaimed(id, msg.sender, amount);
    }

    /// @notice Claims reward tokens after a successful campaign
    /// @param id Campaign identifier
    function claimReward(uint256 id) external nonReentrant whenNotPaused {
        if (id >= campaignCount) revert CampaignNotFound(id);
        Status status = stateOf(id);
        if (status != Status.Successful && status != Status.Paid) revert CampaignInactive(id);
        uint256 contribution = _contributions[id][msg.sender];
        if (contribution == 0) revert NothingToClaim(id, msg.sender);
        if (_rewardClaimed[id][msg.sender]) revert AlreadyClaimed(id, msg.sender);

        _rewardClaimed[id][msg.sender] = true;
        uint256 reward = (contribution * REWARD_PER_ETH) / 1 ether;
        REWARD_TOKEN.mint(msg.sender, reward);
        emit RewardClaimed(id, msg.sender, reward);
    }

    /// @notice Withdraws accrued platform fees
    /// @dev Treasury only
    function withdrawFees() external nonReentrant {
        if (msg.sender != treasury) revert NotTreasury(msg.sender);
        uint256 amount = pendingFees;
        if (amount == 0) revert NoFees();
        pendingFees = 0;
        (bool ok,) = payable(treasury).call{value: amount}("");
        if (!ok) revert TransferFailed(treasury, amount);
        emit FeesWithdrawn(treasury, amount);
    }

    /// @notice Updates the platform fee
    /// @param newFeeBps New fee in basis points
    function setFeeBps(uint16 newFeeBps) external onlyRole(DEFAULT_ADMIN_ROLE) {
        if (newFeeBps > MAX_FEE_BPS) revert FeeTooHigh(newFeeBps);
        uint16 old = feeBps;
        feeBps = newFeeBps;
        emit FeeUpdated(old, newFeeBps);
    }

    /// @notice Updates the treasury
    function setTreasury(address newTreasury) external onlyRole(DEFAULT_ADMIN_ROLE) {
        if (newTreasury == address(0)) revert ZeroAddress();
        address old = treasury;
        treasury = newTreasury;
        emit TreasuryUpdated(old, newTreasury);
    }

    /// @notice Pauses contributions, payouts and refunds
    function pause() external onlyRole(PAUSER_ROLE) {
        _pause();
    }

    /// @notice Resumes operations
    function unpause() external onlyRole(PAUSER_ROLE) {
        _unpause();
    }

    /// @notice Returns the campaign state
    function stateOf(uint256 id) public view returns (Status) {
        if (id >= campaignCount) revert CampaignNotFound(id);
        Campaign storage campaign = _campaigns[id];
        if (campaign.withdrawn) return Status.Paid;
        if (campaign.pledged >= campaign.goal) return Status.Successful;
        if (block.timestamp >= campaign.deadline) return Status.Failed;
        return Status.Active;
    }

    /// @notice Returns campaign data
    function getCampaign(uint256 id) external view returns (Campaign memory) {
        if (id >= campaignCount) revert CampaignNotFound(id);
        return _campaigns[id];
    }

    /// @notice Returns the campaign metadata
    function campaignMetadata(uint256 id) external view returns (string memory) {
        if (id >= campaignCount) revert CampaignNotFound(id);
        return _metadata[id];
    }

    /// @notice Paginated campaigns
    /// @param offset First campaign id
    /// @param limit Maximum number of entries
    function getCampaigns(uint256 offset, uint256 limit)
        external
        view
        returns (CampaignView[] memory page)
    {
        uint256 total = campaignCount;
        uint256 end = offset + limit;
        if (end > total) end = total;
        if (offset >= end) return new CampaignView[](0);
        page = new CampaignView[](end - offset);
        for (uint256 i = offset; i < end; i++) {
            Campaign storage campaign = _campaigns[i];
            page[i - offset] = CampaignView({
                id: i,
                author: campaign.author,
                goal: campaign.goal,
                pledged: campaign.pledged,
                deadline: campaign.deadline,
                createdAt: campaign.createdAt,
                withdrawn: campaign.withdrawn,
                status: stateOf(i),
                metadataURI: _metadata[i]
            });
        }
    }

    /// @notice Contribution of an account
    function contributionOf(uint256 id, address account) external view returns (uint256) {
        if (id >= campaignCount) revert CampaignNotFound(id);
        return _contributions[id][account];
    }

    /// @notice Reward preview for an account
    function rewardPreview(uint256 id, address account) external view returns (uint256) {
        if (id >= campaignCount) revert CampaignNotFound(id);
        return (_contributions[id][account] * REWARD_PER_ETH) / 1 ether;
    }

    /// @notice Whether the reward was claimed
    function hasClaimedReward(uint256 id, address account) external view returns (bool) {
        return _rewardClaimed[id][account];
    }

    /// @dev Validates existence and the Active state
    function _activeCampaign(uint256 id) private view returns (Campaign storage campaign) {
        if (id >= campaignCount) revert CampaignNotFound(id);
        campaign = _campaigns[id];
        if (stateOf(id) != Status.Active) revert CampaignInactive(id);
    }
}
