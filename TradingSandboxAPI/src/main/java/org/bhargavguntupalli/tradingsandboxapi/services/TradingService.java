package org.bhargavguntupalli.tradingsandboxapi.services;

import org.bhargavguntupalli.tradingsandboxapi.dto.*;
import org.bhargavguntupalli.tradingsandboxapi.models.PendingOrder;
import org.springframework.data.domain.Page;

import java.util.List;

public interface TradingService {
    TradeResultDto executeTrade(String username, TradeRequestDto request);
    PortfolioDto getPortfolio(String username);
    List<TradeHistoryDto> getTradeHistory(String username);
    Page<TradeHistoryDto> getTradeHistory(String username, int page, int size);

    // Queued orders
    PendingOrderDto queueOrder(String username, TradeRequestDto request);
    List<PendingOrderDto> getPendingOrders(String username);
    void cancelPendingOrder(String username, Long orderId);
    void executeQueuedOrders();
}
