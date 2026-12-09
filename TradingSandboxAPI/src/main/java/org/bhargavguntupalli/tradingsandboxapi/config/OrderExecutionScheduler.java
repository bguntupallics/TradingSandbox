package org.bhargavguntupalli.tradingsandboxapi.config;

import org.bhargavguntupalli.tradingsandboxapi.services.DailyPriceService;
import org.bhargavguntupalli.tradingsandboxapi.services.TradingService;
import org.springframework.scheduling.annotation.Scheduled;
import org.springframework.stereotype.Component;

import java.util.concurrent.atomic.AtomicBoolean;
import java.util.logging.Logger;

@Component
public class OrderExecutionScheduler {

    private static final Logger log = Logger.getLogger(OrderExecutionScheduler.class.getName());

    private final TradingService tradingService;
    private final DailyPriceService dailyPriceService;
    private final AtomicBoolean wasOpen = new AtomicBoolean(false);

    public OrderExecutionScheduler(TradingService tradingService, DailyPriceService dailyPriceService) {
        this.tradingService = tradingService;
        this.dailyPriceService = dailyPriceService;
    }

    @Scheduled(fixedRate = 1000) // Every 1 second
    public void checkAndExecuteOrders() {
        try {
            var marketStatus = dailyPriceService.fetchMarketStatus();
            if (marketStatus.isOpen()) {
                boolean justOpened = wasOpen.compareAndSet(false, true);
                if (justOpened) {
                    log.info("Market just opened — executing all queued orders");
                }
                tradingService.executeQueuedOrders();
            } else {
                wasOpen.set(false);
            }
        } catch (Exception e) {
            log.warning("Error in order execution scheduler: " + e.getMessage());
        }
    }
}
