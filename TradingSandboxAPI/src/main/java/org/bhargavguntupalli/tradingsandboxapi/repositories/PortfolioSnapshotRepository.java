package org.bhargavguntupalli.tradingsandboxapi.repositories;

import org.bhargavguntupalli.tradingsandboxapi.models.PortfolioSnapshot;
import org.bhargavguntupalli.tradingsandboxapi.models.User;
import org.springframework.data.jpa.repository.JpaRepository;

import java.time.LocalDate;
import java.util.List;
import java.util.Optional;

public interface PortfolioSnapshotRepository extends JpaRepository<PortfolioSnapshot, Long> {
    List<PortfolioSnapshot> findByUserAndSnapshotDateAfterOrderBySnapshotDateAsc(User user, LocalDate after);
    List<PortfolioSnapshot> findByUserOrderBySnapshotDateAsc(User user);
    Optional<PortfolioSnapshot> findByUserAndSnapshotDate(User user, LocalDate date);
    void deleteAllByUser(User user);
}
