package org.bhargavguntupalli.tradingsandboxapi.services.impl;

import org.bhargavguntupalli.tradingsandboxapi.dto.*;
import org.bhargavguntupalli.tradingsandboxapi.models.*;
import org.bhargavguntupalli.tradingsandboxapi.repositories.HoldingRepository;
import org.bhargavguntupalli.tradingsandboxapi.repositories.PendingOrderRepository;
import org.bhargavguntupalli.tradingsandboxapi.repositories.TradeRepository;
import org.bhargavguntupalli.tradingsandboxapi.repositories.UserRepository;
import org.bhargavguntupalli.tradingsandboxapi.services.DailyPriceService;
import org.bhargavguntupalli.tradingsandboxapi.services.NotificationService;
import org.bhargavguntupalli.tradingsandboxapi.services.PortfolioSnapshotService;
import org.bhargavguntupalli.tradingsandboxapi.services.TradingService;
import org.springframework.context.annotation.Lazy;
import org.springframework.data.domain.Page;
import org.springframework.data.domain.PageRequest;
import org.springframework.security.core.userdetails.UsernameNotFoundException;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import org.slf4j.Logger;
import org.slf4j.LoggerFactory;

import java.math.BigDecimal;
import java.math.RoundingMode;
import java.time.LocalDateTime;
import java.util.ArrayList;
import java.util.List;

@Service
public class TradingServiceImpl implements TradingService {

    private static final Logger logger = LoggerFactory.getLogger(TradingServiceImpl.class);

    private final UserRepository userRepo;
    private final HoldingRepository holdingRepo;
    private final TradeRepository tradeRepo;
    private final PendingOrderRepository pendingOrderRepo;
    private final DailyPriceService dailyPriceService;
    private final NotificationService notificationService;
    private final PortfolioSnapshotService snapshotService;

    public TradingServiceImpl(UserRepository userRepo,
                              HoldingRepository holdingRepo,
                              TradeRepository tradeRepo,
                              PendingOrderRepository pendingOrderRepo,
                              DailyPriceService dailyPriceService,
                              NotificationService notificationService,
                              @Lazy PortfolioSnapshotService snapshotService) {
        this.userRepo = userRepo;
        this.holdingRepo = holdingRepo;
        this.tradeRepo = tradeRepo;
        this.pendingOrderRepo = pendingOrderRepo;
        this.dailyPriceService = dailyPriceService;
        this.notificationService = notificationService;
        this.snapshotService = snapshotService;
    }

    @Override
    @Transactional
    public TradeResultDto executeTrade(String username, TradeRequestDto request) {
        // 1) Check market status
        MarketStatusDto marketStatus = dailyPriceService.fetchMarketStatus();
        if (!marketStatus.isOpen()) {
            throw new IllegalStateException("Market is currently closed. Trading is only available during market hours.");
        }

        // 2) Get current price
        String symbol = request.getSymbol().toUpperCase().trim();
        TradeResponseDto latestTrade = dailyPriceService.getLatestTrade(symbol);
        if (latestTrade == null) {
            throw new IllegalStateException("Unable to fetch current price for " + symbol + ". Please try again.");
        }

        BigDecimal price = BigDecimal.valueOf(latestTrade.getPrice()).setScale(4, RoundingMode.HALF_UP);
        BigDecimal quantity = request.getQuantity();
        BigDecimal totalCost = price.multiply(quantity).setScale(4, RoundingMode.HALF_UP);

        // 3) Get user with pessimistic lock to prevent race conditions
        User user = userRepo.findByUsernameForUpdate(username)
                .orElseThrow(() -> new UsernameNotFoundException(username));

        // 4) Execute based on trade type
        if (request.getType() == TradeType.BUY) {
            executeBuy(user, symbol, quantity, price, totalCost);
        } else {
            executeSell(user, symbol, quantity, price, totalCost);
        }

        // 5) Log the trade
        Trade trade = new Trade();
        trade.setUser(user);
        trade.setSymbol(symbol);
        trade.setType(request.getType());
        trade.setQuantity(quantity);
        trade.setPricePerShare(price);
        trade.setTotalCost(totalCost);
        trade.setExecutedAt(LocalDateTime.now());
        tradeRepo.save(trade);

        // 6) Create notification
        String action = request.getType() == TradeType.BUY ? "Bought" : "Sold";
        notificationService.createNotification(user, NotificationType.TRADE_EXECUTED,
                action + " " + symbol,
                action + " " + quantity.setScale(2, RoundingMode.HALF_UP) + " shares of " + symbol
                        + " at $" + price.setScale(2, RoundingMode.HALF_UP),
                trade.getId(), "TRADE");

        // 7) Take portfolio snapshot
        try {
            snapshotService.takeSnapshot(username);
        } catch (Exception e) {
            logger.warn("Failed to take portfolio snapshot: " + e.getMessage());
        }

        // 8) Build response
        TradeResultDto result = new TradeResultDto();
        result.setTradeId(trade.getId());
        result.setSymbol(symbol);
        result.setType(request.getType().name());
        result.setQuantity(quantity);
        result.setPricePerShare(price);
        result.setTotalCost(totalCost);
        result.setRemainingCashBalance(user.getCashBalance());
        result.setExecutedAt(trade.getExecutedAt());
        result.setQueued(false);
        return result;
    }

