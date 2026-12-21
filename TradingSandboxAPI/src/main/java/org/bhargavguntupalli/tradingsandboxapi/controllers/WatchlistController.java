package org.bhargavguntupalli.tradingsandboxapi.controllers;

import org.bhargavguntupalli.tradingsandboxapi.dto.WatchlistItemDto;
import org.bhargavguntupalli.tradingsandboxapi.services.WatchlistService;
import org.springframework.http.ResponseEntity;
import org.springframework.security.core.Authentication;
import org.springframework.web.bind.annotation.*;

import java.util.List;
import java.util.Map;
import java.util.regex.Pattern;

@RestController
@RequestMapping("/api/watchlist")
public class WatchlistController {

    private static final Pattern SYMBOL_PATTERN = Pattern.compile("^[A-Z]{1,5}$");

    private final WatchlistService watchlistService;

    public WatchlistController(WatchlistService watchlistService) {
        this.watchlistService = watchlistService;
    }

    private void validateSymbolFormat(String symbol) {
        if (symbol == null || !SYMBOL_PATTERN.matcher(symbol).matches()) {
            throw new IllegalArgumentException("Invalid stock symbol: must be 1-5 uppercase letters");
        }
    }

    @GetMapping
    public ResponseEntity<List<WatchlistItemDto>> getWatchlist(Authentication auth) {
        return ResponseEntity.ok(watchlistService.getWatchlist(auth.getName()));
    }

    @PostMapping("/{symbol}")
    public ResponseEntity<WatchlistItemDto> addToWatchlist(Authentication auth, @PathVariable String symbol) {
        validateSymbolFormat(symbol);
        return ResponseEntity.ok(watchlistService.addToWatchlist(auth.getName(), symbol));
    }

    @DeleteMapping("/{symbol}")
    public ResponseEntity<Void> removeFromWatchlist(Authentication auth, @PathVariable String symbol) {
        validateSymbolFormat(symbol);
        watchlistService.removeFromWatchlist(auth.getName(), symbol);
        return ResponseEntity.ok().build();
    }

    @GetMapping("/{symbol}/status")
    public ResponseEntity<Map<String, Boolean>> isWatching(Authentication auth, @PathVariable String symbol) {
        validateSymbolFormat(symbol);
        boolean watching = watchlistService.isWatching(auth.getName(), symbol);
        return ResponseEntity.ok(Map.of("watching", watching));
    }
}
