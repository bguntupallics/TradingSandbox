package org.bhargavguntupalli.tradingsandboxapi.controllers;

import org.bhargavguntupalli.tradingsandboxapi.dto.WatchlistItemDto;
import org.bhargavguntupalli.tradingsandboxapi.services.WatchlistService;
import org.springframework.http.ResponseEntity;
import org.springframework.security.core.Authentication;
import org.springframework.web.bind.annotation.*;

import java.util.List;
import java.util.Map;

@RestController
@RequestMapping("/api/watchlist")
public class WatchlistController {

    private final WatchlistService watchlistService;

    public WatchlistController(WatchlistService watchlistService) {
        this.watchlistService = watchlistService;
    }

    @GetMapping
    public ResponseEntity<List<WatchlistItemDto>> getWatchlist(Authentication auth) {
        return ResponseEntity.ok(watchlistService.getWatchlist(auth.getName()));
    }

    @PostMapping("/{symbol}")
    public ResponseEntity<WatchlistItemDto> addToWatchlist(Authentication auth, @PathVariable String symbol) {
        return ResponseEntity.ok(watchlistService.addToWatchlist(auth.getName(), symbol));
    }

    @DeleteMapping("/{symbol}")
    public ResponseEntity<Void> removeFromWatchlist(Authentication auth, @PathVariable String symbol) {
        watchlistService.removeFromWatchlist(auth.getName(), symbol);
        return ResponseEntity.ok().build();
    }

    @GetMapping("/{symbol}/status")
    public ResponseEntity<Map<String, Boolean>> isWatching(Authentication auth, @PathVariable String symbol) {
        boolean watching = watchlistService.isWatching(auth.getName(), symbol);
        return ResponseEntity.ok(Map.of("watching", watching));
    }
}