    private void executeBuy(User user, String symbol, BigDecimal quantity,
                            BigDecimal price, BigDecimal totalCost) {
        if (user.getCashBalance().compareTo(totalCost) < 0) {
            throw new IllegalArgumentException("Insufficient funds. Required: $"
                    + totalCost.setScale(2, RoundingMode.HALF_UP)
                    + ", Available: $" + user.getCashBalance().setScale(2, RoundingMode.HALF_UP));
        }

        user.setCashBalance(user.getCashBalance().subtract(totalCost));
        userRepo.save(user);

        Holding holding = holdingRepo.findByUserAndSymbol(user, symbol).orElse(null);
        if (holding != null) {
            BigDecimal oldTotal = holding.getQuantity().multiply(holding.getAverageCost());
            BigDecimal newTotal = quantity.multiply(price);
            BigDecimal combinedQty = holding.getQuantity().add(quantity);
            BigDecimal newAvgCost = oldTotal.add(newTotal)
                    .divide(combinedQty, 4, RoundingMode.HALF_UP);
            holding.setQuantity(combinedQty);
            holding.setAverageCost(newAvgCost);
        } else {
            holding = new Holding();
            holding.setUser(user);
            holding.setSymbol(symbol);
            holding.setQuantity(quantity);
            holding.setAverageCost(price);
        }
        holdingRepo.save(holding);
    }

    private void executeSell(User user, String symbol, BigDecimal quantity,
                             BigDecimal price, BigDecimal totalCost) {
        Holding holding = holdingRepo.findByUserAndSymbol(user, symbol)
                .orElseThrow(() -> new IllegalArgumentException("You don't own any shares of " + symbol));

        if (holding.getQuantity().compareTo(quantity) < 0) {
            throw new IllegalArgumentException("Insufficient shares. You own "
                    + holding.getQuantity().setScale(2, RoundingMode.HALF_UP)
                    + " shares of " + symbol);
        }

        user.setCashBalance(user.getCashBalance().add(totalCost));
        userRepo.save(user);

        BigDecimal remaining = holding.getQuantity().subtract(quantity);
        if (remaining.compareTo(BigDecimal.ZERO) == 0) {
            holdingRepo.delete(holding);
        } else {
            holding.setQuantity(remaining);
            holdingRepo.save(holding);
        }
    }

    @Override
    @Transactional(readOnly = true)
    public PortfolioDto getPortfolio(String username) {
        User user = userRepo.findByUsername(username)
                .orElseThrow(() -> new UsernameNotFoundException(username));

        List<Holding> holdings = holdingRepo.findByUser(user);
        BigDecimal holdingsValue = BigDecimal.ZERO;
        BigDecimal totalCostBasis = BigDecimal.ZERO;
        List<HoldingDto> holdingDtos = new ArrayList<>();

        for (Holding h : holdings) {
            HoldingDto dto = new HoldingDto();
            dto.setSymbol(h.getSymbol());
            dto.setQuantity(h.getQuantity());
            dto.setAverageCost(h.getAverageCost());

            BigDecimal currentPrice;
            TradeResponseDto trade = dailyPriceService.getLatestTrade(h.getSymbol());
            if (trade != null) {
                currentPrice = BigDecimal.valueOf(trade.getPrice()).setScale(4, RoundingMode.HALF_UP);
            } else {
                currentPrice = h.getAverageCost();
            }

            dto.setCurrentPrice(currentPrice);
            BigDecimal marketValue = h.getQuantity().multiply(currentPrice).setScale(4, RoundingMode.HALF_UP);
            dto.setMarketValue(marketValue);

            BigDecimal costBasis = h.getQuantity().multiply(h.getAverageCost()).setScale(4, RoundingMode.HALF_UP);
            BigDecimal gainLoss = marketValue.subtract(costBasis);
            dto.setTotalGainLoss(gainLoss);

            BigDecimal gainLossPercent = costBasis.compareTo(BigDecimal.ZERO) != 0
                    ? gainLoss.divide(costBasis, 4, RoundingMode.HALF_UP).multiply(BigDecimal.valueOf(100))
                    : BigDecimal.ZERO;
            dto.setTotalGainLossPercent(gainLossPercent);

            holdingsValue = holdingsValue.add(marketValue);
            totalCostBasis = totalCostBasis.add(costBasis);
            holdingDtos.add(dto);
        }

        PortfolioDto portfolio = new PortfolioDto();
        portfolio.setCashBalance(user.getCashBalance());
        portfolio.setHoldingsValue(holdingsValue);
        portfolio.setTotalPortfolioValue(user.getCashBalance().add(holdingsValue));
        portfolio.setTotalGainLoss(holdingsValue.subtract(totalCostBasis));
        portfolio.setHoldings(holdingDtos);
        return portfolio;
    }

