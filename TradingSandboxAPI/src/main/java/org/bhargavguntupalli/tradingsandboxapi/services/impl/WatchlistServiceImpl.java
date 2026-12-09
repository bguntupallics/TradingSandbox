package org.bhargavguntupalli.tradingsandboxapi.services.impl;

import org.bhargavguntupalli.tradingsandboxapi.dto.TradeResponseDto;
import org.bhargavguntupalli.tradingsandboxapi.dto.WatchlistItemDto;
import org.bhargavguntupalli.tradingsandboxapi.models.User;
import org.bhargavguntupalli.tradingsandboxapi.models.WatchlistItem;
import org.bhargavguntupalli.tradingsandboxapi.repositories.UserRepository;
import org.bhargavguntupalli.tradingsandboxapi.repositories.WatchlistRepository;
import org.bhargavguntupalli.tradingsandboxapi.services.DailyPriceService;
import org.bhargavguntupalli.tradingsandboxapi.services.WatchlistService;
import org.springframework.security.core.userdetails.UsernameNotFoundException;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import java.math.BigDecimal;
import java.math.RoundingMode;
import java.time.LocalDateTime;
import java.util.List;

@Service
public class WatchlistServiceImpl implements WatchlistService {

    private final WatchlistRepository watchlistRepo;
    private final UserRepository userRepo;
    private final DailyPriceService dailyPriceService;

    public WatchlistServiceImpl(WatchlistRepository watchlistRepo, UserRepository userRepo,
                                DailyPriceService dailyPriceService) {
        this.watchlistRepo = watchlistRepo;
        this.userRepo = userRepo;
        this.dailyPriceService = dailyPriceService;
    }

    @Override
    @Transactional(readOnly = true)
    public List<WatchlistItemDto> getWatchlist(String username) {
        User user = userRepo.findByUsername(username)
                .orElseThrow(() -> new UsernameNotFoundException(username));
        return watchlistRepo.findByUserOrderByAddedAtDesc(user).stream()
                .map(this::toDto)
                .toList();
    }

    @Override
    @Transactional
    public WatchlistItemDto addToWatchlist(String username, String symbol) {
        User user = userRepo.findByUsername(username)
                .orElseThrow(() -> new UsernameNotFoundException(username));
        symbol = symbol.toUpperCase().trim();

        if (watchlistRepo.existsByUserAndSymbol(user, symbol)) {
            throw new IllegalArgumentException("Stock already in watchlist");
        }

        WatchlistItem item = new WatchlistItem();
        item.setUser(user);
        item.setSymbol(symbol);
        item.setAddedAt(LocalDateTime.now());
        watchlistRepo.save(item);

        return toDto(item);
    }

    @Override
    @Transactional
    public void removeFromWatchlist(String username, String symbol) {
        User user = userRepo.findByUsername(username)
                .orElseThrow(() -> new UsernameNotFoundException(username));
        symbol = symbol.toUpperCase().trim();
        watchlistRepo.deleteByUserAndSymbol(user, symbol);
    }

    @Override
    @Transactional(readOnly = true)
    public boolean isWatching(String username, String symbol) {
        User user = userRepo.findByUsername(username)
                .orElseThrow(() -> new UsernameNotFoundException(username));
        return watchlistRepo.existsByUserAndSymbol(user, symbol.toUpperCase().trim());
    }

    private WatchlistItemDto toDto(WatchlistItem item) {
        WatchlistItemDto dto = new WatchlistItemDto();
        dto.setId(item.getId());
        dto.setSymbol(item.getSymbol());
        dto.setAddedAt(item.getAddedAt());

        try {
            TradeResponseDto trade = dailyPriceService.getLatestTrade(item.getSymbol());
            if (trade != null) {
                dto.setCurrentPrice(BigDecimal.valueOf(trade.getPrice()).setScale(4, RoundingMode.HALF_UP));
            }
        } catch (Exception ignored) {
        }

        return dto;
    }
}
