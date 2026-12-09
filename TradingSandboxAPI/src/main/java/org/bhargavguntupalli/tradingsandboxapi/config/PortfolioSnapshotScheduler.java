package org.bhargavguntupalli.tradingsandboxapi.config;

import org.bhargavguntupalli.tradingsandboxapi.models.User;
import org.bhargavguntupalli.tradingsandboxapi.repositories.UserRepository;
import org.bhargavguntupalli.tradingsandboxapi.services.PortfolioSnapshotService;
import org.springframework.scheduling.annotation.Scheduled;
import org.springframework.stereotype.Component;

import java.util.List;
import java.util.logging.Logger;

@Component
public class PortfolioSnapshotScheduler {

    private static final Logger log = Logger.getLogger(PortfolioSnapshotScheduler.class.getName());

    private final UserRepository userRepo;
    private final PortfolioSnapshotService snapshotService;

    public PortfolioSnapshotScheduler(UserRepository userRepo, PortfolioSnapshotService snapshotService) {
        this.userRepo = userRepo;
        this.snapshotService = snapshotService;
    }

    // Daily at 4:30 PM ET (21:30 UTC)
    @Scheduled(cron = "0 30 21 * * MON-FRI", zone = "UTC")
    public void takeDailySnapshots() {
        log.info("Taking daily portfolio snapshots...");
        List<User> users = userRepo.findUsersWithHoldings();
        for (User user : users) {
            try {
                snapshotService.takeSnapshot(user.getUsername());
            } catch (Exception e) {
                log.warning("Failed to snapshot for " + user.getUsername() + ": " + e.getMessage());
            }
        }
        log.info("Completed daily portfolio snapshots for " + users.size() + " users");
    }
}
