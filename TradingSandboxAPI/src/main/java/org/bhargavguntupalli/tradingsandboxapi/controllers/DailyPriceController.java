package org.bhargavguntupalli.tradingsandboxapi.controllers;

import org.bhargavguntupalli.tradingsandboxapi.dto.*;
import org.bhargavguntupalli.tradingsandboxapi.services.DailyPriceService;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.*;

import java.time.LocalDate;
import java.util.List;
import java.util.regex.Pattern;

@RestController
@RequestMapping("/api/prices")
public class DailyPriceController {

    private static final Pattern SYMBOL_PATTERN = Pattern.compile("^[A-Z]{1,5}$");

    private final DailyPriceService svc;
    public DailyPriceController(DailyPriceService svc) {
        this.svc = svc;
    }

    private void validateSymbolFormat(String symbol) {
        if (symbol == null || !SYMBOL_PATTERN.matcher(symbol).matches()) {
            throw new IllegalArgumentException("Invalid stock symbol: must be 1-5 uppercase letters");
        }
    }

    @GetMapping("/{symbol}/{date}")
    public ResponseEntity<DailyPriceDto> getOne(@PathVariable String symbol, @PathVariable LocalDate date) {
        validateSymbolFormat(symbol);
        DailyPriceDto found = svc.findOne(symbol, date);
        return found != null ? ResponseEntity.ok(found) : ResponseEntity.notFound().build();
    }

    @GetMapping("/{symbol}/last-week")
    public ResponseEntity<List<DailyPriceDto>> lastWeek(@PathVariable String symbol) {
        validateSymbolFormat(symbol);
        LocalDate end   = LocalDate.now();
        LocalDate start = end.minusWeeks(1);
        return ResponseEntity.ok(svc.findRange(symbol, start, end));
    }

    @GetMapping("/{symbol}/last-month")
    public ResponseEntity<List<DailyPriceDto>> lastMonth(@PathVariable String symbol) {
        validateSymbolFormat(symbol);
        LocalDate end   = LocalDate.now();
        LocalDate start = end.minusMonths(1);
        return ResponseEntity.ok(svc.findRange(symbol, start, end));
    }

    @GetMapping("/{symbol}/last-year")
    public ResponseEntity<List<DailyPriceDto>> lastYear(@PathVariable String symbol) {
        validateSymbolFormat(symbol);
        LocalDate end   = LocalDate.now();
        LocalDate start = end.minusYears(1);
        return ResponseEntity.ok(svc.findRange(symbol, start, end));
    }

    @GetMapping("/{symbol}/latest-trade")
    public ResponseEntity<TradeResponseDto> latestTrade(@PathVariable String symbol) {
        validateSymbolFormat(symbol);
        TradeResponseDto trade = svc.getLatestTrade(symbol);
        if (trade == null) {
            return ResponseEntity.status(503).build(); // Service temporarily unavailable
        }
        return ResponseEntity.ok(trade);
    }

    @GetMapping("/market-status")
    public ResponseEntity<MarketStatusDto> getMarketStatus() {
        MarketStatusDto dto = svc.fetchMarketStatus();
        return ResponseEntity.ok(dto);
    }

    @GetMapping("/{symbol}/period/{period}")
    public ResponseEntity<List<PriceDataDto>> getByPeriod(
            @PathVariable String symbol,
            @PathVariable String period
    ) {
        validateSymbolFormat(symbol);
        TimePeriod timePeriod = TimePeriod.fromLabel(period);
        if (timePeriod == null) {
            return ResponseEntity.badRequest().build();
        }
        return ResponseEntity.ok(svc.findByPeriod(symbol, timePeriod));
    }

    @GetMapping("/search/{query}")
    public ResponseEntity<StockSearchResultDto> searchStocks(
            @PathVariable String query,
            @RequestParam(defaultValue = "10") int limit
    ) {
        return ResponseEntity.ok(svc.searchStocks(query, limit));
    }

    @GetMapping("/validate/{symbol}")
    public ResponseEntity<StockValidationDto> validateSymbol(@PathVariable String symbol) {
        validateSymbolFormat(symbol);
        StockValidationDto result = svc.validateSymbol(symbol);
        if (!result.isValid()) {
            return ResponseEntity.status(404).body(result);
        }
        return ResponseEntity.ok(result);
    }

    @GetMapping("/company-info/{symbol}")
    public ResponseEntity<CompanyInfoDto> getCompanyInfo(@PathVariable String symbol) {
        validateSymbolFormat(symbol);
        return ResponseEntity.ok(svc.getCompanyInfo(symbol));
    }
}