    @Override
    @Transactional(readOnly = true)
    public List<TradeHistoryDto> getTradeHistory(String username) {
        User user = userRepo.findByUsername(username)
                .orElseThrow(() -> new UsernameNotFoundException(username));

        return tradeRepo.findByUserOrderByExecutedAtDesc(user).stream()
                .map(this::toTradeHistoryDto)
                .toList();
    }

    @Override
    @Transactional(readOnly = true)
    public Page<TradeHistoryDto> getTradeHistory(String username, int page, int size) {
        User user = userRepo.findByUsername(username)
                .orElseThrow(() -> new UsernameNotFoundException(username));

        return tradeRepo.findByUserOrderByExecutedAtDesc(user, PageRequest.of(page, size))
                .map(this::toTradeHistoryDto);
    }

    // ─── Queued Orders ─────────────────────────────────────────────────────────

    @Override
    @Transactional
    public PendingOrderDto queueOrder(String username, TradeRequestDto request) {
        String symbol = request.getSymbol().toUpperCase().trim();
        BigDecimal quantity = request.getQuantity();

        User user = userRepo.findByUsernameForUpdate(username)
                .orElseThrow(() -> new UsernameNotFoundException(username));

        PendingOrder order = new PendingOrder();
        order.setUser(user);
        order.setSymbol(symbol);
        order.setType(request.getType());
        order.setQuantity(quantity);
        order.setStatus(OrderStatus.PENDING);
        order.setCreatedAt(LocalDateTime.now());

        if (request.getType() == TradeType.BUY) {
            // Reserve funds upfront using estimated price
            TradeResponseDto latestTrade = dailyPriceService.getLatestTrade(symbol);
            BigDecimal estimatedPrice;
            if (latestTrade != null) {
                estimatedPrice = BigDecimal.valueOf(latestTrade.getPrice()).setScale(4, RoundingMode.HALF_UP);
            } else {
                throw new IllegalStateException("Unable to fetch price for " + symbol + " to estimate order cost.");
            }

            BigDecimal reservedAmount = estimatedPrice.multiply(quantity).setScale(4, RoundingMode.HALF_UP);
            if (user.getCashBalance().compareTo(reservedAmount) < 0) {
                throw new IllegalArgumentException("Insufficient funds. Estimated cost: $"
                        + reservedAmount.setScale(2, RoundingMode.HALF_UP)
                        + ", Available: $" + user.getCashBalance().setScale(2, RoundingMode.HALF_UP));
            }

            user.setCashBalance(user.getCashBalance().subtract(reservedAmount));
            userRepo.save(user);
            order.setReservedAmount(reservedAmount);
        } else {
            // Validate holding exists
            Holding holding = holdingRepo.findByUserAndSymbol(user, symbol)
                    .orElseThrow(() -> new IllegalArgumentException("You don't own any shares of " + symbol));
            if (holding.getQuantity().compareTo(quantity) < 0) {
                throw new IllegalArgumentException("Insufficient shares. You own "
                        + holding.getQuantity().setScale(2, RoundingMode.HALF_UP) + " shares of " + symbol);
            }
            order.setReservedAmount(BigDecimal.ZERO);
        }

        pendingOrderRepo.save(order);

        notificationService.createNotification(user, NotificationType.ORDER_QUEUED,
                "Order Queued: " + symbol,
                (request.getType() == TradeType.BUY ? "Buy" : "Sell") + " " +
                        quantity.setScale(2, RoundingMode.HALF_UP) + " shares of " + symbol +
                        " queued for next market open.",
                order.getId(), "PENDING_ORDER");

        return toPendingOrderDto(order);
    }

