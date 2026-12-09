package org.bhargavguntupalli.tradingsandboxapi.controllers;

import jakarta.validation.Valid;
import org.bhargavguntupalli.tradingsandboxapi.dto.*;
import org.bhargavguntupalli.tradingsandboxapi.services.DailyPriceService;
import org.bhargavguntupalli.tradingsandboxapi.services.PortfolioSnapshotService;
import org.bhargavguntupalli.tradingsandboxapi.services.TradingService;
import org.springframework.data.domain.Page;
import org.springframework.http.ResponseEntity;
import org.springframework.security.core.Authentication;
import org.springframework.web.bind.annotation.*;

import java.util.List;

@RestController
@RequestMapping("/api/trade")
public class TradeController {

    private final TradingService tradingService;
    private final DailyPriceService dailyPriceService;
    private final PortfolioSnapshotService snapshotService;

    public TradeController(TradingService tradingService, DailyPriceService dailyPriceService,
                           PortfolioSnapshotService snapshotService) {
        this.tradingService = tradingService;
        this.dailyPriceService = dailyPriceService;
        this.snapshotService = snapshotService;
    }

    @PostMapping("/execute")
    public ResponseEntity<TradeResultDto> executeTrade(
            Authentication auth,
            @Valid @RequestBody TradeRequestDto request) {
        try {
            return ResponseEntity.ok(tradingService.executeTrade(auth.getName(), request));
        } catch (IllegalStateException e) {
            // Market is closed — auto-queue the order
            if (e.getMessage() != null && e.getMessage().contains("Market is currently closed")) {
                PendingOrderDto queued = tradingService.queueOrder(auth.getName(), request);
                TradeResultDto result = new TradeResultDto();
                result.setSymbol(queued.getSymbol());
                result.setType(queued.getType());
                result.setQuantity(queued.getQuantity());
                result.setQueued(true);
                return ResponseEntity.ok(result);
            }
            throw e;
        }
    }

    @GetMapping("/portfolio")
    public ResponseEntity<PortfolioDto> getPortfolio(Authentication auth) {
        return ResponseEntity.ok(tradingService.getPortfolio(auth.getName()));
    }

    @GetMapping("/history")
    public ResponseEntity<?> getTradeHistory(
            Authentication auth,
            @RequestParam(required = false) Integer page,
            @RequestParam(required = false) Integer size) {
        if (page != null && size != null) {
            Page<TradeHistoryDto> pagedHistory = tradingService.getTradeHistory(auth.getName(), page, size);
            return ResponseEntity.ok(pagedHistory);
        }
        return ResponseEntity.ok(tradingService.getTradeHistory(auth.getName()));
    }

    @GetMapping("/pending-orders")
    public ResponseEntity<List<PendingOrderDto>> getPendingOrders(Authentication auth) {
        return ResponseEntity.ok(tradingService.getPendingOrders(auth.getName()));
    }

    @DeleteMapping("/pending-orders/{id}")
    public ResponseEntity<Void> cancelPendingOrder(Authentication auth, @PathVariable Long id) {
        tradingService.cancelPendingOrder(auth.getName(), id);
        return ResponseEntity.ok().build();
    }

    @GetMapping("/portfolio/history")
    public ResponseEntity<List<PortfolioSnapshotDto>> getPortfolioHistory(
            Authentication auth,
            @RequestParam(defaultValue = "30") int days) {
        return ResponseEntity.ok(snapshotService.getHistory(auth.getName(), days));
    }
}
