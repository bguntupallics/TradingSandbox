package org.bhargavguntupalli.tradingsandboxapi.services;

import org.bhargavguntupalli.tradingsandboxapi.dto.PortfolioSnapshotDto;

import java.util.List;

public interface PortfolioSnapshotService {
    void takeSnapshot(String username);
    List<PortfolioSnapshotDto> getHistory(String username, int days);
}
