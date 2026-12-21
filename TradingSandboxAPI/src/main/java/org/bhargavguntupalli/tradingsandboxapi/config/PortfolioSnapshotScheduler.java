package org.bhargavguntupalli.tradingsandboxapi.config;

import org.bhargavguntupalli.tradingsandboxapi.models.User;
import org.bhargavguntupalli.tradingsandboxapi.repositories.UserRepository;
import org.bhargavguntupalli.tradingsandboxapi.services.PortfolioSnapshotService;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.scheduling.annotation.Scheduled;
import org.springframework.stereotype.Component;

import java.util.List;

@Component
public class PortfolioSnapshotScheduler {

    private static final Logger logger = LoggerFactory.getLogger(PortfolioSnapshotScheduler.class);

    private final UserRepository userRepo;
    private final PortfolioSnapshotService snapshotService;

    public PortfolioSnapshotScheduler(UserRepository userRepo, PortfolioSnapshotService snapshotService) {
        this.userRepo = userRepo;
        this.snapshotService = snapshotService;
    }

    // Daily at 4:30 PM ET (21:30 UTC)
    @Scheduled(cron = "0 30 21 * * MON-FRI", zone = "UTC")
    public void takeDailySnapshots() {
        logger.info("Taking daily portfolio snapshots...");
        List<User> users = userRepo.findUsersWithHoldings();
        for (User user : users) {
            try {
                snapshotService.takeSnapshot(user.getUsername());
            } catch (Exception e) {
                logger.warn("Failed to snapshot for " + user.getUsername() + ": " + e.getMessage());
            }
        }
        logger.info("Completed daily portfolio snapshots for " + users.size() + " users");
    }
}
