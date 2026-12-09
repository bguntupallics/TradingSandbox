package org.bhargavguntupalli.tradingsandboxapi.repositories;

import org.bhargavguntupalli.tradingsandboxapi.models.Trade;
import org.bhargavguntupalli.tradingsandboxapi.models.User;
import org.springframework.data.domain.Page;
import org.springframework.data.domain.Pageable;
import org.springframework.data.jpa.repository.JpaRepository;

import java.util.List;

public interface TradeRepository extends JpaRepository<Trade, Long> {
    List<Trade> findByUserOrderByExecutedAtDesc(User user);
    Page<Trade> findByUserOrderByExecutedAtDesc(User user, Pageable pageable);
    void deleteAllByUser(User user);
}
