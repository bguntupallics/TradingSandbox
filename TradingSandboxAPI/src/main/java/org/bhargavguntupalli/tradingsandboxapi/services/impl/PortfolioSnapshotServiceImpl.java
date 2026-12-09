package org.bhargavguntupalli.tradingsandboxapi.services.impl;

import org.bhargavguntupalli.tradingsandboxapi.dto.PortfolioDto;
import org.bhargavguntupalli.tradingsandboxapi.dto.PortfolioSnapshotDto;
import org.bhargavguntupalli.tradingsandboxapi.models.PortfolioSnapshot;
import org.bhargavguntupalli.tradingsandboxapi.models.User;
import org.bhargavguntupalli.tradingsandboxapi.repositories.PortfolioSnapshotRepository;
import org.bhargavguntupalli.tradingsandboxapi.repositories.UserRepository;
import org.bhargavguntupalli.tradingsandboxapi.services.PortfolioSnapshotService;
import org.bhargavguntupalli.tradingsandboxapi.services.TradingService;
import org.springframework.context.annotation.Lazy;
import org.springframework.security.core.userdetails.UsernameNotFoundException;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import java.time.LocalDate;
import java.util.List;

@Service
public class PortfolioSnapshotServiceImpl implements PortfolioSnapshotService {

    private final PortfolioSnapshotRepository snapshotRepo;
    private final UserRepository userRepo;
    private final TradingService tradingService;

    public PortfolioSnapshotServiceImpl(PortfolioSnapshotRepository snapshotRepo,
                                        UserRepository userRepo,
                                        @Lazy TradingService tradingService) {
        this.snapshotRepo = snapshotRepo;
        this.userRepo = userRepo;
        this.tradingService = tradingService;
    }

    @Override
    @Transactional
    public void takeSnapshot(String username) {
        User user = userRepo.findByUsername(username)
                .orElseThrow(() -> new UsernameNotFoundException(username));

        PortfolioDto portfolio = tradingService.getPortfolio(username);
        LocalDate today = LocalDate.now();

        PortfolioSnapshot snapshot = snapshotRepo.findByUserAndSnapshotDate(user, today)
                .orElse(new PortfolioSnapshot());

        snapshot.setUser(user);
        snapshot.setSnapshotDate(today);
        snapshot.setTotalValue(portfolio.getTotalPortfolioValue());
        snapshot.setCashBalance(portfolio.getCashBalance());
        snapshot.setHoldingsValue(portfolio.getHoldingsValue());
        snapshotRepo.save(snapshot);
    }

    @Override
    @Transactional(readOnly = true)
    public List<PortfolioSnapshotDto> getHistory(String username, int days) {
        User user = userRepo.findByUsername(username)
                .orElseThrow(() -> new UsernameNotFoundException(username));

        List<PortfolioSnapshot> snapshots;
        if (days <= 0) {
            snapshots = snapshotRepo.findByUserOrderBySnapshotDateAsc(user);
        } else {
            LocalDate after = LocalDate.now().minusDays(days);
            snapshots = snapshotRepo.findByUserAndSnapshotDateAfterOrderBySnapshotDateAsc(user, after);
        }

        return snapshots.stream().map(this::toDto).toList();
    }

    private PortfolioSnapshotDto toDto(PortfolioSnapshot s) {
        PortfolioSnapshotDto dto = new PortfolioSnapshotDto();
        dto.setDate(s.getSnapshotDate());
        dto.setTotalValue(s.getTotalValue());
        dto.setCashBalance(s.getCashBalance());
        dto.setHoldingsValue(s.getHoldingsValue());
        return dto;
    }
}