    @Override
    @Transactional(readOnly = true)
    public List<PendingOrderDto> getPendingOrders(String username) {
        User user = userRepo.findByUsername(username)
                .orElseThrow(() -> new UsernameNotFoundException(username));
        return pendingOrderRepo.findByUserAndStatusOrderByCreatedAtDesc(user, OrderStatus.PENDING)
                .stream().map(this::toPendingOrderDto).toList();
    }

    @Override
    @Transactional
    public void cancelPendingOrder(String username, Long orderId) {
        PendingOrder order = pendingOrderRepo.findById(orderId)
                .orElseThrow(() -> new IllegalArgumentException("Order not found"));

        if (!order.getUser().getUsername().equals(username)) {
            throw new IllegalArgumentException("Order not found");
        }

        if (order.getStatus() != OrderStatus.PENDING) {
            throw new IllegalStateException("Only pending orders can be cancelled");
        }

        order.setStatus(OrderStatus.CANCELLED);
        order.setCancelReason("Cancelled by user");
        pendingOrderRepo.save(order);

        // Refund reserved amount for BUY orders
        if (order.getType() == TradeType.BUY && order.getReservedAmount() != null
                && order.getReservedAmount().compareTo(BigDecimal.ZERO) > 0) {
            User user = userRepo.findByUsernameForUpdate(username)
                    .orElseThrow(() -> new UsernameNotFoundException(username));
            user.setCashBalance(user.getCashBalance().add(order.getReservedAmount()));
            userRepo.save(user);
        }

        notificationService.createNotification(order.getUser(), NotificationType.ORDER_CANCELLED,
                "Order Cancelled: " + order.getSymbol(),
                "Your " + (order.getType() == TradeType.BUY ? "buy" : "sell") + " order for " +
                        order.getQuantity().setScale(2, RoundingMode.HALF_UP) + " shares of " +
                        order.getSymbol() + " has been cancelled.",
                order.getId(), "PENDING_ORDER");
    }

    @Override
    @Transactional
    public void executeQueuedOrders() {
        List<PendingOrder> pendingOrders = pendingOrderRepo.findByStatus(OrderStatus.PENDING);
        for (PendingOrder order : pendingOrders) {
            try {
                executeQueuedOrder(order);
            } catch (Exception e) {
                logger.warn("Failed to execute queued order " + order.getId() + ": " + e.getMessage());
                order.setStatus(OrderStatus.FAILED);
                order.setCancelReason(e.getMessage());
                pendingOrderRepo.save(order);

                // Refund reserved amount for failed BUY orders
                if (order.getType() == TradeType.BUY && order.getReservedAmount() != null
                        && order.getReservedAmount().compareTo(BigDecimal.ZERO) > 0) {
                    User user = userRepo.findByUsernameForUpdate(order.getUser().getUsername())
                            .orElse(null);
                    if (user != null) {
                        user.setCashBalance(user.getCashBalance().add(order.getReservedAmount()));
                        userRepo.save(user);
                    }
                }

                notificationService.createNotification(order.getUser(), NotificationType.ORDER_FAILED,
                        "Order Failed: " + order.getSymbol(),
                        "Your order for " + order.getQuantity().setScale(2, RoundingMode.HALF_UP) +
                                " shares of " + order.getSymbol() + " failed: " + e.getMessage(),
                        order.getId(), "PENDING_ORDER");
            }
        }
    }

