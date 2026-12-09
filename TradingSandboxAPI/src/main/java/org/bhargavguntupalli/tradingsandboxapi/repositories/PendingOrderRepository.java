package org.bhargavguntupalli.tradingsandboxapi.repositories;

import org.bhargavguntupalli.tradingsandboxapi.models.OrderStatus;
import org.bhargavguntupalli.tradingsandboxapi.models.PendingOrder;
import org.bhargavguntupalli.tradingsandboxapi.models.User;
import org.springframework.data.jpa.repository.JpaRepository;

import java.util.List;

public interface PendingOrderRepository extends JpaRepository<PendingOrder, Long> {
    List<PendingOrder> findByUserAndStatusOrderByCreatedAtDesc(User user, OrderStatus status);
    List<PendingOrder> findByUserOrderByCreatedAtDesc(User user);
    List<PendingOrder> findByStatus(OrderStatus status);
    void deleteAllByUser(User user);
}
