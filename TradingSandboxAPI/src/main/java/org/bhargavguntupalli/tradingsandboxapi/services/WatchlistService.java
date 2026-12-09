package org.bhargavguntupalli.tradingsandboxapi.services;

import org.bhargavguntupalli.tradingsandboxapi.dto.WatchlistItemDto;

import java.util.List;

public interface WatchlistService {
    List<WatchlistItemDto> getWatchlist(String username);
    WatchlistItemDto addToWatchlist(String username, String symbol);
    void removeFromWatchlist(String username, String symbol);
    boolean isWatching(String username, String symbol);
}