    private void executeQueuedOrder(PendingOrder order) {
        String symbol = order.getSymbol();
        TradeResponseDto latestTrade = dailyPriceService.getLatestTrade(symbol);
        if (latestTrade == null) {
            throw new IllegalStateException("Unable to fetch current price for " + symbol);
        }

        BigDecimal actualPrice = BigDecimal.valueOf(latestTrade.getPrice()).setScale(4, RoundingMode.HALF_UP);
        BigDecimal quantity = order.getQuantity();
        BigDecimal actualCost = actualPrice.multiply(quantity).setScale(4, RoundingMode.HALF_UP);

        User user = userRepo.findByUsernameForUpdate(order.getUser().getUsername())
                .orElseThrow(() -> new UsernameNotFoundException(order.getUser().getUsername()));

        if (order.getType() == TradeType.BUY) {
            // Refund reserved amount, then charge actual
            BigDecimal reserved = order.getReservedAmount() != null ? order.getReservedAmount() : BigDecimal.ZERO;
            user.setCashBalance(user.getCashBalance().add(reserved));

            if (user.getCashBalance().compareTo(actualCost) < 0) {
                throw new IllegalArgumentException("Insufficient funds at market open");
            }

            user.setCashBalance(user.getCashBalance().subtract(actualCost));
            userRepo.save(user);

            // Create holding
            Holding holding = holdingRepo.findByUserAndSymbol(user, symbol).orElse(null);
            if (holding != null) {
                BigDecimal oldTotal = holding.getQuantity().multiply(holding.getAverageCost());
                BigDecimal newTotal = quantity.multiply(actualPrice);
                BigDecimal combinedQty = holding.getQuantity().add(quantity);
                BigDecimal newAvgCost = oldTotal.add(newTotal).divide(combinedQty, 4, RoundingMode.HALF_UP);
                holding.setQuantity(combinedQty);
                holding.setAverageCost(newAvgCost);
            } else {
                holding = new Holding();
                holding.setUser(user);
                holding.setSymbol(symbol);
                holding.setQuantity(quantity);
                holding.setAverageCost(actualPrice);
            }
            holdingRepo.save(holding);
        } else {
            Holding holding = holdingRepo.findByUserAndSymbol(user, symbol)
                    .orElseThrow(() -> new IllegalArgumentException("No shares of " + symbol + " to sell"));

            if (holding.getQuantity().compareTo(quantity) < 0) {
                throw new IllegalArgumentException("Insufficient shares at market open");
            }

            user.setCashBalance(user.getCashBalance().add(actualCost));
            userRepo.save(user);

            BigDecimal remaining = holding.getQuantity().subtract(quantity);
            if (remaining.compareTo(BigDecimal.ZERO) == 0) {
                holdingRepo.delete(holding);
            } else {
                holding.setQuantity(remaining);
                holdingRepo.save(holding);
            }
        }

        // Log the trade
        Trade trade = new Trade();
        trade.setUser(user);
        trade.setSymbol(symbol);
        trade.setType(order.getType());
        trade.setQuantity(quantity);
        trade.setPricePerShare(actualPrice);
        trade.setTotalCost(actualCost);
        trade.setExecutedAt(LocalDateTime.now());
        tradeRepo.save(trade);

        // Update order status
        order.setStatus(OrderStatus.EXECUTED);
        order.setExecutedAt(LocalDateTime.now());
        order.setExecutedPrice(actualPrice);
        pendingOrderRepo.save(order);

        notificationService.createNotification(user, NotificationType.ORDER_EXECUTED,
                "Order Executed: " + symbol,
                (order.getType() == TradeType.BUY ? "Bought" : "Sold") + " " +
                        quantity.setScale(2, RoundingMode.HALF_UP) + " shares of " + symbol +
                        " at $" + actualPrice.setScale(2, RoundingMode.HALF_UP),
                trade.getId(), "TRADE");

        try {
            snapshotService.takeSnapshot(user.getUsername());
        } catch (Exception e) {
            logger.warn("Failed to take portfolio snapshot: " + e.getMessage());
        }
    }

    private TradeHistoryDto toTradeHistoryDto(Trade t) {
        TradeHistoryDto dto = new TradeHistoryDto();
        dto.setId(t.getId());
        dto.setSymbol(t.getSymbol());
        dto.setType(t.getType().name());
        dto.setQuantity(t.getQuantity());
        dto.setPricePerShare(t.getPricePerShare());
        dto.setTotalCost(t.getTotalCost());
        dto.setExecutedAt(t.getExecutedAt());
        return dto;
    }

    private PendingOrderDto toPendingOrderDto(PendingOrder o) {
        PendingOrderDto dto = new PendingOrderDto();
        dto.setId(o.getId());
        dto.setSymbol(o.getSymbol());
        dto.setType(o.getType().name());
        dto.setQuantity(o.getQuantity());
        dto.setStatus(o.getStatus().name());
        dto.setReservedAmount(o.getReservedAmount());
        dto.setCreatedAt(o.getCreatedAt());
        dto.setExecutedAt(o.getExecutedAt());
        dto.setExecutedPrice(o.getExecutedPrice());
        dto.setCancelReason(o.getCancelReason());
        return dto;
    }
}
